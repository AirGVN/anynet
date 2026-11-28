package main

import (
	"context"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/watchdog"
)

// confAvvisi sono i modi di avviso di IP Watchdog, salvati nelle preferenze.
type confAvvisi struct {
	desktop, suono, primoPiano, ripristino bool

	email                                   bool
	emailServer, emailUtente, emailPassword string
	emailMittente, emailDestinatari         string
	emailPorta                              int
	http                                    bool
	httpAllarme, httpRipristino             string
	telegram                                bool
	telegramToken, telegramChat             string
	ntfy                                    bool
	ntfyURL                                 string
	webhook                                 bool
	webhookURL                              string
}

func caricaAvvisi(a fyne.App) confAvvisi {
	p := a.Preferences()
	s := func(k string) string { return p.String("watchdog." + k) }
	b := func(k string, pred bool) bool { return p.BoolWithFallback("watchdog."+k, pred) }
	return confAvvisi{
		desktop: b("desktop", true), suono: b("suono", true), primoPiano: b("primopiano", false), ripristino: b("ripristino", true),
		email: b("email", false), emailServer: s("email.server"), emailPorta: p.IntWithFallback("watchdog.email.porta", 587),
		emailUtente: s("email.utente"), emailPassword: s("email.password"), emailMittente: s("email.mittente"), emailDestinatari: s("email.destinatari"),
		http: b("http", false), httpAllarme: s("http.allarme"), httpRipristino: s("http.ripristino"),
		telegram: b("telegram", false), telegramToken: s("telegram.token"), telegramChat: s("telegram.chat"),
		ntfy: b("ntfy", false), ntfyURL: s("ntfy.url"),
		webhook: b("webhook", false), webhookURL: s("webhook.url"),
	}
}

func (c confAvvisi) salva(a fyne.App) {
	p := a.Preferences()
	s := func(k, v string) { p.SetString("watchdog."+k, strings.TrimSpace(v)) }
	b := func(k string, v bool) { p.SetBool("watchdog."+k, v) }
	b("desktop", c.desktop)
	b("suono", c.suono)
	b("primopiano", c.primoPiano)
	b("ripristino", c.ripristino)
	b("email", c.email)
	s("email.server", c.emailServer)
	p.SetInt("watchdog.email.porta", c.emailPorta)
	s("email.utente", c.emailUtente)
	p.SetString("watchdog.email.password", c.emailPassword)
	s("email.mittente", c.emailMittente)
	s("email.destinatari", c.emailDestinatari)
	b("http", c.http)
	s("http.allarme", c.httpAllarme)
	s("http.ripristino", c.httpRipristino)
	b("telegram", c.telegram)
	s("telegram.token", c.telegramToken)
	s("telegram.chat", c.telegramChat)
	b("ntfy", c.ntfy)
	s("ntfy.url", c.ntfyURL)
	b("webhook", c.webhook)
	s("webhook.url", c.webhookURL)
}

func (c confAvvisi) emailCanale() watchdog.Canale {
	return watchdog.Email{Server: strings.TrimSpace(c.emailServer), Porta: c.emailPorta, Utente: strings.TrimSpace(c.emailUtente),
		Password: c.emailPassword, Mittente: c.emailMittente, Destinatari: c.emailDestinatari}
}
func (c confAvvisi) httpCanale() watchdog.Canale {
	return watchdog.HTTP{URLAllarme: strings.TrimSpace(c.httpAllarme), URLRipristino: strings.TrimSpace(c.httpRipristino)}
}
func (c confAvvisi) telegramCanale() watchdog.Canale {
	return watchdog.Telegram{Token: strings.TrimSpace(c.telegramToken), Chat: strings.TrimSpace(c.telegramChat)}
}
func (c confAvvisi) ntfyCanale() watchdog.Canale { return watchdog.Ntfy{URL: c.ntfyURL} }
func (c confAvvisi) webhookCanale() watchdog.Canale {
	return watchdog.Webhook{URL: strings.TrimSpace(c.webhookURL)}
}

// canali restituisce i canali di rete attivi (notifica e suono a parte).
func (c confAvvisi) canali() []watchdog.Canale {
	var out []watchdog.Canale
	if c.email {
		out = append(out, c.emailCanale())
	}
	if c.http {
		out = append(out, c.httpCanale())
	}
	if c.telegram {
		out = append(out, c.telegramCanale())
	}
	if c.ntfy {
		out = append(out, c.ntfyCanale())
	}
	if c.webhook {
		out = append(out, c.webhookCanale())
	}
	return out
}

// mostraAvvisi apre la finestra in cui si scelgono i modi di avviso.
func mostraAvvisi(a fyne.App, w fyne.Window) {
	c := caricaAvvisi(a)

	spunta := func(testo string, v bool) *widget.Check {
		k := widget.NewCheck(testo, nil)
		k.SetChecked(v)
		return k
	}
	campo := func(v, suggerimento string) *widget.Entry {
		e := widget.NewEntry()
		e.SetText(v)
		e.SetPlaceHolder(suggerimento)
		return e
	}
	nota := func(t string) *widget.Label {
		l := widget.NewLabel(t)
		l.Wrapping = fyne.TextWrapWord
		l.Importance = widget.LowImportance
		return l
	}

	// Sul PC
	desktop := spunta("Notifica di Windows", c.desktop)
	suono := spunta("Suono di allarme", c.suono)
	primo := spunta("Porta Anynet in primo piano", c.primoPiano)
	ripr := spunta("Avvisa anche quando un dispositivo torna a rispondere", c.ripristino)
	provaPC := widget.NewButton("Prova", func() {
		av := watchdog.AvvisoDiProva()
		if desktop.Checked {
			a.SendNotification(fyne.NewNotification(av.Oggetto, av.Testo))
		}
		if suono.Checked {
			suonoAllarme()
		}
	})

	// Email
	email := spunta("Invia una email", c.email)
	server := campo(c.emailServer, "es. smtp.gmail.com")
	porta := campo(strconv.Itoa(c.emailPorta), "587")
	utente := campo(c.emailUtente, "es. nome@gmail.com")
	password := widget.NewPasswordEntry()
	password.SetText(c.emailPassword)
	mitt := campo(c.emailMittente, "se vuoto uguale all'utente")
	dest := campo(c.emailDestinatari, "uno o più indirizzi separati da virgola")

	// HTTP
	httpOn := spunta("Chiama un indirizzo web (GET)", c.http)
	allarme := campo(c.httpAllarme, "es. http://192.168.1.50/allarme?zona=5")
	ripristino := campo(c.httpRipristino, "facoltativo, chiamato quando torna")

	// Telegram
	tg := spunta("Invia un messaggio Telegram", c.telegram)
	tgToken := campo(c.telegramToken, "token del bot, da @BotFather")
	tgChat := campo(c.telegramChat, "ID della chat, es. 123456789")

	// ntfy
	nt := spunta("Notifica push sul telefono", c.ntfy)
	ntURL := campo(c.ntfyURL, "es. https://ntfy.sh/il-mio-argomento-segreto")

	// Webhook
	wh := spunta("Scrivi in una chat", c.webhook)
	whURL := campo(c.webhookURL, "indirizzo del webhook")

	leggi := func() confAvvisi {
		p, err := strconv.Atoi(strings.TrimSpace(porta.Text))
		if err != nil || p < 1 || p > 65535 {
			p = 587
		}
		return confAvvisi{
			desktop: desktop.Checked, suono: suono.Checked, primoPiano: primo.Checked, ripristino: ripr.Checked,
			email: email.Checked, emailServer: server.Text, emailPorta: p, emailUtente: utente.Text, emailPassword: password.Text,
			emailMittente: mitt.Text, emailDestinatari: dest.Text,
			http: httpOn.Checked, httpAllarme: allarme.Text, httpRipristino: ripristino.Text,
			telegram: tg.Checked, telegramToken: tgToken.Text, telegramChat: tgChat.Text,
			ntfy: nt.Checked, ntfyURL: ntURL.Text,
			webhook: wh.Checked, webhookURL: whURL.Text,
		}
	}
	// prova invia un avviso di prova con i dati scritti (anche non salvati).
	prova := func(canale func(confAvvisi) watchdog.Canale) *fyne.Container {
		esito := widget.NewLabel("")
		esito.Wrapping = fyne.TextWrapWord
		var b *widget.Button
		b = widget.NewButtonWithIcon("Invia una prova", theme.MailSendIcon(), func() {
			ch := canale(leggi())
			b.Disable()
			esito.SetText("Invio in corso…")
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
				defer cancel()
				err := ch.Invia(ctx, watchdog.AvvisoDiProva())
				fyne.Do(func() {
					b.Enable()
					if err != nil {
						esito.SetText("Non riuscito: " + err.Error())
						esito.Importance = widget.DangerImportance
					} else {
						esito.SetText("Inviato! Controlla di averlo ricevuto.")
						esito.Importance = widget.SuccessImportance
					}
					esito.Refresh()
				})
			}()
		})
		return container.NewBorder(nil, nil, b, nil, esito)
	}
	modulo := func(voci ...*widget.FormItem) *widget.Form { return widget.NewForm(voci...) }
	voce := func(t string, o fyne.CanvasObject) *widget.FormItem { return widget.NewFormItem(t, o) }

	sezioni := widget.NewAccordion(
		widget.NewAccordionItem("Sul PC", container.NewVBox(desktop, suono, primo, ripr, container.NewHBox(provaPC))),
		widget.NewAccordionItem("Email", container.NewVBox(email,
			modulo(voce("Server SMTP", server), voce("Porta", porta), voce("Utente", utente), voce("Password", password),
				voce("Mittente", mitt), voce("Destinatari", dest)),
			nota("Porta 465: connessione cifrata diretta; 587: STARTTLS. Con Gmail serve una \"password per le app\"."),
			prova(confAvvisi.emailCanale))),
		widget.NewAccordionItem("Chiamata HTTP", container.NewVBox(httpOn,
			modulo(voce("Allarme", allarme), voce("Ripristino", ripristino)),
			nota("Per centrali d'allarme, PLC, domotica. Negli indirizzi puoi usare {ip}, {nome} e {messaggio}: verranno sostituiti con i dati del dispositivo."),
			prova(confAvvisi.httpCanale))),
		widget.NewAccordionItem("Telegram", container.NewVBox(tg,
			modulo(voce("Token", tgToken), voce("Chat", tgChat)),
			nota("Crea un bot con @BotFather, scrivigli un messaggio, poi apri api.telegram.org/bot<token>/getUpdates per leggere l'ID della chat."),
			prova(confAvvisi.telegramCanale))),
		widget.NewAccordionItem("Telefono (ntfy)", container.NewVBox(nt,
			modulo(voce("Argomento", ntURL)),
			nota("Installa l'app gratuita ntfy su Android o iPhone e iscriviti allo stesso argomento. Scegli un nome difficile da indovinare: chi lo conosce legge gli avvisi."),
			prova(confAvvisi.ntfyCanale))),
		widget.NewAccordionItem("Chat (Discord, Slack, Teams)", container.NewVBox(wh,
			modulo(voce("Webhook", whURL)),
			nota("Nelle impostazioni del canale crea un \"webhook in entrata\" e incolla qui il suo indirizzo."),
			prova(confAvvisi.webhookCanale))),
	)
	sezioni.Open(0)

	d := dialog.NewCustomConfirm("Avvisi di IP Watchdog", "Salva", "Annulla",
		container.NewVScroll(container.NewVBox(nota("Scegli come vuoi essere avvisato quando un dispositivo smette di rispondere. Puoi attivarne quanti vuoi."), sezioni)),
		func(ok bool) {
			if ok {
				leggi().salva(a)
			}
		}, w)
	d.Resize(fyne.NewSize(620, 560))
	d.Show()
}
