package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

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
	w.SetContent(costruisci(a, w))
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
