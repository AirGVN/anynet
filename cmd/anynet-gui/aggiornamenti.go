package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/aggiorna"
)

// Impostati al build con -ldflags "-X main.versione=v0.3.0
// -X main.repoAggiornamenti=proprietario/repo". Una versione "dev" non
// cerca aggiornamenti da sola.
var (
	versione          = "dev"
	repoAggiornamenti = "AirGVN/anynet"
)

const (
	argAggiornato        = "--aggiornato"
	attesaPrimoControllo = 15 * time.Second
	ogniQuanto           = 6 * time.Hour
)

// aggiornamenti tiene lo stato del controllo per la finestra principale.
type aggiornamenti struct {
	a fyne.App
	w fyne.Window

	mu       sync.Mutex
	proposta string // versione già proposta in questa sessione
	inCorso  bool   // un controllo o un download è in corso
}

// avviaAggiornamenti cancella gli avanzi di un aggiornamento e, se è una
// versione numerata, controlla subito dopo l'avvio e poi ogni 6 ore.
func avviaAggiornamenti(a fyne.App, w fyne.Window) *aggiornamenti {
	ag := &aggiornamenti{a: a, w: w}
	if exe, err := aggiorna.Eseguibile(); err == nil {
		go aggiorna.Pulisci(exe)
	}
	if slices.Contains(os.Args[1:], argAggiornato) {
		a.SendNotification(fyne.NewNotification("Anynet aggiornato",
			"Ora stai usando Anynet "+versione+"."))
	}
	if versione == "dev" {
		return ag
	}
	go func() {
		time.Sleep(attesaPrimoControllo)
		for {
			ag.controlla(false)
			time.Sleep(ogniQuanto)
		}
	}()
	return ag
}

// controlla cerca una nuova versione. Se manuale è true risponde anche
// quando non c'è nulla di nuovo o il controllo non riesce.
func (ag *aggiornamenti) controlla(manuale bool) {
	ag.mu.Lock()
	if ag.inCorso {
		ag.mu.Unlock()
		return
	}
	ag.inCorso = true
	ag.mu.Unlock()
	defer func() {
		ag.mu.Lock()
		ag.inCorso = false
		ag.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := aggiorna.Ultima(ctx, repoAggiornamenti)
	switch {
	case err != nil:
		if manuale {
			fyne.Do(func() {
				dialog.ShowInformation("Aggiornamenti",
					"Non riesco a controllare gli aggiornamenti adesso.\n\nDettaglio: "+err.Error(), ag.w)
			})
		}
	case !aggiorna.PiuNuova(r.Versione, versione):
		if manuale {
			testo := "Hai già l'ultima versione di Anynet (" + versione + ")."
			if versione == "dev" {
				testo = "Questa è una versione di prova (dev): gli aggiornamenti automatici funzionano solo con le versioni pubblicate.\nUltima pubblicata: " + r.Versione + "."
			}
			fyne.Do(func() { dialog.ShowInformation("Aggiornamenti", testo, ag.w) })
		}
	default:
		ag.mu.Lock()
		giaProposta := ag.proposta == r.Versione
		ag.proposta = r.Versione
		ag.mu.Unlock()
		if giaProposta && !manuale {
			return // l'utente ha già detto "Più tardi" per questa versione
		}
		if !manuale {
			ag.a.SendNotification(fyne.NewNotification("Aggiornamento disponibile",
				"È uscito Anynet "+r.Versione+". Apri Anynet per installarlo."))
		}
		fyne.Do(func() { ag.proponi(r) })
	}
}

// proponi mostra il popup "C'è un aggiornamento".
func (ag *aggiornamenti) proponi(r aggiorna.Release) {
	titolo := widget.NewLabelWithStyle("È disponibile Anynet "+r.Versione, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	attuale := widget.NewLabel("Tu hai la versione " + versione + ". L'aggiornamento richiede circa un minuto: Anynet si chiude e si riapre da solo.")
	attuale.Wrapping = fyne.TextWrapWord
	contenuto := container.NewVBox(titolo, attuale)
	if note := accorcia(pulisciNote(r.Novita), 700); note != "" {
		n := widget.NewLabel(note)
		n.Wrapping = fyne.TextWrapWord
		contenuto.Add(widget.NewLabelWithStyle("Novità", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
		contenuto.Add(n)
	}
	d := dialog.NewCustomConfirm("Aggiornamento disponibile", "Aggiorna ora", "Più tardi", contenuto,
		func(ok bool) {
			if ok {
				ag.installa(r)
			}
		}, ag.w)
	d.Resize(fyne.NewSize(480, 0))
	d.Show()
}

// installa scarica la nuova versione, sostituisce Anynet.exe e riavvia.
func (ag *aggiornamenti) installa(r aggiorna.Release) {
	barra := widget.NewProgressBar()
	stato := widget.NewLabel("Scarico Anynet " + r.Versione + "...")
	attesa := dialog.NewCustomWithoutButtons("Aggiornamento in corso", container.NewVBox(stato, barra), ag.w)
	attesa.Resize(fyne.NewSize(420, 0))
	attesa.Show()

	fallito := func(err error) {
		fyne.Do(func() {
			attesa.Hide()
			dialog.ShowInformation("Aggiornamento non riuscito",
				"Anynet non è stato modificato e puoi continuare a usarlo.\n\nDettaglio: "+err.Error()+
					"\n\nPuoi riprovare più tardi oppure scaricarlo a mano da:\n"+r.Pagina, ag.w)
		})
	}

	go func() {
		exe, err := aggiorna.Eseguibile()
		if err != nil {
			fallito(err)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		ultimo := time.Time{}
		nuovo, err := aggiorna.Scarica(ctx, r, exe, func(f float64) {
			if time.Since(ultimo) < 100*time.Millisecond && f < 1 {
				return
			}
			ultimo = time.Now()
			fyne.Do(func() { barra.SetValue(f) })
		})
		if err != nil {
			fallito(err)
			return
		}
		fyne.Do(func() { stato.SetText("Installo e riavvio Anynet...") })
		if err := aggiorna.Sostituisci(exe, nuovo); err != nil {
			fallito(err)
			return
		}
		if err := exec.Command(exe, argAggiornato).Start(); err != nil {
			fallito(fmt.Errorf("Anynet è aggiornato ma non riesco a riavviarlo: chiudilo e riaprilo tu (%w)", err))
			return
		}
		fyne.Do(ag.a.Quit)
	}()
}

// attendiChiusuraPrecedente: dopo un aggiornamento la nuova istanza
// aspetta che la vecchia si chiuda, così non le chiede "è già aperto".
func attendiChiusuraPrecedente() {
	if !slices.Contains(os.Args[1:], argAggiornato) {
		return
	}
	for i := 0; i < 40 && istanzaAttiva(); i++ {
		time.Sleep(250 * time.Millisecond)
	}
}

var autorePR = regexp.MustCompile(` by @\S+ in \S+$`)

// pulisciNote rende leggibili le note generate da GitHub: niente
// Markdown, autori e link alle pull request.
func pulisciNote(s string) string {
	var righe []string
	for _, r := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		r = strings.TrimSpace(r)
		if strings.HasPrefix(r, "**Full Changelog") || strings.HasPrefix(r, "<!--") {
			continue
		}
		r = strings.TrimLeft(r, "# ")
		if r == "What's Changed" {
			continue
		}
		r = strings.ReplaceAll(r, "**", "")
		if strings.HasPrefix(r, "* ") || strings.HasPrefix(r, "- ") {
			r = "• " + r[2:]
		}
		righe = append(righe, autorePR.ReplaceAllString(r, ""))
	}
	return strings.TrimSpace(strings.Join(righe, "\n"))
}

func accorcia(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n])) + "…"
	}
	return s
}

// barraVersione è la riga in basso a destra: versione e pulsante per
// cercare aggiornamenti a mano.
func barraVersione(ag *aggiornamenti) fyne.CanvasObject {
	v := widget.NewLabel("Anynet " + versione)
	v.Importance = widget.LowImportance
	b := widget.NewButtonWithIcon("Cerca aggiornamenti", theme.DownloadIcon(), func() {
		go ag.controlla(true)
	})
	b.Importance = widget.LowImportance
	return container.NewHBox(v, b)
}
