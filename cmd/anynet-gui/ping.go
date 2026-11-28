package main

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/ping"
)

func nuovoPing(a fyne.App, w fyne.Window) fyne.CanvasObject {
	imp := &impostazioni{app: a, titolo: "Ping", campi: []campo{
		{chiave: "ping.numero", etichetta: "Numero di ping", aiuto: "Quanti ping inviare", pred: 4, min: 1, max: 1000},
		{chiave: "ping.timeout", etichetta: "Tempo di risposta (ms)", aiuto: "Attesa massima per ogni risposta", pred: 1000, min: 50, max: 10000},
		{chiave: "ping.intervallo", etichetta: "Intervallo (ms)", aiuto: "Pausa tra un ping e il successivo", pred: 1000, min: 100, max: 60000},
	}}

	host := widget.NewEntry()
	host.SetPlaceHolder("Indirizzo da raggiungere, es. 192.168.1.1 o google.com")
	stato := widget.NewLabel("Scrivi un indirizzo e premi Avvia.")
	stato.Wrapping = fyne.TextWrapWord

	var righe []string
	lista := widget.NewList(
		func() int { return len(righe) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(i widget.ListItemID, o fyne.CanvasObject) { o.(*widget.Label).SetText(righe[i]) },
	)

	var annulla context.CancelFunc
	var bottone *widget.Button
	riposo := func() {
		annulla = nil
		bottone.SetText("Avvia")
		bottone.SetIcon(theme.MediaPlayIcon())
	}
	bottone = widget.NewButtonWithIcon("Avvia", theme.MediaPlayIcon(), func() {
		if annulla != nil {
			annulla()
			return
		}
		h := strings.TrimSpace(host.Text)
		if h == "" {
			stato.SetText("Scrivi prima un indirizzo.")
			return
		}
		numero, timeout, intervallo := imp.int("ping.numero"), imp.ms("ping.timeout"), imp.ms("ping.intervallo")
		ctx, cancel := context.WithCancel(context.Background())
		annulla = cancel
		bottone.SetText("Ferma")
		bottone.SetIcon(theme.MediaStopIcon())
		righe = nil
		lista.Refresh()
		stato.SetText("Cerco " + h + "…")

		go func() {
			defer cancel()
			ip, err := ipv4(h)
			if err != nil {
				fyne.Do(func() { stato.SetText(err.Error()); riposo() })
				return
			}
			fyne.Do(func() { stato.SetText(fmt.Sprintf("Ping di %s (%s)…", h, ip)) })
			var ricevuti int
			var minimo, massimo, somma time.Duration
			inviati := 0
			for i := 0; i < numero && ctx.Err() == nil; i++ {
				if i > 0 {
					select {
					case <-ctx.Done():
					case <-time.After(intervallo):
					}
					if ctx.Err() != nil {
						break
					}
				}
				r, err := ping.Uno(ip, timeout)
				inviati++
				var riga string
				switch {
				case err != nil:
					riga = "Errore: " + err.Error()
				case r.Raggiunto:
					ricevuti++
					somma += r.Tempo
					if minimo == 0 || r.Tempo < minimo {
						minimo = r.Tempo
					}
					massimo = max(massimo, r.Tempo)
					riga = fmt.Sprintf("Risposta da %s: %s", ip, tempo(r.Tempo))
					if r.Metodo == "tcp" {
						riga += " (via TCP)"
					}
				default:
					riga = "Nessuna risposta"
				}
				fyne.Do(func() {
					righe = append(righe, riga)
					lista.Refresh()
					lista.ScrollToBottom()
				})
			}
			persi := inviati - ricevuti
			msg := fmt.Sprintf("%s: %d inviati, %d ricevuti, %d persi (%d%%).", h, inviati, ricevuti, persi, percento(persi, inviati))
			if ricevuti > 0 {
				msg += fmt.Sprintf(" Tempo minimo %s, medio %s, massimo %s.", tempo(minimo), tempo(somma/time.Duration(ricevuti)), tempo(massimo))
			}
			fyne.Do(func() { stato.SetText(msg); riposo() })
		}()
	})
	bottone.Importance = widget.HighImportance
	host.OnSubmitted = func(string) { bottone.OnTapped() }

	alto := container.NewVBox(
		intestazione("Ping", "Controlla se un dispositivo risponde e quanto è veloce.", func() { imp.mostra(w) }),
		host,
		bottone,
		stato,
	)
	return container.NewBorder(alto, nil, nil, nil, lista)
}

func ipv4(h string) (net.IP, error) {
	if ip := net.ParseIP(h); ip != nil && ip.To4() != nil {
		return ip.To4(), nil
	}
	ips, err := net.LookupIP(h)
	if err == nil {
		for _, ip := range ips {
			if ip.To4() != nil {
				return ip.To4(), nil
			}
		}
	}
	return nil, fmt.Errorf("non trovo l'indirizzo \"%s\": controlla di averlo scritto bene", h)
}

func percento(a, b int) int {
	if b == 0 {
		return 0
	}
	return a * 100 / b
}
