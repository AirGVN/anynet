package main

import (
	"fmt"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// campo è un parametro numerico (o sì/no) di uno strumento, salvato tra
// un avvio e l'altro nelle preferenze dell'app.
type campo struct {
	chiave       string
	etichetta    string
	aiuto        string
	pred         int
	min, max     int
	interruttore bool // se vero è un sì/no (0/1)
}

// impostazioni raccoglie i parametri di uno strumento.
type impostazioni struct {
	app    fyne.App
	titolo string
	campi  []campo
}

func (s *impostazioni) int(chiave string) int {
	for _, c := range s.campi {
		if c.chiave == chiave {
			v := s.app.Preferences().IntWithFallback(chiave, c.pred)
			return min(max(v, c.min), c.max)
		}
	}
	panic("impostazione sconosciuta: " + chiave)
}

func (s *impostazioni) ms(chiave string) time.Duration {
	return time.Duration(s.int(chiave)) * time.Millisecond
}

func (s *impostazioni) bool(chiave string) bool { return s.int(chiave) != 0 }

// mostra apre la finestra delle impostazioni.
func (s *impostazioni) mostra(w fyne.Window) {
	var voci []*widget.FormItem
	letture := make([]func() (int, error), len(s.campi))
	for i, c := range s.campi {
		attuale := s.int(c.chiave)
		if c.interruttore {
			chk := widget.NewCheck("", nil)
			chk.SetChecked(attuale != 0)
			letture[i] = func() (int, error) {
				if chk.Checked {
					return 1, nil
				}
				return 0, nil
			}
			voci = append(voci, &widget.FormItem{Text: c.etichetta, Widget: chk, HintText: c.aiuto})
			continue
		}
		e := widget.NewEntry()
		e.SetText(strconv.Itoa(attuale))
		c := c
		e.Validator = func(t string) error {
			v, err := strconv.Atoi(t)
			if err != nil || v < c.min || v > c.max {
				return fmt.Errorf("numero tra %d e %d", c.min, c.max)
			}
			return nil
		}
		letture[i] = func() (int, error) { return strconv.Atoi(e.Text) }
		aiuto := fmt.Sprintf("%s (predefinito: %d)", c.aiuto, c.pred)
		voci = append(voci, &widget.FormItem{Text: c.etichetta, Widget: e, HintText: aiuto})
	}
	d := dialog.NewForm("Impostazioni: "+s.titolo, "Salva", "Annulla", voci, func(ok bool) {
		if !ok {
			return
		}
		for i, c := range s.campi {
			if v, err := letture[i](); err == nil {
				s.app.Preferences().SetInt(c.chiave, v)
			}
		}
	}, w)
	d.Resize(fyne.NewSize(460, 0))
	d.Show()
}
