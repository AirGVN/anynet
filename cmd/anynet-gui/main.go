// Anynet GUI: multitool di diagnostica di rete, uno strumento per scheda.
package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func main() {
	a := app.NewWithID("it.airgvn.anynet")
	a.SetIcon(icona())

	if !istanzaAttiva() {
		avvia(a)
		a.Run()
		return
	}

	// Anynet è già aperto: si chiede cosa fare.
	scelta := a.NewWindow("Anynet è già aperto")
	scelta.SetFixedSize(true)
	riapri := widget.NewButtonWithIcon("Riapri quello già aperto", theme.ViewRestoreIcon(), func() {
		mostraIstanza()
		a.Quit()
	})
	riapri.Importance = widget.HighImportance
	nuovo := widget.NewButtonWithIcon("Avvia un nuovo Anynet", theme.ContentAddIcon(), func() {
		avvia(a)
		scelta.Close()
	})
	testo := widget.NewLabel("Anynet è già in esecuzione su questo PC (forse è vicino all'orologio).\nVuoi riaprire quello già aperto o avviarne uno nuovo?")
	scelta.SetContent(container.NewPadded(container.NewVBox(testo, riapri, nuovo)))
	scelta.SetCloseIntercept(a.Quit)
	scelta.CenterOnScreen()
	scelta.ShowAndRun()
}

// avvia apre la finestra principale di Anynet.
func avvia(a fyne.App) {
	w := a.NewWindow("Anynet")
	w.Resize(fyne.NewSize(900, 720))
	w.SetContent(costruisci(a, w))
	w.SetMaster()
	areaNotifica(a, w)
	ascoltaIstanze(func() { riporta(w) })
	w.CenterOnScreen()
	w.Show()
}

// areaNotifica mette Anynet vicino all'orologio: la X nasconde la finestra
// (Anynet resta attivo lì), mentre "Esci" dal menu dell'icona lo chiude
// davvero. Ridurre a icona resta il normale comportamento di Windows.
func areaNotifica(a fyne.App, w fyne.Window) {
	desk, ok := a.(desktop.App)
	if !ok {
		return
	}
	desk.SetSystemTrayMenu(fyne.NewMenu("Anynet",
		fyne.NewMenuItem("Apri Anynet", func() { riporta(w) }),
		fyne.NewMenuItemSeparator(),
		&fyne.MenuItem{Label: "Esci", IsQuit: true, Action: a.Quit},
	))
	// L'icona va impostata: senza, Fyne va in crash all'avvio.
	if ic := a.Icon(); ic != nil {
		desk.SetSystemTrayIcon(ic)
	}
	w.SetCloseIntercept(func() {
		w.Hide()
		a.SendNotification(fyne.NewNotification("Anynet è ancora aperto",
			"L'ho spostato vicino all'orologio, in basso a destra. Clicca la sua icona e scegli Apri Anynet per riaprirlo, oppure Esci per chiuderlo."))
	})
}

// costruisci crea il contenuto della finestra: menu laterale e schede.
func costruisci(a fyne.App, w fyne.Window) fyne.CanvasObject {
	porte := nuovoTestPorte(a, w)
	var schede *container.AppTabs
	disc := nuovaDiscovery(a, w, func(ip string) {
		// Dalla Discovery si passa al test porte del dispositivo scelto.
		porte.imposta(ip)
		schede.SelectIndex(1)
	})

	schede = container.NewAppTabs(
		container.NewTabItemWithIcon("Discovery", theme.SearchIcon(), disc.contenuto),
		container.NewTabItemWithIcon("Port forwarding test", theme.ComputerIcon(), porte.contenuto),
		container.NewTabItemWithIcon("NAT Checker", theme.HomeIcon(), schedaNAT(a, w)),
		container.NewTabItemWithIcon("Ping", theme.MediaPlayIcon(), nuovoPing(a, w)),
		container.NewTabItemWithIcon("Speed check", theme.MediaFastForwardIcon(), schedaSpeed(a, w)),
		container.NewTabItemWithIcon("IP Watchdog", theme.VisibilityIcon(), schedaWatchdog(a, w)),
		container.NewTabItemWithIcon("Traceroute", theme.NavigateNextIcon(), prossimamente("Traceroute", "Mostra il percorso dei pacchetti verso una destinazione, router dopo router.")),
		container.NewTabItemWithIcon("DNS", theme.InfoIcon(), prossimamente("DNS", "Cerca indirizzi e record DNS di un nome di dominio.")),
	)
	schede.SetTabLocation(container.TabLocationLeading)

	avviso := widget.NewLabel("Usa Anynet solo su reti e dispositivi per cui hai l'autorizzazione.")
	avviso.TextStyle = fyne.TextStyle{Italic: true}
	avviso.Importance = widget.LowImportance

	return container.NewBorder(nil, avviso, nil, nil, schede)
}

// intestazione è la parte alta di ogni scheda: titolo, descrizione e,
// se impostazioni non è nil, l'ingranaggio che le apre.
func intestazione(titolo, descrizione string, impostazioni func()) fyne.CanvasObject {
	t := widget.NewLabelWithStyle(titolo, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	t.SizeName = theme.SizeNameSubHeadingText
	d := widget.NewLabel(descrizione)
	d.Wrapping = fyne.TextWrapWord
	testo := container.NewVBox(t, d)
	if impostazioni == nil {
		return testo
	}
	ingranaggio := widget.NewButtonWithIcon("", theme.SettingsIcon(), impostazioni)
	ingranaggio.Importance = widget.LowImportance
	return container.NewBorder(nil, nil, nil, container.NewVBox(ingranaggio), testo)
}

func prossimamente(titolo, descrizione string) fyne.CanvasObject {
	return container.NewBorder(
		intestazione(titolo, descrizione, nil), nil, nil, nil,
		container.NewCenter(widget.NewLabel("In arrivo in una prossima versione.")),
	)
}

func valore(s, predefinito string) string {
	if s == "" {
		return predefinito
	}
	return s
}
