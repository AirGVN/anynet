package aggiorna

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPiuNuova(t *testing.T) {
	casi := []struct {
		v, attuale string
		atteso     bool
	}{
		{"v0.3.0", "v0.2.9", true},
		{"v1.0.0", "v0.9.9", true},
		{"v0.10.0", "v0.9.0", true},
		{"v0.3", "v0.3.0", false},
		{"v0.3.0", "v0.3.0", false},
		{"v0.2.0", "v0.3.0", false},
		{"v0.3.1", "dev", false},
		{"pippo", "v0.1.0", false},
		{"v0.4.0-beta", "v0.3.0", true},
	}
	for _, c := range casi {
		if got := PiuNuova(c.v, c.attuale); got != c.atteso {
			t.Errorf("PiuNuova(%q, %q) = %v, atteso %v", c.v, c.attuale, got, c.atteso)
		}
	}
}

func TestUltimaScaricaSostituisci(t *testing.T) {
	contenuto := bytes.Repeat([]byte("anynet"), 400_000) // ~2.4 MB
	somma := sha256.Sum256(contenuto)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/AirGVN/anynet-releases/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v9.9.9","body":"Novità","html_url":"x","assets":[
				{"name":"altro.zip","browser_download_url":"nope","size":1},
				{"name":"Anynet.exe","browser_download_url":"%s/Anynet.exe","size":%d,"digest":"sha256:%s"}]}`,
				srv.URL, len(contenuto), hex.EncodeToString(somma[:]))
		case "/Anynet.exe":
			w.Write(contenuto)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	apiBase = srv.URL

	r, err := Ultima(context.Background(), "AirGVN/anynet-releases")
	if err != nil {
		t.Fatal(err)
	}
	if r.Versione != "v9.9.9" || r.SHA256 == "" || r.Dimensione != int64(len(contenuto)) {
		t.Fatalf("release letta male: %+v", r)
	}
	if !PiuNuova(r.Versione, "v0.3.0") {
		t.Fatal("v9.9.9 dovrebbe essere più nuova")
	}

	dir := t.TempDir()
	exe := filepath.Join(dir, "Anynet.exe")
	os.WriteFile(exe, []byte("vecchio"), 0o755)

	var ultimo float64
	nuovo, err := Scarica(context.Background(), r, exe, func(f float64) { ultimo = f })
	if err != nil {
		t.Fatal(err)
	}
	if ultimo != 1 {
		t.Errorf("avanzamento finale %v, atteso 1", ultimo)
	}
	if err := Sostituisci(exe, nuovo); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); !bytes.Equal(b, contenuto) {
		t.Fatal("Anynet.exe non è stato sostituito")
	}
	Pulisci(exe)
	voci, _ := os.ReadDir(dir)
	if len(voci) != 1 {
		t.Fatalf("nella cartella deve restare solo Anynet.exe, trovati %d file", len(voci))
	}

	// Impronta sbagliata: il download va scartato.
	r.SHA256 = "00"
	if _, err := Scarica(context.Background(), r, exe, nil); err == nil {
		t.Fatal("un file con impronta diversa deve essere rifiutato")
	}
	if _, err := os.Stat(exe + ".new"); !os.IsNotExist(err) {
		t.Fatal("il download rifiutato deve essere cancellato")
	}
}
