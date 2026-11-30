// Package watchdog tiene d'occhio una lista di dispositivi e segnala quando
// uno smette di rispondere (e quando torna).
//
// A ogni giro tutti gli indirizzi vengono provati in parallelo. Un
// dispositivo viene dichiarato "caduto" solo dopo un certo numero di giri
// consecutivi senza risposta, così un singolo pacchetto perso non fa
// scattare l'allarme.
package watchdog

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AirGVN/anynet/internal/ping"
)

// Host è un dispositivo da sorvegliare.
type Host struct {
	Indirizzo string // IPv4 o nome
	Nome      string // descrizione facoltativa, es. "NAS"
}

// Etichetta restituisce "Nome (indirizzo)" oppure solo l'indirizzo.
func (h Host) Etichetta() string {
	if h.Nome == "" {
		return h.Indirizzo
	}
	return h.Nome + " (" + h.Indirizzo + ")"
}

// Stato di un dispositivo.
type Stato int

const (
	InAttesa Stato = iota // non ancora controllato o in verifica
	Online
	Offline
)

// StatoHost è la situazione attuale di un dispositivo.
type StatoHost struct {
	Host
	Stato          Stato
	Fallimenti     int           // giri consecutivi senza risposta
	Tempo          time.Duration // ultimo tempo di risposta
	UltimaRisposta time.Time
	Dal            time.Time // da quando è nello stato attuale
	Errore         string    // es. nome non trovato
}

// Evento è un cambio di stato che merita un avviso.
type Evento struct {
	Host   Host
	Caduto bool // true: ha smesso di rispondere; false: è tornato
	Ora    time.Time
	Durata time.Duration // per un ritorno: quanto è rimasto irraggiungibile
}

// Sonda prova a raggiungere un indirizzo.
type Sonda func(ctx context.Context, indirizzo string, timeout time.Duration) (ok bool, tempo time.Duration, err error)

// Watchdog conserva lo stato dei dispositivi tra un giro e l'altro.
type Watchdog struct {
	Tentativi int           // giri senza risposta prima dell'allarme (minimo 1)
	Timeout   time.Duration // attesa massima per ogni ping
	Sonda     Sonda         // se nil usa SondaPing

	mu    sync.Mutex
	stati map[string]*StatoHost
}

// Giro controlla tutti gli host una volta e restituisce lo stato di
// ciascuno (nello stesso ordine) e gli eventi da segnalare.
func (w *Watchdog) Giro(ctx context.Context, hosts []Host) ([]StatoHost, []Evento) {
	sonda := w.Sonda
	if sonda == nil {
		sonda = SondaPing
	}
	timeout := w.Timeout
	if timeout <= 0 {
		timeout = time.Second
	}
	type esito struct {
		ok    bool
		tempo time.Duration
		err   error
	}
	esiti := make([]esito, len(hosts))
	var wg sync.WaitGroup
	for i, h := range hosts {
		wg.Add(1)
		go func(i int, ind string) {
			defer wg.Done()
			ok, t, err := sonda(ctx, ind, timeout)
			esiti[i] = esito{ok, t, err}
		}(i, h.Indirizzo)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return w.Stati(hosts), nil
	}

	ora := time.Now()
	tentativi := max(w.Tentativi, 1)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stati == nil {
		w.stati = map[string]*StatoHost{}
	}
	var eventi []Evento
	presenti := map[string]bool{}
	for i, h := range hosts {
		presenti[h.Indirizzo] = true
		s := w.stati[h.Indirizzo]
		if s == nil {
			s = &StatoHost{Dal: ora}
			w.stati[h.Indirizzo] = s
		}
		s.Host = h
		e := esiti[i]
		s.Errore = ""
		if e.err != nil {
			s.Errore = e.err.Error()
		}
		if e.ok {
			if s.Stato == Offline {
				eventi = append(eventi, Evento{Host: h, Caduto: false, Ora: ora, Durata: ora.Sub(s.Dal)})
			}
			if s.Stato != Online {
				s.Dal = ora
			}
			s.Stato = Online
			s.Fallimenti = 0
			s.Tempo = e.tempo
			s.UltimaRisposta = ora
			continue
		}
		s.Fallimenti++
		if s.Fallimenti >= tentativi && s.Stato != Offline {
			s.Stato = Offline
			s.Dal = ora
			eventi = append(eventi, Evento{Host: h, Caduto: true, Ora: ora})
		}
	}
	// Dimentica gli host tolti dalla lista.
	for k := range w.stati {
		if !presenti[k] {
			delete(w.stati, k)
		}
	}
	return w.statiLocked(hosts), eventi
}

// Stati restituisce lo stato attuale degli host, senza controllarli.
func (w *Watchdog) Stati(hosts []Host) []StatoHost {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.statiLocked(hosts)
}

func (w *Watchdog) statiLocked(hosts []Host) []StatoHost {
	out := make([]StatoHost, len(hosts))
	for i, h := range hosts {
		if s := w.stati[h.Indirizzo]; s != nil {
			out[i] = *s
		}
		out[i].Host = h
	}
	return out
}

// Azzera dimentica lo stato di tutti gli host.
func (w *Watchdog) Azzera() {
	w.mu.Lock()
	w.stati = nil
	w.mu.Unlock()
}

// Avvia esegue un giro subito e poi uno ogni intervallo finché ctx non
// viene annullato. hosts viene richiamata a ogni giro, così la lista si
// può cambiare mentre il controllo è attivo. Dopo ogni giro chiama fatto.
func (w *Watchdog) Avvia(ctx context.Context, intervallo time.Duration, hosts func() []Host, fatto func([]StatoHost, []Evento)) {
	for {
		inizio := time.Now()
		stati, eventi := w.Giro(ctx, hosts())
		if ctx.Err() != nil {
			return
		}
		fatto(stati, eventi)
		select {
		case <-ctx.Done():
			return
		case <-time.After(max(intervallo-time.Since(inizio), 0)):
		}
	}
}

// SondaPing risolve l'indirizzo (IPv4) e invia un ping.
func SondaPing(ctx context.Context, indirizzo string, timeout time.Duration) (bool, time.Duration, error) {
	ip := net.ParseIP(indirizzo).To4()
	if ip == nil {
		ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", indirizzo)
		if err != nil || len(ips) == 0 {
			return false, 0, fmt.Errorf("nome non trovato")
		}
		ip = ips[0].To4()
	}
	r, err := ping.Uno(ip, timeout)
	if err != nil {
		return false, 0, err
	}
	return r.Raggiunto, r.Tempo, nil
}

// ValidaIndirizzo controlla che s sia un IPv4 o un nome plausibile.
func ValidaIndirizzo(s string) error {
	if s == "" {
		return fmt.Errorf("indirizzo vuoto")
	}
	if ip := net.ParseIP(s); ip != nil {
		if ip.To4() == nil {
			return fmt.Errorf("%s: per ora sono supportati solo indirizzi IPv4", s)
		}
		return nil
	}
	if strings.ContainsAny(s, " /\\:@") || len(s) > 253 {
		return fmt.Errorf("\"%s\" non è un indirizzo valido", s)
	}
	// Quattro numeri separati da punti ma non un IP valido (es. 192.168.1.300).
	parti := strings.Split(s, ".")
	numerico := len(parti) == 4
	for _, p := range parti {
		if p == "" {
			return fmt.Errorf("\"%s\" non è un indirizzo valido", s)
		}
		if strings.Trim(p, "0123456789") != "" {
			numerico = false
		}
	}
	if numerico {
		return fmt.Errorf("\"%s\" non è un indirizzo IP valido", s)
	}
	return nil
}

// MaxIntervallo è il numero massimo di indirizzi aggiunti con un solo
// intervallo, per non riempire la lista per sbaglio (es. con una /8).
const MaxIntervallo = 1024

// LeggiLista interpreta un testo con uno o più dispositivi: uno per riga
// (o separati da virgole), con un nome facoltativo dopo l'indirizzo.
// Al posto di un indirizzo si può scrivere un intervallo:
//
//	192.168.1.10 NAS
//	192.168.1.1, router.local Router di casa
//	192.168.1.20-30 Telecamere      (ultimo numero da 20 a 30)
//	10.0.0.1-10.0.1.254             (da un indirizzo a un altro)
//	192.168.2.0/24                  (rete intera, senza rete e broadcast)
func LeggiLista(testo string) ([]Host, []error) {
	var righe [][]string
	for _, riga := range strings.FieldsFunc(testo, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' || r == ';' }) {
		if campi := strings.Fields(riga); len(campi) > 0 {
			righe = append(righe, campi)
		}
	}
	return leggiRighe(righe)
}

// LeggiFile interpreta il contenuto di un file .txt o .csv: un dispositivo
// per riga, con l'indirizzo (o l'intervallo) nella prima colonna e il nome
// facoltativo nelle successive, separate da spazi, virgole, punti e virgola
// o tabulazioni. Le righe vuote, i commenti (#) e l'intestazione si saltano.
func LeggiFile(testo string) ([]Host, []error) {
	var righe [][]string
	for _, riga := range strings.Split(strings.TrimPrefix(testo, "\ufeff"), "\n") {
		riga = strings.TrimSpace(riga)
		if riga == "" || strings.HasPrefix(riga, "#") {
			continue
		}
		// Il separatore è il primo trovato tra tabulazione, punto e virgola e
		// virgola: così un nome con la virgola dentro (es. dal file esportato
		// da Anynet, che usa il punto e virgola) resta intero.
		sep := ','
		if strings.ContainsRune(riga, '\t') {
			sep = '\t'
		} else if strings.ContainsRune(riga, ';') {
			sep = ';'
		}
		var campi []string
		for _, c := range strings.FieldsFunc(riga, func(r rune) bool { return r == sep }) {
			if c = strings.Trim(strings.TrimSpace(c), `"`); c != "" {
				campi = append(campi, c)
			}
		}
		unisci := ", "
		if len(campi) == 1 { // nessun separatore di colonna: "indirizzo nome"
			campi = strings.Fields(campi[0])
			unisci = " "
		}
		if len(campi) == 0 {
			continue
		}
		switch strings.ToLower(campi[0]) {
		case "ip", "indirizzo", "indirizzi", "address", "host", "hostname":
			continue // intestazione
		}
		righe = append(righe, []string{campi[0], strings.Join(campi[1:], unisci)})
	}
	return leggiRighe(righe)
}

// ScriviFile prepara la lista dei dispositivi come file CSV che si apre
// direttamente con Excel (separatore punto e virgola, UTF-8 con BOM, righe
// CRLF) e che LeggiFile sa reimportare.
func ScriviFile(hosts []Host) string {
	var b strings.Builder
	b.WriteString("\ufeffIndirizzo;Nome\r\n")
	for _, h := range hosts {
		b.WriteString(campoCSV(h.Indirizzo) + ";" + campoCSV(h.Nome) + "\r\n")
	}
	return b.String()
}

// campoCSV toglie i caratteri che spezzerebbero la riga o la colonna.
func campoCSV(s string) string {
	return strings.NewReplacer(";", ",", "\r", " ", "\n", " ", "\t", " ", `"`, "'").Replace(strings.TrimSpace(s))
}

func leggiRighe(righe [][]string) ([]Host, []error) {
	var hosts []Host
	var errori []error
	for _, campi := range righe {
		nome := strings.TrimSpace(strings.Join(campi[1:], " "))
		ips, ok, err := Intervallo(campi[0])
		if err != nil {
			errori = append(errori, err)
			continue
		}
		if ok {
			for _, ip := range ips {
				hosts = append(hosts, Host{Indirizzo: ip, Nome: nome})
			}
			continue
		}
		h := Host{Indirizzo: campi[0], Nome: nome}
		if err := ValidaIndirizzo(h.Indirizzo); err != nil {
			errori = append(errori, err)
			continue
		}
		hosts = append(hosts, h)
	}
	return hosts, errori
}

// Intervallo espande "a.b.c.d-e", "a.b.c.d-e.f.g.h" o "a.b.c.d/n" negli
// indirizzi che contiene. ok è false se s non è scritto come intervallo.
func Intervallo(s string) (ips []string, ok bool, err error) {
	var da, a uint32
	switch {
	case strings.Contains(s, "/"):
		ip, rete, e := net.ParseCIDR(s)
		if e != nil || ip.To4() == nil {
			return nil, true, fmt.Errorf("\"%s\" non è una rete valida (es. 192.168.1.0/24)", s)
		}
		uni, _ := rete.Mask.Size()
		da = binary.BigEndian.Uint32(rete.IP.To4())
		a = da | ^binary.BigEndian.Uint32(net.IP(rete.Mask).To4())
		if uni <= 30 { // senza indirizzo di rete e broadcast
			da++
			a--
		}
	case strings.Contains(s, "-"):
		i := strings.Index(s, "-")
		inizio := net.ParseIP(s[:i]).To4()
		if inizio == nil {
			return nil, false, nil // un nome con il trattino, es. nas-casa.local
		}
		fine := net.ParseIP(s[i+1:]).To4()
		if fine == nil { // solo l'ultimo numero: 192.168.1.10-50
			n, e := strconv.Atoi(s[i+1:])
			if e != nil || n < 0 || n > 255 {
				return nil, true, fmt.Errorf("\"%s\" non è un intervallo valido (es. 192.168.1.10-50)", s)
			}
			fine = net.IPv4(inizio[0], inizio[1], inizio[2], byte(n)).To4()
		}
		da, a = binary.BigEndian.Uint32(inizio), binary.BigEndian.Uint32(fine)
		if a < da {
			return nil, true, fmt.Errorf("\"%s\": l'intervallo finisce prima di cominciare", s)
		}
	default:
		return nil, false, nil
	}
	if uint64(a)-uint64(da)+1 > MaxIntervallo {
		return nil, true, fmt.Errorf("\"%s\" contiene più di %d indirizzi: dividilo in parti più piccole", s, MaxIntervallo)
	}
	for v := uint64(da); v <= uint64(a); v++ {
		ip := make(net.IP, 4)
		binary.BigEndian.PutUint32(ip, uint32(v))
		ips = append(ips, ip.String())
	}
	return ips, true, nil
}

// Durata scrive una durata in modo leggibile: "45 s", "3 min", "2 h 5 min".
func Durata(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%d g %d h", int(d.Hours())/24, int(d.Hours())%24)
	}
}
