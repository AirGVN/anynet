package watchdog

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// sondaFinta risponde secondo la mappa vivi.
type sondaFinta struct {
	mu   sync.Mutex
	vivi map[string]bool
}

func (s *sondaFinta) imposta(ind string, vivo bool) {
	s.mu.Lock()
	s.vivi[ind] = vivo
	s.mu.Unlock()
}

func (s *sondaFinta) sonda(_ context.Context, ind string, _ time.Duration) (bool, time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.vivi[ind], time.Millisecond, nil
}

func TestGiroCadutaERitorno(t *testing.T) {
	f := &sondaFinta{vivi: map[string]bool{"10.0.0.1": true, "10.0.0.2": true}}
	w := &Watchdog{Tentativi: 3, Sonda: f.sonda}
	hosts := []Host{{Indirizzo: "10.0.0.1", Nome: "Router"}, {Indirizzo: "10.0.0.2"}}
	ctx := context.Background()

	stati, ev := w.Giro(ctx, hosts)
	if len(ev) != 0 || stati[0].Stato != Online || stati[1].Stato != Online {
		t.Fatalf("primo giro: stati %+v eventi %+v", stati, ev)
	}

	f.imposta("10.0.0.2", false)
	for i := 1; i <= 2; i++ {
		stati, ev = w.Giro(ctx, hosts)
		if len(ev) != 0 || stati[1].Fallimenti != i || stati[1].Stato != Online {
			t.Fatalf("giro %d senza risposta: nessun allarme atteso, %+v %+v", i, stati[1], ev)
		}
	}
	stati, ev = w.Giro(ctx, hosts)
	if len(ev) != 1 || !ev[0].Caduto || ev[0].Host.Indirizzo != "10.0.0.2" || stati[1].Stato != Offline {
		t.Fatalf("al terzo giro serve l'allarme: %+v %+v", stati[1], ev)
	}
	// Nessun allarme ripetuto mentre resta giù.
	if _, ev = w.Giro(ctx, hosts); len(ev) != 0 {
		t.Fatalf("allarme ripetuto: %+v", ev)
	}

	f.imposta("10.0.0.2", true)
	stati, ev = w.Giro(ctx, hosts)
	if len(ev) != 1 || ev[0].Caduto || stati[1].Stato != Online || stati[1].Fallimenti != 0 {
		t.Fatalf("atteso il ritorno: %+v %+v", stati[1], ev)
	}
}

func TestGiroOfflineDallInizio(t *testing.T) {
	f := &sondaFinta{vivi: map[string]bool{}}
	w := &Watchdog{Tentativi: 1, Sonda: f.sonda}
	_, ev := w.Giro(context.Background(), []Host{{Indirizzo: "10.0.0.9"}})
	if len(ev) != 1 || !ev[0].Caduto {
		t.Fatalf("un host spento all'avvio va segnalato: %+v", ev)
	}
}

func TestAvvia(t *testing.T) {
	f := &sondaFinta{vivi: map[string]bool{"10.0.0.1": true}}
	w := &Watchdog{Tentativi: 1, Sonda: f.sonda}
	ctx, cancel := context.WithCancel(context.Background())
	giri := 0
	w.Avvia(ctx, time.Millisecond, func() []Host { return []Host{{Indirizzo: "10.0.0.1"}} }, func(s []StatoHost, _ []Evento) {
		giri++
		if giri == 3 {
			cancel()
		}
	})
	if giri != 3 {
		t.Fatalf("attesi 3 giri, fatti %d", giri)
	}
}

func TestLeggiLista(t *testing.T) {
	h, err := LeggiLista("192.168.1.10 NAS di casa\n192.168.1.1, router.local\n192.168.1.300\n\n")
	if len(h) != 3 || len(err) != 1 {
		t.Fatalf("host %+v, errori %v", h, err)
	}
	if h[0].Indirizzo != "192.168.1.10" || h[0].Nome != "NAS di casa" || h[1].Indirizzo != "192.168.1.1" {
		t.Fatalf("host letti male: %+v", h)
	}
	for _, s := range []string{"10.0.0.1", "nas.local", "server"} {
		if ValidaIndirizzo(s) != nil {
			t.Errorf("%s dovrebbe essere valido", s)
		}
	}
	for _, s := range []string{"", "1.2.3.256", "a b", "::1", "http://x"} {
		if ValidaIndirizzo(s) == nil {
			t.Errorf("%q dovrebbe essere rifiutato", s)
		}
	}
}

func TestNuovoAvviso(t *testing.T) {
	a := NuovoAvviso([]Evento{{Host: Host{Indirizzo: "10.0.0.2", Nome: "NAS"}, Caduto: true, Ora: time.Now()}})
	if !strings.Contains(a.Oggetto, "NAS (10.0.0.2) non risponde") || !strings.Contains(a.Testo, "Non rispondono più") {
		t.Fatalf("avviso: %+v", a)
	}
	a = NuovoAvviso([]Evento{{Host: Host{Indirizzo: "10.0.0.2"}, Durata: 3 * time.Minute, Ora: time.Now()}})
	if !strings.Contains(a.Oggetto, "tornato online") || !strings.Contains(a.Testo, "dopo 3 min") {
		t.Fatalf("avviso: %+v", a)
	}
}

func TestCanaliHTTP(t *testing.T) {
	var mu sync.Mutex
	var chiamate []string
	var corpi []string
	var titoli []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		chiamate = append(chiamate, r.Method+" "+r.URL.String())
		corpi = append(corpi, string(b))
		titoli = append(titoli, r.Header.Get("Title"))
		mu.Unlock()
	}))
	defer srv.Close()
	ctx := context.Background()
	ev := []Evento{
		{Host: Host{Indirizzo: "10.0.0.2", Nome: "NAS"}, Caduto: true},
		{Host: Host{Indirizzo: "10.0.0.3"}, Caduto: true},
	}
	a := NuovoAvviso(ev)

	if err := (HTTP{URLAllarme: srv.URL + "/allarme?ip={ip}"}).Invia(ctx, a); err != nil {
		t.Fatal(err)
	}
	if len(chiamate) != 2 || chiamate[0] != "GET /allarme?ip=10.0.0.2" {
		t.Fatalf("chiamate HTTP: %v", chiamate)
	}

	chiamate = nil
	if err := (HTTP{URLAllarme: srv.URL + "/zona/5/allarme"}).Invia(ctx, a); err != nil || len(chiamate) != 1 {
		t.Fatalf("senza segnaposto serve una sola chiamata: %v %v", err, chiamate)
	}

	corpi = nil
	if err := (Telegram{Token: "123:abc", Chat: "42", api: srv.URL}).Invia(ctx, a); err != nil {
		t.Fatal(err)
	}
	var m map[string]string
	json.Unmarshal([]byte(corpi[0]), &m)
	if m["chat_id"] != "42" || !strings.Contains(m["text"], "NAS") {
		t.Fatalf("telegram: %v", corpi[0])
	}

	corpi, titoli = nil, nil
	if err := (Ntfy{URL: srv.URL + "/argomento"}).Invia(ctx, a); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(corpi[0], "10.0.0.3") || titoli[0] == "" {
		t.Fatalf("ntfy: %q %q", corpi[0], titoli[0])
	}

	corpi = nil
	if err := (Webhook{URL: srv.URL}).Invia(ctx, a); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal([]byte(corpi[0]), &m)
	if !strings.Contains(m["content"], "NAS") || m["text"] != m["content"] {
		t.Fatalf("webhook: %v", corpi[0])
	}

	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusForbidden)
	}))
	defer errSrv.Close()
	if err := (Webhook{URL: errSrv.URL}).Invia(ctx, a); err == nil {
		t.Fatal("un 403 deve essere un errore")
	}
}

// TestEmail usa un piccolo server SMTP finto su localhost.
func TestEmail(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ricevuto := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		scrivi := func(s string) { io.WriteString(c, s+"\r\n") }
		scrivi("220 finto")
		var dati strings.Builder
		inDati := false
		for {
			riga, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inDati {
				if riga == ".\r\n" {
					inDati = false
					scrivi("250 ok")
					continue
				}
				dati.WriteString(riga)
				continue
			}
			cmd := strings.ToUpper(strings.TrimSpace(riga))
			switch {
			case strings.HasPrefix(cmd, "EHLO"):
				scrivi("250-finto")
				scrivi("250 AUTH PLAIN")
			case strings.HasPrefix(cmd, "AUTH"):
				scrivi("235 ok")
			case strings.HasPrefix(cmd, "DATA"):
				inDati = true
				scrivi("354 vai")
			case strings.HasPrefix(cmd, "QUIT"):
				scrivi("221 ciao")
				ricevuto <- dati.String()
				return
			default:
				scrivi("250 ok")
			}
		}
	}()
	_, porta, _ := net.SplitHostPort(l.Addr().String())
	var p int
	for _, c := range porta {
		p = p*10 + int(c-'0')
	}
	e := Email{Server: "localhost", Porta: p, Utente: "io@example.com", Password: "x", Destinatari: "a@example.com, b@example.com"}
	if err := e.Invia(context.Background(), AvvisoDiProva()); err != nil {
		t.Fatal(err)
	}
	msg := <-ricevuto
	if !strings.Contains(msg, "Subject: [Anynet] Avviso di prova") || !strings.Contains(msg, "To: a@example.com, b@example.com") {
		t.Fatalf("email ricevuta:\n%s", msg)
	}
}

func TestIntervalli(t *testing.T) {
	h, err := LeggiLista("192.168.1.20-22 Telecamere, 10.0.0.255-10.0.1.1, 192.168.2.0/30, nas-casa.local NAS")
	if len(err) != 0 {
		t.Fatal(err)
	}
	var got []string
	for _, x := range h {
		got = append(got, x.Indirizzo)
	}
	want := []string{"192.168.1.20", "192.168.1.21", "192.168.1.22", "10.0.0.255", "10.0.1.0", "10.0.1.1", "192.168.2.1", "192.168.2.2", "nas-casa.local"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	if h[0].Nome != "Telecamere" || h[len(h)-1].Nome != "NAS" {
		t.Fatalf("nomi persi: %+v", h)
	}
	for _, s := range []string{"10.0.0.0/8", "192.168.1.50-10", "192.168.1.1-300", "1.2.3.4/40"} {
		if _, e := LeggiLista(s); len(e) != 1 {
			t.Errorf("%q dovrebbe dare un errore", s)
		}
	}
}

func TestLeggiFile(t *testing.T) {
	testo := "\ufeffip;nome\r\n# commento\r\n192.168.1.10;NAS di casa\r\n\"192.168.1.11\",\"Stampante\"\r\n192.168.1.12\tTV\r\n192.168.1.13 Router ufficio\r\n192.168.3.1-2\r\n\r\n"
	h, err := LeggiFile(testo)
	if len(err) != 0 {
		t.Fatal(err)
	}
	if len(h) != 6 || h[0].Nome != "NAS di casa" || h[1].Nome != "Stampante" || h[2].Nome != "TV" || h[3].Nome != "Router ufficio" || h[5].Indirizzo != "192.168.3.2" {
		t.Fatalf("host letti male: %+v", h)
	}
}

func TestScriviFileReimporta(t *testing.T) {
	lista := []Host{
		{Indirizzo: "192.168.1.10", Nome: "NAS di casa"},
		{Indirizzo: "stampante.local", Nome: "Stampante, piano 1"},
		{Indirizzo: "10.0.0.5", Nome: ""},
		{Indirizzo: "10.0.0.6", Nome: "Riga;strana\ncon \"virgolette\""},
	}
	file := ScriviFile(lista)
	if !strings.HasPrefix(file, "\ufeffIndirizzo;Nome\r\n") {
		t.Fatalf("intestazione sbagliata: %q", file)
	}
	h, err := LeggiFile(file)
	if len(err) != 0 {
		t.Fatal(err)
	}
	if len(h) != 4 || h[0] != lista[0] || h[1] != lista[1] || h[2] != lista[2] || h[3].Nome != "Riga,strana con 'virgolette'" {
		t.Fatalf("reimportati male: %+v", h)
	}
}
