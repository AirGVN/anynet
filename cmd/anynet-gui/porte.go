package main

import (
	"fmt"
	"net"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/scan"
)

// Insiemi di porte proposti all'utente, dal più veloce al più completo.
var insiemi = []struct{ nome, porte string }{
	{"Porte comuni (veloce)", "21,22,23,25,53,80,110,143,443,445,3306,3389,5432,6379,8080"},
	{"Prime 1024 porte", "1-1024"},
	{"Tutte le porte", "1-65535"},
}

// descrizioni spiega in parole semplici a cosa serve un servizio.
var descrizioni = map[string]string{
	"ftp":        "Trasferimento file",
	"ssh":        "Accesso remoto sicuro",
	"telnet":     "Accesso remoto non cifrato",
	"smtp":       "Invio email",
	"dns":        "Risoluzione nomi",
	"http":       "Sito web",
	"pop3":       "Ricezione email",
	"imap":       "Ricezione email",
	"https":      "Sito web sicuro",
	"smb":        "Condivisione file Windows",
	"mysql":      "Database MySQL",
	"rdp":        "Desktop remoto Windows",
	"postgresql": "Database PostgreSQL",
	"redis":      "Database Redis",
	"http-alt":   "Sito web (porta alternativa)",
}

type testPorte struct {
	contenuto fyne.CanvasObject
	host      *widget.Entry
}

// imposta scrive un indirizzo nel campo host (usato dalla Discovery).
func (t *testPorte) imposta(host string) { t.host.SetText(host) }

func nuovoTestPorte(a fyne.App, w fyne.Window) *testPorte {
	imp := &impostazioni{app: a, titolo: "Port forwarding test", campi: []campo{
		{chiave: "porte.paralleli", etichetta: "Connessioni in parallelo", aiuto: "Quante porte controllare insieme", pred: 1000, min: 1, max: 5000},
		{chiave: "porte.timeout", etichetta: "Tempo di risposta (ms)", aiuto: "Attesa per porta; 0 = automatico", pred: 0, min: 0, max: 10000},
	}}

	host := widget.NewEntry()
	host.SetPlaceHolder("Indirizzo da controllare, es. 192.168.1.1 o example.com")

	nomi := make([]string, len(insiemi))
	for i, s := range insiemi {
		nomi[i] = s.nome
	}
	scelta := widget.NewSelect(nomi, nil)
	scelta.SetSelectedIndex(0)

	stato := widget.NewLabel("Scrivi un indirizzo e premi Scansiona.")
	stato.Wrapping = fyne.TextWrapWord
	barra := widget.NewProgressBar()
	barra.Hide()

	var righe []scan.Risultato
	tabella := widget.NewTable(
		func() (int, int) { return len(righe) + 1, 3 },
		func() fyne.CanvasObject { return widget.NewLabel("Desktop remoto Windows") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			l.TextStyle = fyne.TextStyle{Bold: id.Row == 0}
			if id.Row == 0 {
				l.SetText([]string{"Porta", "Servizio", "A cosa serve"}[id.Col])
				return
			}
			r := righe[id.Row-1]
			switch id.Col {
			case 0:
				l.SetText(fmt.Sprint(r.Porta))
			case 1:
				l.SetText(valore(r.Servizio, "sconosciuto"))
			case 2:
				l.SetText(valore(descrizioni[r.Servizio], "—"))
			}
		},
	)
	tabella.SetColumnWidth(0, 70)
	tabella.SetColumnWidth(1, 120)
	tabella.SetColumnWidth(2, 260)

	var bottone *widget.Button
	bottone = widget.NewButtonWithIcon("Scansiona", theme.SearchIcon(), func() {
		h := strings.TrimSpace(host.Text)
		if h == "" {
			stato.SetText("Scrivi prima un indirizzo.")
			return
		}
		porte, _ := scan.ParsePorte(insiemi[scelta.SelectedIndex()].porte)
		paralleli, timeout := imp.int("porte.paralleli"), imp.ms("porte.timeout")

		bottone.Disable()
		righe = nil
		tabella.Refresh()
		barra.SetValue(0)
		barra.Show()
		stato.SetText("Controllo " + h + "…")

		go func() {
			fine := func(msg string) {
				fyne.Do(func() {
					barra.Hide()
					stato.SetText(msg)
					bottone.Enable()
				})
			}
			if _, err := net.LookupHost(h); err != nil {
				fine("Non trovo l'indirizzo \"" + h + "\". Controlla di averlo scritto bene.")
				return
			}
			if timeout == 0 {
				fyne.Do(func() { stato.SetText("Misuro la velocità di risposta di " + h + "…") })
				timeout = scan.StimaTimeout(h, 800*time.Millisecond)
			}
			fyne.Do(func() {
				stato.SetText(fmt.Sprintf("Controllo %d porte su %s (attesa %s per porta)…", len(porte), h, timeout))
			})
			inizio := time.Now()
			ris := scan.TCPConAvanzamento(h, porte, timeout, paralleli, func(fatte, totale int) {
				if fatte%50 == 0 || fatte == totale {
					fyne.Do(func() { barra.SetValue(float64(fatte) / float64(totale)) })
				}
			})
			var aperte []scan.Risultato
			for _, r := range ris {
				if r.Aperta {
					aperte = append(aperte, r)
				}
			}
			durata := time.Since(inizio).Round(100 * time.Millisecond)
			fyne.Do(func() {
				righe = aperte
				tabella.Refresh()
			})
			if len(aperte) == 0 {
				fine(fmt.Sprintf("Nessuna porta aperta su %s (%d controllate in %s).", h, len(porte), durata))
			} else {
				fine(fmt.Sprintf("%d porte aperte su %s (%d controllate in %s).", len(aperte), h, len(porte), durata))
			}
		}()
	})
	bottone.Importance = widget.HighImportance
	host.OnSubmitted = func(string) { bottone.OnTapped() }

	alto := container.NewVBox(
		intestazione("Port forwarding test", "Controlla quali porte TCP sono aperte su un dispositivo.", func() { imp.mostra(w) }),
		host,
		scelta,
		bottone,
		barra,
		stato,
	)
	return &testPorte{contenuto: container.NewBorder(alto, nil, nil, nil, tabella), host: host}
}
