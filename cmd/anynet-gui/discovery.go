package main

import (
	"context"
	"fmt"
	"net"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/discovery"
)

type schedaDiscovery struct {
	contenuto fyne.CanvasObject
}

// nuovaDiscovery costruisce la scheda che trova i dispositivi nella rete.
// apriPorte viene chiamata quando l'utente sceglie un dispositivo.
func nuovaDiscovery(a fyne.App, w fyne.Window, apriPorte func(ip string)) *schedaDiscovery {
	imp := &impostazioni{app: a, titolo: "Discovery", campi: []campo{
		{chiave: "disc.paralleli", etichetta: "Indirizzi in parallelo", aiuto: "Quanti indirizzi controllare insieme", pred: 128, min: 1, max: 1024},
		{chiave: "disc.timeout", etichetta: "Tempo di risposta ping (ms)", aiuto: "Attesa massima per ogni dispositivo", pred: 800, min: 50, max: 10000},
		{chiave: "disc.nomi", etichetta: "Cerca i nomi", aiuto: "Chiede al DNS il nome di ogni dispositivo", pred: 1, min: 0, max: 1, interruttore: true},
	}}

	// Reti a cui è collegato il computer, proposte nel menu.
	var opzioni []string
	if reti, err := discovery.RetiLocali(); err == nil {
		for _, r := range reti {
			if uni, _ := r.Rete.Mask.Size(); uni < 20 {
				// Rete troppo grande: si propone la /24 di questo computer.
				opzioni = append(opzioni, fmt.Sprintf("%s/24", r.IP.Mask(net.CIDRMask(24, 32))))
				continue
			}
			opzioni = append(opzioni, r.Rete.String())
		}
	}
	rete := widget.NewSelectEntry(opzioni)
	rete.SetPlaceHolder("Rete da esplorare, es. 192.168.1.0/24")
	if len(opzioni) > 0 {
		rete.SetText(opzioni[0])
	}

	stato := widget.NewLabel("Premi Cerca dispositivi per trovare chi è collegato alla rete.")
	stato.Wrapping = fyne.TextWrapWord
	barra := widget.NewProgressBar()
	barra.Hide()

	var righe []discovery.Dispositivo
	tabella := widget.NewTable(
		func() (int, int) { return len(righe) + 1, 4 },
		func() fyne.CanvasObject { return widget.NewLabel("nome-dispositivo.local") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			l.TextStyle = fyne.TextStyle{Bold: id.Row == 0}
			if id.Row == 0 {
				l.SetText([]string{"Indirizzo", "Nome", "Risposta", "Note"}[id.Col])
				return
			}
			d := righe[id.Row-1]
			switch id.Col {
			case 0:
				l.SetText(d.IP.String())
			case 1:
				l.SetText(valore(d.Nome, "—"))
			case 2:
				l.SetText(tempo(d.Tempo))
			case 3:
				if d.Questo {
					l.SetText("questo PC")
				} else {
					l.SetText("")
				}
			}
		},
	)
	tabella.SetColumnWidth(0, 130)
	tabella.SetColumnWidth(1, 220)
	tabella.SetColumnWidth(2, 90)
	tabella.SetColumnWidth(3, 100)
	tabella.OnSelected = func(id widget.TableCellID) {
		tabella.UnselectAll()
		if id.Row > 0 && id.Row <= len(righe) {
			apriPorte(righe[id.Row-1].IP.String())
		}
	}

	var annulla context.CancelFunc
	var bottone *widget.Button
	bottone = widget.NewButtonWithIcon("Cerca dispositivi", theme.SearchIcon(), func() {
		if annulla != nil { // ricerca in corso: il pulsante la ferma
			annulla()
			return
		}
		n, err := discovery.ParseRete(rete.Text)
		if err != nil {
			stato.SetText(err.Error())
			return
		}
		if _, err := discovery.Host(n); err != nil {
			stato.SetText(err.Error())
			return
		}
		opz := discovery.Opzioni{
			Paralleli: imp.int("disc.paralleli"),
			Timeout:   imp.ms("disc.timeout"),
			Nomi:      imp.bool("disc.nomi"),
		}
		ctx, cancel := context.WithCancel(context.Background())
		annulla = cancel
		bottone.SetText("Ferma")
		bottone.SetIcon(theme.MediaStopIcon())
		righe = nil
		tabella.Refresh()
		barra.SetValue(0)
		barra.Show()
		stato.SetText("Cerco dispositivi in " + n.String() + "…")

		go func() {
			inizio := time.Now()
			trovati, err := discovery.Cerca(ctx, n, opz, func(fatte, totale int) {
				if fatte%8 == 0 || fatte == totale {
					fyne.Do(func() { barra.SetValue(float64(fatte) / float64(totale)) })
				}
			})
			durata := time.Since(inizio).Round(100 * time.Millisecond)
			fyne.Do(func() {
				cancel()
				annulla = nil
				righe = trovati
				tabella.Refresh()
				barra.Hide()
				bottone.SetText("Cerca dispositivi")
				bottone.SetIcon(theme.SearchIcon())
				msg := fmt.Sprintf("%d dispositivi trovati in %s, in %s.", len(trovati), n, durata)
				if err != nil {
					msg = fmt.Sprintf("Ricerca fermata: %d dispositivi trovati finora.", len(trovati))
				}
				if len(trovati) > 0 {
					msg += " Clicca un dispositivo per controllarne le porte."
				}
				stato.SetText(msg)
			})
		}()
	})
	bottone.Importance = widget.HighImportance

	alto := container.NewVBox(
		intestazione("Discovery", "Trova tutti i dispositivi raggiungibili nella tua rete.", func() { imp.mostra(w) }),
		rete,
		bottone,
		barra,
		stato,
	)
	return &schedaDiscovery{contenuto: container.NewBorder(alto, nil, nil, nil, tabella)}
}

func tempo(d time.Duration) string {
	if d < time.Millisecond {
		return "<1 ms"
	}
	return fmt.Sprintf("%d ms", d.Milliseconds())
}
