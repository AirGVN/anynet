// Package aggiorna controlla se su GitHub c'è una versione più nuova di
// Anynet, la scarica e sostituisce l'eseguibile in uso.
//
// Su Windows un .exe in esecuzione non si può sovrascrivere ma si può
// rinominare: il file attuale diventa Anynet.exe.old, quello nuovo prende
// il suo nome e al riavvio successivo il vecchio viene cancellato. Così
// nella cartella resta sempre un solo Anynet.exe.
package aggiorna

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// NomeAsset è il file da scaricare dalla release.
const NomeAsset = "Anynet.exe"

// Release è l'ultima versione pubblicata.
type Release struct {
	Versione   string // es. "v0.3.0"
	Novita     string // testo della release
	Pagina     string // pagina web della release
	URL        string // indirizzo diretto di Anynet.exe
	Dimensione int64
	SHA256     string // vuoto se GitHub non lo fornisce
}

// apiBase è sostituibile nei test.
var apiBase = "https://api.github.com"

var client = &http.Client{Timeout: 30 * time.Second}

// Ultima legge l'ultima release pubblicata nella repo indicata
// ("proprietario/nome").
func Ultima(ctx context.Context, repo string) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Anynet-updater")
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("GitHub non raggiungibile: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Release{}, errors.New("nessuna versione pubblicata")
	}
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub ha risposto %s", resp.Status)
	}
	var dati struct {
		TagName string `json:"tag_name"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&dati); err != nil {
		return Release{}, fmt.Errorf("risposta di GitHub non valida: %w", err)
	}
	r := Release{Versione: dati.TagName, Novita: strings.TrimSpace(dati.Body), Pagina: dati.HTMLURL}
	for _, a := range dati.Assets {
		if strings.EqualFold(a.Name, NomeAsset) {
			r.URL, r.Dimensione = a.URL, a.Size
			if h, ok := strings.CutPrefix(a.Digest, "sha256:"); ok {
				r.SHA256 = strings.ToLower(h)
			}
			break
		}
	}
	if r.URL == "" {
		return r, fmt.Errorf("la versione %s non contiene %s", r.Versione, NomeAsset)
	}
	return r, nil
}

// PiuNuova dice se la versione v è successiva ad attuale. Le versioni
// sono nella forma v1.2.3; una versione attuale non riconoscibile (ad
// esempio "dev") non viene mai considerata da aggiornare.
func PiuNuova(v, attuale string) bool {
	a, ok1 := numeri(v)
	b, ok2 := numeri(attuale)
	if !ok1 || !ok2 {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func numeri(v string) ([3]int, bool) {
	var n [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parti := strings.Split(v, ".")
	if len(parti) == 0 || len(parti) > 3 {
		return n, false
	}
	for i, p := range parti {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 {
			return n, false
		}
		n[i] = x
	}
	return n, true
}

// Scarica salva il nuovo eseguibile accanto a exe (exe + ".new"),
// controllandone dimensione e impronta SHA-256. avanzamento riceve la
// frazione scaricata (0..1) e può essere nil. Restituisce il percorso
// del file scaricato.
func Scarica(ctx context.Context, r Release, exe string, avanzamento func(float64)) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Anynet-updater")
	resp, err := (&http.Client{}).Do(req) // niente timeout totale: il file è grande
	if err != nil {
		return "", fmt.Errorf("download non riuscito: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download non riuscito: %s", resp.Status)
	}
	totale := r.Dimensione
	if totale <= 0 {
		totale = resp.ContentLength
	}

	nuovo := exe + ".new"
	f, err := os.Create(nuovo)
	if err != nil {
		return "", fmt.Errorf("non posso scrivere nella cartella di Anynet: %w", err)
	}
	h := sha256.New()
	scritti, err := io.Copy(io.MultiWriter(f, h), &lettore{r: resp.Body, totale: totale, avanzamento: avanzamento})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && r.Dimensione > 0 && scritti != r.Dimensione {
		err = fmt.Errorf("file incompleto (%d byte su %d)", scritti, r.Dimensione)
	}
	if err == nil && r.SHA256 != "" && hex.EncodeToString(h.Sum(nil)) != r.SHA256 {
		err = errors.New("il file scaricato è danneggiato (impronta diversa)")
	}
	if err == nil && scritti < 1<<20 {
		err = errors.New("il file scaricato è troppo piccolo per essere Anynet")
	}
	if err != nil {
		os.Remove(nuovo)
		return "", err
	}
	return nuovo, nil
}

type lettore struct {
	r           io.Reader
	letti       int64
	totale      int64
	avanzamento func(float64)
}

func (l *lettore) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	l.letti += int64(n)
	if l.avanzamento != nil && l.totale > 0 {
		l.avanzamento(min(1, float64(l.letti)/float64(l.totale)))
	}
	return n, err
}

// Sostituisci mette nuovo al posto di exe: exe viene rinominato in
// exe + ".old" (possibile anche se è in esecuzione) e nuovo prende il
// suo nome. Se qualcosa va storto rimette tutto com'era.
func Sostituisci(exe, nuovo string) error {
	vecchio := exe + ".old"
	os.Remove(vecchio) // un avanzo di un aggiornamento precedente
	if err := os.Rename(exe, vecchio); err != nil {
		os.Remove(nuovo)
		return fmt.Errorf("non posso sostituire Anynet: %w", err)
	}
	if err := os.Rename(nuovo, exe); err != nil {
		os.Rename(vecchio, exe)
		os.Remove(nuovo)
		return fmt.Errorf("non posso sostituire Anynet: %w", err)
	}
	return nil
}

// Pulisci cancella i file lasciati da un aggiornamento (exe.old ed
// eventuali download interrotti). Il vecchio eseguibile potrebbe essere
// ancora in chiusura, quindi riprova per qualche secondo.
func Pulisci(exe string) {
	os.Remove(exe + ".new")
	vecchio := exe + ".old"
	for i := 0; i < 20; i++ {
		err := os.Remove(vecchio)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// Eseguibile è il percorso reale dell'eseguibile in uso.
func Eseguibile() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return exe, nil
}
