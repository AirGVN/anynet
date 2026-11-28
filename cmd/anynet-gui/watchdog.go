package main

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/watchdog"
)

const chiaveListaWatchdog = "watchdog.lista"

// schedaWatchdog sorveglia una lista di dispositivi e avvisa quando uno
// smette di rispondere, come il programma Pinger.
func schedaWatchdog(a fyne.App, w fyne.Window) fyne.CanvasObject {
	imp := &impostazioni{app: a, titolo: "IP Watchdog", campi: []campo{
		{chiave: "watchdog.intervallo", etichetta: "Controllo ogni (secondi)", aiuto: "Ogni quanto vengono provati tutti i dispositivi", pred: 30, min: 5, max: 3600},
		{chiave: "watchdog.tentativi", etichetta: "Tentativi prima dell'avviso", aiuto: "Controlli di fila senza risposta prima di avvisare", pred: 3, min: 1, max: 100},
		{chiave: "watchdog.timeout", etichetta: "Tempo di risposta (ms)", aiuto: "Attesa massima per ogni ping", pred: 1000, min: 100, max: 10000},
		{chiave: "watchdog.autoavvio", etichetta: "Avvia all'apertura", aiuto: "Avvia la sorveglianza appena si apre Anynet", pred: 0, min: 0, max: 1, interruttore: true},
	}}

	// Lista dei dispositivi, salvata nelle preferenze come "indirizzo\tnome".
	var mu sync.Mutex
	var hosts []watchdog.Host
	for _, r := range a.Preferences().StringList(chiaveListaWatchdog) {
		ind, nome, _ := strings.Cut(r, "\t")
		hosts = append(hosts, watchdog.Host{Indirizzo: ind, Nome: nome})
	}
	salvaLista := func() {
		var righe []string
		for _, h := range hosts {
			righe = append(righe, h.Indirizzo+"\t"+h.Nome)
		}
		a.Preferences().SetStringList(chiaveListaWatchdog, righe)
	}
	copiaHosts := func() []watchdog.Host {
		mu.Lock()
		defer mu.Unlock()
		return append([]watchdog.Host(nil), hosts...)
	}

	wd := &watchdog.Watchdog{}
	stati := map[string]watchdog.StatoHost{} // ultimo stato noto, per indirizzo
	attivo := false

	// Registro degli eventi.
	var registro []string
	listaRegistro := widget.NewList(
		func() int { return len(registro) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(i widget.ListItemID, o fyne.CanvasObject) { o.(*widget.Label).SetText(registro[i]) },
	)
	scrivi := func(s string) { // da chiamare nel thread dell'interfaccia
		registro = append(registro, time.Now().Format("02/01 15:04:05")+"  "+s)
		if len(registro) > 1000 {
			registro = registro[len(registro)-1000:]
		}
		listaRegistro.Refresh()
		listaRegistro.ScrollToBottom()
	}

	// Lista dei dispositivi con il loro stato.
	var lista *widget.List
	lista = widget.NewList(
		func() int { mu.Lock(); defer mu.Unlock(); return len(hosts) },
		func() fyne.CanvasObject {
			nome := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			nome.Truncation = fyne.TextTruncateEllipsis
			dett := widget.NewLabel("")
			dett.Truncation = fyne.TextTruncateEllipsis
			togli := widget.NewButtonWithIcon("", theme.DeleteIcon(), nil)
			togli.Importance = widget.LowImportance
			return container.NewBorder(nil, nil, widget.NewIcon(nil), togli, container.NewGridWithColumns(2, nome, dett))
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			mu.Lock()
			if i >= len(hosts) {
				mu.Unlock()
				return
			}
			h := hosts[i]
			mu.Unlock()
			c := o.(*fyne.Container)
			griglia := c.Objects[0].(*fyne.Container)
			icona := c.Objects[1].(*widget.Icon)
			togli := c.Objects[2].(*widget.Button)
			griglia.Objects[0].(*widget.Label).SetText(h.Etichetta())
			s, noto := stati[h.Indirizzo]
			icona.SetResource(iconaStato(s, noto))
			griglia.Objects[1].(*widget.Label).SetText(descriviStato(s, noto, imp.int("watchdog.tentativi")))
			togli.OnTapped = func() {
				mu.Lock()
				for j, x := range hosts {
					if x.Indirizzo == h.Indirizzo {
						hosts = append(hosts[:j], hosts[j+1:]...)
						break
					}
				}
				salvaLista()
				mu.Unlock()
				delete(stati, h.Indirizzo)
				lista.Refresh()
			}
		},
	)

	stato := widget.NewLabel("")
	stato.Wrapping = fyne.TextWrapWord
	riassunto := func() {
		mu.Lock()
		n := len(hosts)
		mu.Unlock()
		if !attivo {
			switch n {
			case 0:
				stato.SetText("Aggiungi i dispositivi da sorvegliare, poi premi Avvia sorveglianza.")
			default:
				stato.SetText(fmt.Sprintf("%d dispositivi in lista. Premi Avvia sorveglianza per iniziare.", n))
			}
			return
		}
		on, off := 0, 0
		for _, h := range copiaHosts() {
			switch stati[h.Indirizzo].Stato {
			case watchdog.Online:
				on++
			case watchdog.Offline:
				off++
			}
		}
		msg := fmt.Sprintf("Sorveglianza attiva, controllo ogni %d s. %d su %d rispondono.", imp.int("watchdog.intervallo"), on, n)
		switch {
		case off == 1:
			msg += " 1 NON risponde."
		case off > 1:
			msg += fmt.Sprintf(" %d NON rispondono.", off)
		}
		stato.SetText(msg)
	}

	// Aggiunta di dispositivi: si possono scrivere più indirizzi insieme.
	voce := widget.NewEntry()
	voce.SetPlaceHolder("Indirizzo e nome facoltativo, es. 192.168.1.10 NAS (più indirizzi separati da virgola)")
	aggiungi := func() {
		nuovi, errori := watchdog.LeggiLista(voce.Text)
		mu.Lock()
		aggiunti := 0
		for _, n := range nuovi {
			doppio := false
			for _, h := range hosts {
				if strings.EqualFold(h.Indirizzo, n.Indirizzo) {
					doppio = true
				}
			}
			if doppio {
				errori = append(errori, fmt.Errorf("%s è già in lista", n.Indirizzo))
				continue
			}
			hosts = append(hosts, n)
			aggiunti++
		}
		salvaLista()
		mu.Unlock()
		lista.Refresh()
		if len(errori) > 0 {
			var testi []string
			for _, e := range errori {
				testi = append(testi, e.Error())
			}
			stato.SetText(strings.Join(testi, "; "))
			if aggiunti == 0 {
				return
			}
		} else {
			riassunto()
		}
		voce.SetText("")
	}
	voce.OnSubmitted = func(string) { aggiungi() }
	bottoneAggiungi := widget.NewButtonWithIcon("Aggiungi", theme.ContentAddIcon(), aggiungi)

	// Invio degli avvisi su tutti i canali attivi.
	invia := func(av watchdog.Avviso, caduto bool) {
		conf := caricaAvvisi(a)
		if conf.desktop {
			a.SendNotification(fyne.NewNotification(av.Oggetto, av.Testo))
		}
		if caduto && conf.suono {
			suonoAllarme()
		}
		if caduto && conf.primoPiano {
			w.Show()
			w.RequestFocus()
		}
		canali := conf.canali()
		if len(canali) == 0 && !conf.desktop && !conf.suono {
			scrivi("Nessun avviso attivo: configurali con il pulsante Avvisi.")
		}
		for _, c := range canali {
			go func(c watchdog.Canale) {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				err := c.Invia(ctx, av)
				fyne.Do(func() {
					if err != nil {
						scrivi(c.Nome() + ": invio NON riuscito, " + err.Error())
					} else {
						scrivi(c.Nome() + ": avviso inviato")
					}
				})
			}(c)
		}
	}

	var annulla context.CancelFunc
	var avvia *widget.Button
	ferma := func() {
		if annulla != nil {
			annulla()
			annulla = nil
		}
		attivo = false
		avvia.SetText("Avvia sorveglianza")
		avvia.SetIcon(theme.MediaPlayIcon())
		avvia.Importance = widget.HighImportance
		avvia.Refresh()
		scrivi("Sorveglianza fermata")
		riassunto()
	}
	avvia = widget.NewButtonWithIcon("Avvia sorveglianza", theme.MediaPlayIcon(), func() {
		if attivo {
			ferma()
			return
		}
		if len(copiaHosts()) == 0 {
			stato.SetText("Aggiungi prima almeno un dispositivo.")
			return
		}
		wd.Tentativi = imp.int("watchdog.tentativi")
		wd.Timeout = imp.ms("watchdog.timeout")
		wd.Azzera()
		stati = map[string]watchdog.StatoHost{}
		intervallo := time.Duration(imp.int("watchdog.intervallo")) * time.Second
		ctx, cancel := context.WithCancel(context.Background())
		annulla = cancel
		attivo = true
		avvia.SetText("Ferma sorveglianza")
		avvia.SetIcon(theme.MediaStopIcon())
		avvia.Importance = widget.DangerImportance
		avvia.Refresh()
		lista.Refresh()
		scrivi(fmt.Sprintf("Sorveglianza avviata: avviso dopo %d controlli senza risposta, uno ogni %d s", wd.Tentativi, imp.int("watchdog.intervallo")))
		riassunto()
		go wd.Avvia(ctx, intervallo, copiaHosts, func(st []watchdog.StatoHost, ev []watchdog.Evento) {
			fyne.Do(func() {
				if ctx.Err() != nil {
					return
				}
				for _, s := range st {
					stati[s.Indirizzo] = s
				}
				lista.Refresh()
				riassunto()
				if len(ev) == 0 {
					return
				}
				caduto := false
				conf := caricaAvvisi(a)
				var daAvvisare []watchdog.Evento
				for _, e := range ev {
					if e.Caduto {
						caduto = true
						scrivi(e.Host.Etichetta() + " NON RISPONDE")
						daAvvisare = append(daAvvisare, e)
					} else {
						scrivi(e.Host.Etichetta() + " è tornato online dopo " + watchdog.Durata(e.Durata))
						if conf.ripristino {
							daAvvisare = append(daAvvisare, e)
						}
					}
				}
				if len(daAvvisare) > 0 {
					invia(watchdog.NuovoAvviso(daAvvisare), caduto)
				}
			})
		})
	})
	avvia.Importance = widget.HighImportance

	bottoneAvvisi := widget.NewButtonWithIcon("Avvisi…", theme.MailSendIcon(), func() { mostraAvvisi(a, w) })

	// Con la sorveglianza attiva, chiudere la finestra la nasconde
	// nell'area di notifica invece di fermare tutto.
	if desk, ok := a.(desktop.App); ok {
		desk.SetSystemTrayMenu(fyne.NewMenu("Anynet",
			fyne.NewMenuItem("Mostra Anynet", func() { w.Show(); w.RequestFocus() }),
			&fyne.MenuItem{Label: "Esci", IsQuit: true, Action: a.Quit},
		))
		w.SetCloseIntercept(func() {
			if !attivo {
				w.Close()
				return
			}
			w.Hide()
			a.SendNotification(fyne.NewNotification("Anynet continua a sorvegliare",
				"IP Watchdog è ancora attivo. Riapri Anynet dall'icona vicino all'orologio; per uscire usa Esci dal suo menu."))
		})
	}

	alto := container.NewVBox(
		intestazione("IP Watchdog", "Tiene d'occhio una lista di dispositivi e ti avvisa (notifica, email, telefono, chat…) se uno smette di rispondere.", func() { imp.mostra(w) }),
		container.NewBorder(nil, nil, nil, bottoneAggiungi, voce),
		container.NewBorder(nil, nil, nil, bottoneAvvisi, avvia),
		stato,
	)
	titoloReg := widget.NewLabelWithStyle("Registro", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	divisione := container.NewVSplit(lista, container.NewBorder(titoloReg, nil, nil, nil, listaRegistro))
	divisione.Offset = 0.6

	riassunto()
	if imp.bool("watchdog.autoavvio") && len(hosts) > 0 {
		avvia.OnTapped()
	}
	return container.NewBorder(alto, nil, nil, nil, divisione)
}

func iconaStato(s watchdog.StatoHost, noto bool) fyne.Resource {
	switch {
	case !noto:
		return theme.NewDisabledResource(theme.MediaRecordIcon())
	case s.Stato == watchdog.Offline:
		return theme.NewErrorThemedResource(theme.ErrorIcon())
	case s.Fallimenti > 0:
		return theme.NewWarningThemedResource(theme.WarningIcon())
	case s.Stato == watchdog.Online:
		return theme.NewSuccessThemedResource(theme.ConfirmIcon())
	default:
		return theme.NewDisabledResource(theme.MediaRecordIcon())
	}
}

func descriviStato(s watchdog.StatoHost, noto bool, tentativi int) string {
	var t string
	switch {
	case !noto:
		return "In attesa"
	case s.Stato == watchdog.Offline:
		t = fmt.Sprintf("NON risponde dalle %s (da %s)", s.Dal.Format("15:04"), watchdog.Durata(time.Since(s.Dal)))
	case s.Fallimenti > 0:
		t = fmt.Sprintf("Nessuna risposta (%d di %d)", s.Fallimenti, tentativi)
	case s.Stato == watchdog.Online:
		t = "Risponde (" + tempo(s.Tempo) + ")"
	default:
		t = "In attesa"
	}
	if s.Errore != "" {
		t += ", " + s.Errore
	}
	return t
}
