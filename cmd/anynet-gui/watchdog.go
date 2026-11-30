package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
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
		{chiave: "watchdog.avvisa_ripristino", etichetta: "Avvisa anche quando torna", aiuto: "Su tutti i canali, anche quando un dispositivo torna a rispondere", pred: 1, min: 0, max: 1, interruttore: true},
		{chiave: "watchdog.autoavvio", etichetta: "Avvia all'apertura", aiuto: "Avvia la sorveglianza appena si apre Anynet", pred: 0, min: 0, max: 1, interruttore: true},
	}}

	// L'opzione "avvisa quando torna" prima stava tra gli avvisi sul PC:
	// se era stata spenta lì, resta spenta.
	if p := a.Preferences(); p.IntWithFallback("watchdog.avvisa_ripristino", -1) == -1 && !p.BoolWithFallback("watchdog.ripristino", true) {
		p.SetInt("watchdog.avvisa_ripristino", 0)
	}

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

	// Aggiunta di dispositivi: si possono scrivere più indirizzi insieme,
	// interi intervalli (192.168.1.10-50, 192.168.1.0/24) o importare un file.
	voce := widget.NewEntry()
	voce.SetPlaceHolder("Indirizzo o intervallo e nome, es. 192.168.1.20-30 Telecamere")
	inserisci := func(nuovi []watchdog.Host, errori []error) bool {
		mu.Lock()
		presenti := map[string]bool{}
		for _, h := range hosts {
			presenti[strings.ToLower(h.Indirizzo)] = true
		}
		aggiunti, doppi := 0, 0
		for _, n := range nuovi {
			if presenti[strings.ToLower(n.Indirizzo)] {
				doppi++
				continue
			}
			presenti[strings.ToLower(n.Indirizzo)] = true
			hosts = append(hosts, n)
			aggiunti++
		}
		salvaLista()
		mu.Unlock()
		lista.Refresh()
		var testi []string
		if aggiunti > 1 {
			testi = append(testi, fmt.Sprintf("Aggiunti %d dispositivi.", aggiunti))
		}
		if doppi > 0 {
			testi = append(testi, fmt.Sprintf("%d già in lista.", doppi))
		}
		for i, e := range errori {
			if i == 3 {
				testi = append(testi, fmt.Sprintf("…e altri %d errori.", len(errori)-3))
				break
			}
			testi = append(testi, e.Error()+".")
		}
		if len(testi) > 0 {
			stato.SetText(strings.Join(testi, " "))
		} else {
			riassunto()
		}
		return aggiunti > 0 || len(errori) == 0
	}
	aggiungi := func() {
		if inserisci(watchdog.LeggiLista(voce.Text)) {
			voce.SetText("")
		}
	}
	importa := func() {
		d := dialog.NewFileOpen(func(f fyne.URIReadCloser, err error) {
			if err != nil || f == nil {
				return
			}
			defer f.Close()
			dati, err := io.ReadAll(io.LimitReader(f, 5<<20))
			if err != nil {
				stato.SetText("Non riesco a leggere il file: " + err.Error())
				return
			}
			nuovi, errori := watchdog.LeggiFile(string(dati))
			if len(nuovi) == 0 && len(errori) == 0 {
				stato.SetText("Il file non contiene indirizzi.")
				return
			}
			inserisci(nuovi, errori)
		}, w)
		d.SetFilter(storage.NewExtensionFileFilter([]string{".txt", ".csv", ".TXT", ".CSV"}))
		d.Resize(fyne.NewSize(700, 500))
		d.Show()
	}
	esporta := func() {
		elenco := copiaHosts()
		if len(elenco) == 0 {
			stato.SetText("La lista è vuota: non c'è niente da esportare.")
			return
		}
		d := dialog.NewFileSave(func(f fyne.URIWriteCloser, err error) {
			if err != nil || f == nil {
				return
			}
			_, err = io.WriteString(f, watchdog.ScriviFile(elenco))
			if e := f.Close(); err == nil {
				err = e
			}
			if err != nil {
				stato.SetText("Non riesco a salvare il file: " + err.Error())
				return
			}
			stato.SetText(fmt.Sprintf("Esportati %d dispositivi in %s. Si apre con Excel e si può reimportare con Importa file.", len(elenco), f.URI().Name()))
		}, w)
		d.SetFileName("watchdog-dispositivi.csv")
		d.SetFilter(storage.NewExtensionFileFilter([]string{".csv", ".CSV"}))
		d.Resize(fyne.NewSize(700, 500))
		d.Show()
	}
	bottoneAggiungi := widget.NewButtonWithIcon("Aggiungi", theme.ContentAddIcon(), aggiungi)
	bottoneImporta := widget.NewButtonWithIcon("Importa file…", theme.FolderOpenIcon(), importa)
	bottoneEsporta := widget.NewButtonWithIcon("Esporta…", theme.DocumentSaveIcon(), esporta)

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
			riporta(w)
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
				var daAvvisare []watchdog.Evento
				for _, e := range ev {
					if e.Caduto {
						caduto = true
						scrivi(e.Host.Etichetta() + " NON RISPONDE")
						daAvvisare = append(daAvvisare, e)
					} else {
						scrivi(e.Host.Etichetta() + " è tornato online dopo " + watchdog.Durata(e.Durata))
						if imp.bool("watchdog.avvisa_ripristino") {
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

	alto := container.NewVBox(
		intestazione("IP Watchdog", "Tiene d'occhio una lista di dispositivi e ti avvisa (notifica, email, telefono, chat…) se uno smette di rispondere.", func() { imp.mostra(w) }),
		container.NewBorder(nil, nil, nil, container.NewHBox(bottoneAggiungi, bottoneImporta, bottoneEsporta), voce),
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
