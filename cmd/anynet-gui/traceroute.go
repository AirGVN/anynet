package main

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/nat"
)

// rigaTrace è un passaggio del percorso, con il nome trovato dal DNS.
type rigaTrace struct {
	hop  nat.Hop
	nome string
	noto bool // il passaggio ha già dato un esito (risposta o timeout)
}

func schedaTraceroute(a fyne.App, w fyne.Window) fyne.CanvasObject {
	imp := &impostazioni{app: a, titolo: "Traceroute", campi: []campo{
		{chiave: "trace.maxhop", etichetta: "Passaggi massimi", aiuto: "Quanti router attraversare al massimo", pred: 30, min: 1, max: 64},
		{chiave: "trace.timeout", etichetta: "Tempo di risposta (ms)", aiuto: "Attesa massima per ogni passaggio", pred: 2000, min: 200, max: 10000},
		{chiave: "trace.nomi", etichetta: "Cerca i nomi", aiuto: "Chiede al DNS il nome di ogni router", pred: 1, min: 0, max: 1, interruttore: true},
	}}

	host := widget.NewEntry()
	host.SetPlaceHolder("Destinazione, es. google.com o 8.8.8.8")
	stato := widget.NewLabel("Scrivi una destinazione e premi Traccia.")
	stato.Wrapping = fyne.TextWrapWord

	var mu sync.Mutex
	var righe []rigaTrace
	visibili := 0 // passaggi da mostrare: fino alla destinazione o all'ultimo noto
	tabella := widget.NewTable(
		func() (int, int) { mu.Lock(); defer mu.Unlock(); return visibili + 1, 4 },
		func() fyne.CanvasObject { return widget.NewLabel("router-di-casa.lan") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			l.TextStyle = fyne.TextStyle{Bold: id.Row == 0}
			if id.Row == 0 {
				l.SetText([]string{"#", "Indirizzo", "Nome", "Tempo"}[id.Col])
				return
			}
			mu.Lock()
			r := righe[id.Row-1]
			mu.Unlock()
			testo := ""
			switch id.Col {
			case 0:
				testo = fmt.Sprint(id.Row)
			case 1:
				switch {
				case !r.noto:
					testo = "…"
				case r.hop.IP == nil:
					testo = "* nessuna risposta"
				default:
					testo = r.hop.IP.String()
				}
			case 2:
				testo = r.nome
			case 3:
				if r.hop.IP != nil {
					testo = tempo(r.hop.Tempo)
				}
			}
			l.SetText(testo)
		},
	)
	tabella.SetColumnWidth(0, 40)
	tabella.SetColumnWidth(1, 170)
	tabella.SetColumnWidth(2, 280)
	tabella.SetColumnWidth(3, 90)

	var annulla context.CancelFunc
	var bottone *widget.Button
	riposo := func() {
		annulla = nil
		bottone.SetText("Traccia")
		bottone.SetIcon(theme.MediaPlayIcon())
	}
	bottone = widget.NewButtonWithIcon("Traccia", theme.MediaPlayIcon(), func() {
		if annulla != nil {
			annulla()
			return
		}
		h := strings.TrimSpace(host.Text)
		if h == "" {
			stato.SetText("Scrivi prima una destinazione.")
			return
		}
		maxHop, timeout, nomi := imp.int("trace.maxhop"), imp.ms("trace.timeout"), imp.bool("trace.nomi")
		ctx, cancel := context.WithCancel(context.Background())
		annulla = cancel
		bottone.SetText("Ferma")
		bottone.SetIcon(theme.MediaStopIcon())
		mu.Lock()
		righe = make([]rigaTrace, maxHop)
		visibili = 0
		mu.Unlock()
		tabella.Refresh()
		stato.SetText("Cerco " + h + "…")

		go func() {
			defer cancel()
			ip, err := ipv4(h)
			if err != nil {
				fyne.Do(func() { stato.SetText(err.Error()); riposo() })
				return
			}
			fyne.Do(func() {
				stato.SetText(fmt.Sprintf("Traccio il percorso verso %s (%s), al massimo %d passaggi…", h, ip, maxHop))
			})
			var nomiWG sync.WaitGroup
			aggiorna := func() {
				mu.Lock()
				visibili = 0
				for i, r := range righe {
					if r.noto {
						visibili = i + 1
					}
					if r.hop.Raggiunto {
						visibili = i + 1
						break
					}
				}
				mu.Unlock()
				fyne.Do(tabella.Refresh)
			}
			hops, err := nat.Traceroute(ctx, ip, maxHop, timeout, func(hp nat.Hop) {
				if hp.N < 1 || hp.N > maxHop {
					return
				}
				mu.Lock()
				righe[hp.N-1] = rigaTrace{hop: hp, noto: true}
				mu.Unlock()
				aggiorna()
				if nomi && hp.IP != nil {
					nomiWG.Add(1)
					go func(n int, ip net.IP) {
						defer nomiWG.Done()
						if nome := nomeInverso(ctx, ip); nome != "" {
							mu.Lock()
							righe[n-1].nome = nome
							mu.Unlock()
							fyne.Do(tabella.Refresh)
						}
					}(hp.N, hp.IP)
				}
			})
			// I passaggi senza risposta non sempre passano dal callback.
			mu.Lock()
			for i := range righe {
				righe[i].noto = true
			}
			mu.Unlock()
			aggiorna()
			nomiWG.Wait()

			msg := ""
			switch {
			case ctx.Err() != nil:
				msg = "Traceroute fermato."
			case err != nil:
				msg = "Errore: " + err.Error()
			default:
				raggiunto := false
				for _, hp := range hops {
					if hp.Raggiunto {
						raggiunto = true
						msg = fmt.Sprintf("%s raggiunto in %d passaggi.", h, hp.N)
					}
				}
				if !raggiunto {
					msg = fmt.Sprintf("%s non ha risposto entro %d passaggi: potrebbe bloccare i ping, oppure servono più passaggi (ingranaggio).", h, maxHop)
				}
			}
			fyne.Do(func() { stato.SetText(msg); riposo() })
		}()
	})
	bottone.Importance = widget.HighImportance
	host.OnSubmitted = func(string) { bottone.OnTapped() }

	alto := container.NewVBox(
		intestazione("Traceroute", "Mostra il percorso dei pacchetti verso una destinazione, router dopo router.", func() { imp.mostra(w) }),
		host,
		bottone,
		stato,
	)
	return container.NewBorder(alto, nil, nil, nil, tabella)
}

// nomeInverso chiede al DNS il nome di un indirizzo (stringa vuota se non c'è).
func nomeInverso(ctx context.Context, ip net.IP) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	nomi, err := net.DefaultResolver.LookupAddr(ctx, ip.String())
	if err != nil || len(nomi) == 0 {
		return ""
	}
	return strings.TrimSuffix(nomi[0], ".")
}
