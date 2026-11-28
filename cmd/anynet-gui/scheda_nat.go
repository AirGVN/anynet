package main

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/nat"
)

// schedaNAT mostra l'IP pubblico, il percorso verso Internet e dice se si è sotto CGNAT.
func schedaNAT(a fyne.App, w fyne.Window) fyne.CanvasObject {
	pred := nat.OpzioniPredefinite()
	imp := &impostazioni{app: a, titolo: "NAT Checker", campi: []campo{
		{chiave: "nat.timeout", etichetta: "Tempo di risposta (ms)", aiuto: "Attesa massima per ogni router del percorso", pred: int(pred.Timeout.Milliseconds()), min: 100, max: 10000},
		{chiave: "nat.hop", etichetta: "Passaggi massimi", aiuto: "Quanti router seguire al massimo nel traceroute", pred: pred.MaxHop, min: 3, max: 64},
		{chiave: "nat.upnp", etichetta: "Chiedi al router (UPnP)", aiuto: "Legge l'IP WAN dal router per una risposta sicura", pred: 1, min: 0, max: 1, interruttore: true},
	}}

	stato := widget.NewLabel("Premi Controlla per iniziare.")
	stato.Wrapping = fyne.TextWrapWord
	barra := widget.NewProgressBarInfinite()
	barra.Stop()
	barra.Hide()

	// Verdetto
	iconaVerdetto := widget.NewIcon(nil)
	titoloVerdetto := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	titoloVerdetto.Wrapping = fyne.TextWrapWord
	spiegazione := widget.NewLabel("")
	spiegazione.Wrapping = fyne.TextWrapWord
	verdetto := container.NewVBox(
		container.NewBorder(nil, nil, iconaVerdetto, nil, titoloVerdetto),
		spiegazione,
	)
	verdetto.Hide()

	// Indirizzi
	valPubblico := widget.NewLabelWithStyle("—", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	valIPv6 := widget.NewLabel("—")
	valIPv6.Wrapping = fyne.TextWrapBreak
	valWAN := widget.NewLabel("—")
	valLocale := widget.NewLabel("—")
	copia := widget.NewButtonWithIcon("", theme.ContentCopyIcon(), func() {
		if t := valPubblico.Text; t != "—" {
			fyne.CurrentApp().Clipboard().SetContent(t)
		}
	})
	copia.Importance = widget.LowImportance
	indirizzi := container.New(layout.NewFormLayout(),
		widget.NewLabel("IP pubblico"), container.NewHBox(valPubblico, copia),
		widget.NewLabel("IPv6"), valIPv6,
		widget.NewLabel("IP WAN del router"), valWAN,
		widget.NewLabel("IP di questo PC"), valLocale,
	)
	indirizzi.Hide()

	// Percorso
	titoloPercorso := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	titoloPercorso.Hide()
	var mu sync.Mutex
	var righe []nat.Hop
	tabella := widget.NewTable(
		func() (int, int) {
			mu.Lock()
			defer mu.Unlock()
			if len(righe) == 0 {
				return 0, 4
			}
			return len(righe) + 1, 4
		},
		func() fyne.CanvasObject { return widget.NewLabel("CGNAT del provider") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			l.TextStyle = fyne.TextStyle{Bold: id.Row == 0}
			if id.Row == 0 {
				l.SetText([]string{"#", "Indirizzo", "Tipo", "Tempo"}[id.Col])
				return
			}
			mu.Lock()
			if id.Row-1 >= len(righe) {
				mu.Unlock()
				l.SetText("")
				return
			}
			h := righe[id.Row-1]
			mu.Unlock()
			switch id.Col {
			case 0:
				l.SetText(fmt.Sprint(h.N))
			case 1:
				if h.IP == nil {
					l.SetText("*")
				} else {
					l.SetText(h.IP.String())
				}
			case 2:
				t := nat.Classifica(h.IP)
				switch {
				case h.Raggiunto:
					l.SetText("Il tuo IP pubblico")
				case h.N == 1 && t == nat.TipoPrivato:
					l.SetText("Il tuo router")
				default:
					l.SetText(t.String())
				}
			case 3:
				if h.IP == nil {
					l.SetText("—")
				} else {
					l.SetText(fmt.Sprintf("%d ms", h.Tempo.Milliseconds()))
				}
			}
		},
	)
	tabella.SetColumnWidth(0, 40)
	tabella.SetColumnWidth(1, 140)
	tabella.SetColumnWidth(2, 170)
	tabella.SetColumnWidth(3, 70)
	tabella.Hide()

	alto := container.NewVBox()
	var bottone *widget.Button
	bottone = widget.NewButtonWithIcon("Controlla", theme.SearchIcon(), func() {
		o := pred
		o.Timeout = imp.ms("nat.timeout")
		o.MaxHop = imp.int("nat.hop")
		o.UsaUPnP = imp.bool("nat.upnp")
		bottone.Disable()
		verdetto.Hide()
		indirizzi.Hide()
		mu.Lock()
		righe = nil
		mu.Unlock()
		tabella.Refresh()
		titoloPercorso.SetText("Traceroute verso il tuo IP pubblico")
		titoloPercorso.Show()
		tabella.Show()
		barra.Show()
		barra.Start()
		stato.SetText("Controllo in corso…")
		alto.Refresh()

		go func() {
			ctx, annulla := context.WithTimeout(context.Background(), 60*time.Second)
			defer annulla()
			fase := func(s string) { fyne.Do(func() { stato.SetText(s) }) }
			suHop := func(h nat.Hop) {
				mu.Lock()
				righe = append(righe, h)
				sort.Slice(righe, func(i, j int) bool { return righe[i].N < righe[j].N })
				mu.Unlock()
				fyne.Do(tabella.Refresh)
			}
			d := nat.Controlla(ctx, o, fase, suHop)
			v := nat.Analizza(d)

			fyne.Do(func() {
				mu.Lock()
				righe = d.Hop
				mu.Unlock()
				tabella.Refresh()

				valPubblico.SetText(testoIP(d.IPPubblico, "non trovato"))
				valIPv6.SetText(testoIP(d.IPv6, "nessuno"))
				if d.IPWAN != nil {
					valWAN.SetText(d.IPWAN.String() + " (" + nat.Classifica(d.IPWAN).String() + ")")
				} else if o.UsaUPnP {
					valWAN.SetText("il router non lo dice (UPnP spento?)")
				} else {
					valWAN.SetText("non richiesto (UPnP disattivato nelle impostazioni)")
				}
				var locali []string
				for _, l := range d.IPLocali {
					if nat.Classifica(l) == nat.TipoCGNAT {
						continue
					}
					locali = append(locali, nat.DescriviIPLocale(l))
				}
				for _, l := range d.IPLocali {
					if nat.Classifica(l) == nat.TipoCGNAT {
						locali = append(locali, nat.DescriviIPLocale(l))
					}
				}
				valLocale.SetText(valore(strings.Join(locali, ", "), "—"))
				indirizzi.Show()

				if d.IPPubblico != nil {
					titoloPercorso.SetText("Traceroute verso il tuo IP pubblico " + d.IPPubblico.String())
				}
				iconaVerdetto.SetResource(iconaEsito(v.Esito))
				titoloVerdetto.SetText(v.Titolo)
				spiegazione.SetText(v.Spiegazione)
				verdetto.Show()

				barra.Stop()
				barra.Hide()
				switch {
				case d.ErrTrace != nil && len(d.Hop) == 0:
					stato.SetText("Il traceroute non è riuscito: " + d.ErrTrace.Error())
				case !qualcunoRisponde(d.Hop):
					stato.SetText("Controllo finito, ma nessun router del percorso ha risposto al traceroute.")
				default:
					stato.SetText("Controllo finito.")
				}
				bottone.Enable()
				alto.Refresh()
			})
		}()
	})
	bottone.Importance = widget.HighImportance

	alto.Objects = []fyne.CanvasObject{
		intestazione("NAT Checker",
			"Mostra il tuo IP pubblico e scopre se il provider ti mette sotto CGNAT: in quel caso aprire le porte sul router non basta.",
			func() { imp.mostra(w) }),
		bottone,
		barra,
		stato,
		verdetto,
		indirizzi,
		titoloPercorso,
	}
	return container.NewBorder(alto, nil, nil, nil, tabella)
}

func testoIP(ip net.IP, mancante string) string {
	if ip == nil {
		return mancante
	}
	return ip.String()
}

func iconaEsito(e nat.Esito) fyne.Resource {
	switch e {
	case nat.NienteCGNAT:
		return theme.NewSuccessThemedResource(theme.ConfirmIcon())
	case nat.CGNAT:
		return theme.NewErrorThemedResource(theme.WarningIcon())
	case nat.ProbabileCGNAT, nat.DoppioNAT:
		return theme.NewWarningThemedResource(theme.WarningIcon())
	}
	return theme.QuestionIcon()
}

func qualcunoRisponde(hops []nat.Hop) bool {
	for _, h := range hops {
		if h.IP != nil {
			return true
		}
	}
	return false
}
