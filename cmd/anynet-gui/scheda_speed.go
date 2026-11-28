package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/speed"
)

// Destinazione dei ping per misurare i pacchetti persi verso internet.
var pingInternet = net.IPv4(1, 1, 1, 1)

// riquadro è un risultato grande e leggibile: nome, valore e commento.
type riquadro struct {
	valore, nota *widget.Label
	contenuto    fyne.CanvasObject
}

func nuovoRiquadro(nome string) *riquadro {
	n := widget.NewLabel(nome)
	n.Importance = widget.LowImportance
	v := widget.NewLabelWithStyle("—", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	v.SizeName = theme.SizeNameHeadingText
	nota := widget.NewLabel("")
	nota.Wrapping = fyne.TextWrapWord
	nota.Importance = widget.LowImportance
	return &riquadro{valore: v, nota: nota, contenuto: widget.NewCard("", "", container.NewVBox(n, v, nota))}
}

func (r *riquadro) mostra(valore, nota string) {
	fyne.Do(func() { r.valore.SetText(valore); r.nota.SetText(nota) })
}

func schedaSpeed(a fyne.App, w fyne.Window) fyne.CanvasObject {
	imp := &impostazioni{app: a, titolo: "Speed check", campi: []campo{
		{chiave: "speed.durata", etichetta: "Durata di ogni misura (s)", aiuto: "Più è lunga, più il risultato è preciso", pred: 10, min: 3, max: 60},
		{chiave: "speed.flussi", etichetta: "Connessioni in parallelo", aiuto: "Servono più connessioni per riempire le linee veloci", pred: 4, min: 1, max: 32},
		{chiave: "speed.pacchetti", etichetta: "Pacchetti per i persi", aiuto: "Quanti ping inviare per contare i pacchetti persi", pred: 50, min: 5, max: 1000},
		{chiave: "speed.intervallo", etichetta: "Intervallo tra i pacchetti (ms)", aiuto: "Pausa tra un ping e il successivo", pred: 100, min: 10, max: 5000},
		{chiave: "speed.timeout", etichetta: "Attesa risposta (ms)", aiuto: "Oltre questo tempo il pacchetto è considerato perso", pred: 1000, min: 50, max: 10000},
		{chiave: "speed.porta", etichetta: "Porta per il test in LAN", aiuto: "Deve essere uguale su entrambi i PC", pred: speed.PortaLAN, min: 1024, max: 65535},
	}}

	download, upload := nuovoRiquadro("Download"), nuovoRiquadro("Upload")
	latenza, jitter := nuovoRiquadro("Latenza (ping)"), nuovoRiquadro("Jitter")
	persi, colleg := nuovoRiquadro("Pacchetti persi"), nuovoRiquadro("Collegamento")
	griglia := container.NewGridWithColumns(3,
		download.contenuto, upload.contenuto, colleg.contenuto,
		latenza.contenuto, jitter.contenuto, persi.contenuto,
	)
	azzera := func() {
		for _, r := range []*riquadro{download, upload, latenza, jitter, persi, colleg} {
			r.valore.SetText("—")
			r.nota.SetText("")
		}
	}

	// Parte visibile solo per la rete locale.
	altroPC := widget.NewEntry()
	altroPC.SetPlaceHolder("Indirizzo dell'altro PC con Anynet in \"Ricevi test\" (facoltativo)")
	statoRicevi := widget.NewLabel("")
	statoRicevi.Wrapping = fyne.TextWrapWord
	var ricevitore *speed.Ricevitore
	var ricevi *widget.Button
	ricevi = widget.NewButtonWithIcon("Ricevi test da un altro PC", theme.DownloadIcon(), func() {
		if ricevitore != nil {
			ricevitore.Chiudi()
			ricevitore = nil
			ricevi.SetText("Ricevi test da un altro PC")
			statoRicevi.SetText("")
			return
		}
		r, err := speed.AvviaRicevitore(imp.int("speed.porta"))
		if err != nil {
			statoRicevi.SetText(err.Error())
			return
		}
		ricevitore = r
		ricevi.SetText("Smetti di ricevere")
		ip, _ := speed.IPLocale("1.1.1.1")
		testo := "Questo PC è pronto."
		if ip != nil {
			testo = fmt.Sprintf("Questo PC è pronto: sull'altro PC scrivi %s e premi Avvia test.", ip)
		}
		statoRicevi.SetText(testo + " Se Windows chiede il permesso, consenti l'accesso alle reti private.")
	})
	spiegaLAN := widget.NewLabel("Senza un secondo PC misuro collegamento e pacchetti persi verso il router. " +
		"Per la vera velocità della rete locale avvia Anynet anche su un altro PC, premi lì \"Ricevi test\" e scrivi qui il suo indirizzo.")
	spiegaLAN.Wrapping = fyne.TextWrapWord
	spiegaLAN.Importance = widget.LowImportance
	parteLAN := container.NewVBox(altroPC, spiegaLAN, container.NewBorder(nil, nil, ricevi, nil, statoRicevi))

	spiegaWAN := widget.NewLabel("La velocità si misura con il server pubblico di Cloudflare (speed.cloudflare.com), i pacchetti persi con dei ping verso 1.1.1.1.")
	spiegaWAN.Wrapping = fyne.TextWrapWord
	spiegaWAN.Importance = widget.LowImportance

	dove := widget.NewRadioGroup([]string{"Internet (WAN)", "Rete locale (LAN)"}, nil)
	dove.Horizontal = true
	dove.Required = true
	dove.OnChanged = func(s string) {
		lan := s == "Rete locale (LAN)"
		parteLAN.Hidden, spiegaWAN.Hidden = !lan, lan
		parteLAN.Refresh()
		spiegaWAN.Refresh()
	}
	dove.SetSelected("Internet (WAN)")

	stato := widget.NewLabel("Scegli Internet o Rete locale e premi Avvia test.")
	stato.Wrapping = fyne.TextWrapWord
	barra := widget.NewProgressBar()
	barra.Hide()

	var annulla context.CancelFunc
	var avvia *widget.Button
	riposo := func(msg string) {
		fyne.Do(func() {
			annulla = nil
			avvia.SetText("Avvia test")
			avvia.SetIcon(theme.MediaPlayIcon())
			barra.Hide()
			stato.SetText(msg)
			dove.Enable()
		})
	}
	avvia = widget.NewButtonWithIcon("Avvia test", theme.MediaPlayIcon(), func() {
		if annulla != nil {
			annulla()
			return
		}
		o := opzioniSpeed{
			durata:     time.Duration(imp.int("speed.durata")) * time.Second,
			flussi:     imp.int("speed.flussi"),
			pacchetti:  imp.int("speed.pacchetti"),
			intervallo: imp.ms("speed.intervallo"),
			timeout:    imp.ms("speed.timeout"),
			porta:      imp.int("speed.porta"),
		}
		lan := dove.Selected == "Rete locale (LAN)"
		altro := strings.TrimSpace(altroPC.Text)
		ctx, cancel := context.WithCancel(context.Background())
		annulla = cancel
		avvia.SetText("Ferma")
		avvia.SetIcon(theme.MediaStopIcon())
		dove.Disable()
		azzera()
		barra.SetValue(0)
		barra.Show()

		r := risultatiSpeed{download, upload, latenza, jitter, persi, colleg}
		passo := func(msg string) { fyne.Do(func() { stato.SetText(msg) }) }
		avanz := func(da, peso float64) func(float64) {
			return func(f float64) { fyne.Do(func() { barra.SetValue(da + peso*f) }) }
		}
		go func() {
			defer cancel()
			var err error
			if lan {
				err = testLAN(ctx, o, altro, r, passo, avanz)
			} else {
				err = testInternet(ctx, o, r, passo, avanz)
			}
			switch {
			case ctx.Err() != nil:
				riposo("Test fermato.")
			case err != nil:
				riposo(err.Error())
			default:
				riposo("Test completato.")
			}
		}()
	})
	avvia.Importance = widget.HighImportance

	alto := container.NewVBox(
		intestazione("Speed check", "Misura la velocità della connessione e quanti pacchetti vanno persi, verso internet o dentro la rete di casa.", func() { imp.mostra(w) }),
		dove,
		spiegaWAN,
		parteLAN,
		avvia,
		barra,
		stato,
	)
	return container.NewBorder(alto, nil, nil, nil, container.NewVScroll(griglia))
}

type opzioniSpeed struct {
	durata, intervallo, timeout time.Duration
	flussi, pacchetti, porta    int
}

type risultatiSpeed struct {
	download, upload, latenza, jitter, persi, colleg *riquadro
}

// mostraCollegamento riempie il riquadro con la scheda di rete in uso.
func (r risultatiSpeed) mostraCollegamento(c speed.Collegamento) {
	tipo := "Cavo"
	if c.Wifi {
		tipo = "Wi-Fi"
	}
	nota := tipo
	if c.Nome != "" {
		nota = c.Nome + " (" + strings.ToLower(tipo) + ")"
	}
	if c.VelocitaMbit == 0 {
		r.colleg.mostra(tipo, nota)
		return
	}
	v := mbps(c.VelocitaMbit)
	if c.RicezioneMbit > 0 {
		v = mbps(c.RicezioneMbit) + " / " + mbps(c.VelocitaMbit)
	}
	r.colleg.mostra(v, nota+": velocità massima della scheda, non quella reale")
}

func (r risultatiSpeed) mostraPerdite(p speed.Perdite, verso string) {
	if p.Ricevuti == 0 {
		r.latenza.mostra("nessuna risposta", verso+" non risponde ai ping")
	} else {
		r.latenza.mostra(tempo(p.Media), fmt.Sprintf("verso %s (min %s, max %s)", verso, tempo(p.Min), tempo(p.Max)))
		r.jitter.mostra(tempo(p.Jitter), giudizioJitter(p.Jitter))
	}
	nota := fmt.Sprintf("%d su %d: %s", p.Persi(), p.Inviati, giudizioPersi(p.Percentuale()))
	if p.Metodo == "tcp" {
		nota += " (misura via TCP, meno precisa)"
	}
	r.persi.mostra(fmt.Sprintf("%.1f%%", p.Percentuale()), nota)
}

func testInternet(ctx context.Context, o opzioniSpeed, r risultatiSpeed, passo func(string), avanz func(da, peso float64) func(float64)) error {
	c, err := speed.TrovaCollegamento()
	if err != nil {
		return err
	}
	r.mostraCollegamento(c)

	passo("Conto i pacchetti persi verso internet…")
	av := avanz(0, 0.2)
	p, err := speed.MisuraPerdite(ctx, pingInternet, o.pacchetti, o.intervallo, o.timeout, func(f, n int) { av(float64(f) / float64(n)) })
	if err != nil {
		return err
	}
	r.mostraPerdite(p, "internet")

	passo("Misuro la velocità di download…")
	av = avanz(0.2, 0.4)
	giu, err := speed.DownloadHTTP(ctx, speed.URLDownload, o.flussi, o.durata, func(m, f float64) {
		av(f)
		r.download.mostra(mbps(m), "misura in corso…")
	})
	if err != nil {
		return erroreInternet(ctx, err)
	}
	r.download.mostra(mbps(giu), giudizioBanda(giu))

	passo("Misuro la velocità di upload…")
	av = avanz(0.6, 0.4)
	su, err := speed.UploadHTTP(ctx, speed.URLUpload, o.flussi, o.durata, func(m, f float64) {
		av(f)
		r.upload.mostra(mbps(m), "misura in corso…")
	})
	if err != nil {
		return erroreInternet(ctx, err)
	}
	r.upload.mostra(mbps(su), giudizioBanda(su))
	return nil
}

func erroreInternet(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errors.New("non riesco a raggiungere il server di prova su internet: " + err.Error())
}

func testLAN(ctx context.Context, o opzioniSpeed, altro string, r risultatiSpeed, passo func(string), avanz func(da, peso float64) func(float64)) error {
	c, err := speed.TrovaCollegamento()
	if err != nil {
		return err
	}
	r.mostraCollegamento(c)

	var verso net.IP
	nome := "il router"
	if altro != "" {
		if verso, err = ipv4(altro); err != nil {
			return err
		}
		nome = altro
	} else if c.Gateway != nil {
		verso = c.Gateway
		nome = "il router " + c.Gateway.String()
	} else {
		return errors.New("non trovo il router: scrivi l'indirizzo di un altro dispositivo della rete")
	}

	peso := 1.0
	if altro != "" {
		peso = 0.2
	}
	passo("Conto i pacchetti persi verso " + nome + "…")
	av := avanz(0, peso)
	p, err := speed.MisuraPerdite(ctx, verso, o.pacchetti, o.intervallo, o.timeout, func(f, n int) { av(float64(f) / float64(n)) })
	if err != nil {
		return err
	}
	r.mostraPerdite(p, nome)

	if altro == "" {
		r.download.mostra("—", "serve Anynet in \"Ricevi test\" su un altro PC")
		r.upload.mostra("—", "serve Anynet in \"Ricevi test\" su un altro PC")
		return nil
	}

	ind := net.JoinHostPort(verso.String(), strconv.Itoa(o.porta))
	passo("Misuro la velocità da " + altro + " a questo PC…")
	av = avanz(0.2, 0.4)
	giu, err := speed.DownloadLAN(ctx, ind, o.flussi, o.durata, func(m, f float64) {
		av(f)
		r.download.mostra(mbps(m), "misura in corso…")
	})
	if err != nil {
		return err
	}
	r.download.mostra(mbps(giu), "da "+altro+" a questo PC")

	passo("Misuro la velocità da questo PC a " + altro + "…")
	av = avanz(0.6, 0.4)
	su, err := speed.UploadLAN(ctx, ind, o.flussi, o.durata, func(m, f float64) {
		av(f)
		r.upload.mostra(mbps(m), "misura in corso…")
	})
	if err != nil {
		return err
	}
	r.upload.mostra(mbps(su), "da questo PC a "+altro)
	return nil
}

func mbps(v float64) string {
	switch {
	case v >= 1000:
		return fmt.Sprintf("%.2f Gbit/s", v/1000)
	case v >= 100:
		return fmt.Sprintf("%.0f Mbit/s", v)
	default:
		return fmt.Sprintf("%.1f Mbit/s", v)
	}
}

func giudizioPersi(p float64) string {
	switch {
	case p == 0:
		return "ottimo"
	case p < 1:
		return "buono"
	case p < 5:
		return "qualche perdita, da tenere d'occhio"
	default:
		return "troppi pacchetti persi"
	}
}

func giudizioJitter(j time.Duration) string {
	switch {
	case j < 5*time.Millisecond:
		return "stabile, ottimo per chiamate e giochi"
	case j < 30*time.Millisecond:
		return "abbastanza stabile"
	default:
		return "instabile: chiamate e giochi possono scattare"
	}
}

func giudizioBanda(m float64) string {
	switch {
	case m >= 100:
		return "molto veloce"
	case m >= 30:
		return "veloce"
	case m >= 10:
		return "sufficiente per video in HD"
	default:
		return "lenta"
	}
}
