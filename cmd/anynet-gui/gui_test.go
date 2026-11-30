package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
)

// TestCostruisci verifica che tutte le schede si costruiscano; con
// ANYNET_SCREENSHOT=cartella salva anche un'immagine di ogni scheda.
func TestCostruisci(t *testing.T) {
	a := test.NewApp()
	w := test.NewWindow(nil)
	w.Resize(fyne.NewSize(900, 720))
	w.SetContent(costruisci(a, w, &aggiornamenti{a: a, w: w}))
	dir := os.Getenv("ANYNET_SCREENSHOT")
	tabs := w.Content().(*fyne.Container).Objects[0].(*container.AppTabs)
	if len(tabs.Items) != 8 {
		t.Fatalf("attese 8 schede, trovate %d", len(tabs.Items))
	}
	for i, it := range tabs.Items {
		tabs.SelectIndex(i)
		if dir == "" {
			continue
		}
		f, err := os.Create(filepath.Join(dir, it.Text+".png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, w.Canvas().Capture())
		f.Close()
	}
}

func TestIstanzaUnica(t *testing.T) {
	if istanzaAttiva() {
		t.Skip("un Anynet è già in ascolto su questa macchina")
	}
	mostrata := make(chan struct{}, 1)
	ascoltaIstanzeCon(func() { mostrata <- struct{}{} }, func(f func()) { f() })
	if !istanzaAttiva() {
		t.Fatal("la seconda istanza dovrebbe trovare la prima")
	}
	select {
	case <-mostrata:
		t.Fatal("il solo controllo non deve riaprire la finestra")
	case <-time.After(200 * time.Millisecond):
	}
	if !mostraIstanza() {
		t.Fatal("la richiesta di riapertura dovrebbe riuscire")
	}
	select {
	case <-mostrata:
	case <-time.After(2 * time.Second):
		t.Fatal("la prima istanza non è stata riportata davanti")
	}
}

func TestIcona(t *testing.T) {
	ic := icona()
	if ic == nil || len(ic.Content()) < 100 {
		t.Fatal("icona vuota")
	}
	if _, err := png.Decode(bytes.NewReader(ic.Content())); err != nil {
		t.Fatal(err)
	}
}

// Con ANYNET_ICONA=file.png salva l'icona a 256 px (usata da winres).
func TestEsportaIcona(t *testing.T) {
	if f := os.Getenv("ANYNET_ICONA"); f != "" {
		if err := os.WriteFile(f, disegnaIcona(256), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAccorcia(t *testing.T) {
	if got := accorcia("  ciao  ", 10); got != "ciao" {
		t.Errorf("accorcia = %q", got)
	}
	if got := accorcia("àèìòùàèìòù", 3); got != "àèì…" {
		t.Errorf("accorcia = %q", got)
	}
}

func TestPulisciNote(t *testing.T) {
	in := "## What's Changed\r\n* Schede Traceroute e DNS by @AirGVN in https://github.com/AirGVN/anynet/pull/10\r\n\r\n\r\n**Full Changelog**: https://x"
	if got, atteso := pulisciNote(in), "• Schede Traceroute e DNS"; got != atteso {
		t.Errorf("pulisciNote = %q, atteso %q", got, atteso)
	}
}
