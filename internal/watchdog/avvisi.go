package watchdog

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Avviso è il messaggio da inviare per uno o più eventi dello stesso giro.
type Avviso struct {
	Oggetto string
	Testo   string
	Eventi  []Evento
}

// NuovoAvviso compone oggetto e testo per gli eventi indicati.
func NuovoAvviso(eventi []Evento) Avviso {
	var caduti, tornati []string
	for _, e := range eventi {
		if e.Caduto {
			caduti = append(caduti, e.Host.Etichetta())
		} else {
			tornati = append(tornati, e.Host.Etichetta()+" dopo "+Durata(e.Durata))
		}
	}
	var ogg string
	switch {
	case len(caduti) == 1 && len(tornati) == 0:
		ogg = caduti[0] + " non risponde"
	case len(caduti) > 1 && len(tornati) == 0:
		ogg = fmt.Sprintf("%d dispositivi non rispondono", len(caduti))
	case len(caduti) == 0 && len(tornati) == 1:
		ogg = eventi[0].Host.Etichetta() + " è tornato online"
	case len(caduti) == 0:
		ogg = fmt.Sprintf("%d dispositivi sono tornati online", len(tornati))
	default:
		ogg = "Cambi di stato dei dispositivi"
	}
	var b strings.Builder
	ora := time.Now()
	if len(eventi) > 0 {
		ora = eventi[0].Ora
	}
	fmt.Fprintf(&b, "Anynet IP Watchdog, %s\n", ora.Format("02/01/2006 15:04:05"))
	if len(caduti) > 0 {
		b.WriteString("\nNon rispondono più:\n")
		for _, c := range caduti {
			b.WriteString("- " + c + "\n")
		}
	}
	if len(tornati) > 0 {
		b.WriteString("\nDi nuovo raggiungibili:\n")
		for _, t := range tornati {
			b.WriteString("- " + t + "\n")
		}
	}
	return Avviso{Oggetto: "[Anynet] " + ogg, Testo: b.String(), Eventi: eventi}
}

// AvvisoDiProva è il messaggio inviato dai pulsanti "Prova".
func AvvisoDiProva() Avviso {
	return Avviso{
		Oggetto: "[Anynet] Avviso di prova",
		Testo:   "Questo è un avviso di prova di Anynet IP Watchdog: se lo leggi, il canale funziona.",
	}
}

// Canale è un modo di inviare un avviso.
type Canale interface {
	Nome() string
	Invia(ctx context.Context, a Avviso) error
}

var clientHTTP = &http.Client{Timeout: 20 * time.Second}

func controllaRisposta(r *http.Response, err error) error {
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode < 200 || r.StatusCode > 299 {
		corpo, _ := io.ReadAll(io.LimitReader(r.Body, 300))
		return fmt.Errorf("il server ha risposto %s %s", r.Status, strings.TrimSpace(string(corpo)))
	}
	return nil
}

func richiesta(ctx context.Context, metodo, u, tipo string, corpo []byte) error {
	req, err := http.NewRequestWithContext(ctx, metodo, u, bytes.NewReader(corpo))
	if err != nil {
		return fmt.Errorf("indirizzo non valido: %w", err)
	}
	if tipo != "" {
		req.Header.Set("Content-Type", tipo)
	}
	req.Header.Set("User-Agent", "Anynet-IP-Watchdog")
	return controllaRisposta(clientHTTP.Do(req))
}

// ---------------------------------------------------------------- Email

// Email invia l'avviso via SMTP. Con la porta 465 usa TLS diretto,
// altrimenti STARTTLS quando il server lo offre.
type Email struct {
	Server      string
	Porta       int
	Utente      string
	Password    string
	Mittente    string // se vuoto usa Utente
	Destinatari string // separati da virgola
}

func (Email) Nome() string { return "Email" }

func (e Email) Invia(ctx context.Context, a Avviso) error {
	if e.Server == "" {
		return fmt.Errorf("manca il server SMTP")
	}
	mitt := strings.TrimSpace(e.Mittente)
	if mitt == "" {
		mitt = strings.TrimSpace(e.Utente)
	}
	var dest []string
	for _, d := range strings.FieldsFunc(e.Destinatari, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		dest = append(dest, d)
	}
	if mitt == "" || len(dest) == 0 {
		return fmt.Errorf("servono mittente (o utente) e almeno un destinatario")
	}
	porta := e.Porta
	if porta == 0 {
		porta = 587
	}
	ind := net.JoinHostPort(e.Server, strconv.Itoa(porta))
	tlsConf := &tls.Config{ServerName: e.Server}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", ind)
	if err != nil {
		return fmt.Errorf("non riesco a collegarmi a %s: %w", ind, err)
	}
	if scad, ok := ctx.Deadline(); ok {
		conn.SetDeadline(scad)
	}
	if porta == 465 {
		conn = tls.Client(conn, tlsConf)
	}
	c, err := smtp.NewClient(conn, e.Server)
	if err != nil {
		conn.Close()
		return fmt.Errorf("il server SMTP non risponde correttamente: %w", err)
	}
	defer c.Close()
	if porta != 465 {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(tlsConf); err != nil {
				return fmt.Errorf("connessione sicura non riuscita: %w", err)
			}
		}
	}
	if e.Utente != "" {
		if err := c.Auth(smtp.PlainAuth("", e.Utente, e.Password, e.Server)); err != nil {
			return fmt.Errorf("accesso rifiutato: %w", err)
		}
	}
	if err := c.Mail(mitt); err != nil {
		return fmt.Errorf("mittente rifiutato: %w", err)
	}
	for _, r := range dest {
		if err := c.Rcpt(r); err != nil {
			return fmt.Errorf("destinatario %s rifiutato: %w", r, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n",
		mitt, strings.Join(dest, ", "), mime.QEncoding.Encode("utf-8", a.Oggetto), time.Now().Format(time.RFC1123Z))
	w.Write([]byte(strings.ReplaceAll(a.Testo, "\n", "\r\n")))
	if err := w.Close(); err != nil {
		return fmt.Errorf("invio non riuscito: %w", err)
	}
	return c.Quit()
}

// ---------------------------------------------------------------- HTTP

// HTTP chiama un indirizzo web (GET), ad esempio quello di una centrale
// d'allarme, di un PLC o di una domotica. Negli indirizzi si possono usare
// {ip}, {nome} e {messaggio}: in quel caso la chiamata viene fatta una
// volta per ogni dispositivo.
type HTTP struct {
	URLAllarme    string // chiamato quando un dispositivo cade
	URLRipristino string // facoltativo: chiamato quando torna
}

func (HTTP) Nome() string { return "Chiamata HTTP" }

func (h HTTP) Invia(ctx context.Context, a Avviso) error {
	if h.URLAllarme == "" && h.URLRipristino == "" {
		return fmt.Errorf("manca l'indirizzo da chiamare")
	}
	if len(a.Eventi) == 0 { // prova
		u := h.URLAllarme
		if u == "" {
			u = h.URLRipristino
		}
		return richiesta(ctx, http.MethodGet, sostituisci(u, Host{Indirizzo: "0.0.0.0", Nome: "prova"}, a.Oggetto), "", nil)
	}
	fatti := map[string]bool{}
	for _, e := range a.Eventi {
		u := h.URLAllarme
		if !e.Caduto {
			u = h.URLRipristino
		}
		if u == "" {
			continue
		}
		u = sostituisci(u, e.Host, a.Oggetto)
		if fatti[u] {
			continue
		}
		fatti[u] = true
		if err := richiesta(ctx, http.MethodGet, u, "", nil); err != nil {
			return err
		}
	}
	return nil
}

func sostituisci(u string, h Host, msg string) string {
	return strings.NewReplacer(
		"{ip}", url.QueryEscape(h.Indirizzo),
		"{nome}", url.QueryEscape(h.Nome),
		"{messaggio}", url.QueryEscape(msg),
	).Replace(u)
}

// ---------------------------------------------------------------- Telegram

// Telegram invia un messaggio tramite un bot.
type Telegram struct {
	Token string
	Chat  string

	api string // per i test
}

func (Telegram) Nome() string { return "Telegram" }

func (t Telegram) Invia(ctx context.Context, a Avviso) error {
	if t.Token == "" || t.Chat == "" {
		return fmt.Errorf("servono il token del bot e l'ID della chat")
	}
	api := t.api
	if api == "" {
		api = "https://api.telegram.org"
	}
	corpo, _ := json.Marshal(map[string]string{"chat_id": t.Chat, "text": a.Oggetto + "\n\n" + a.Testo})
	return richiesta(ctx, http.MethodPost, api+"/bot"+t.Token+"/sendMessage", "application/json", corpo)
}

// ---------------------------------------------------------------- ntfy

// Ntfy invia una notifica push al telefono con l'app gratuita ntfy
// (https://ntfy.sh): basta iscriversi allo stesso argomento.
type Ntfy struct {
	URL string // es. https://ntfy.sh/il-mio-argomento-segreto
}

func (Ntfy) Nome() string { return "Notifica sul telefono (ntfy)" }

func (n Ntfy) Invia(ctx context.Context, a Avviso) error {
	u := strings.TrimSpace(n.URL)
	if u == "" {
		return fmt.Errorf("manca l'indirizzo dell'argomento ntfy")
	}
	if !strings.Contains(u, "://") {
		u = "https://ntfy.sh/" + strings.TrimPrefix(u, "/")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(a.Testo))
	if err != nil {
		return fmt.Errorf("indirizzo non valido: %w", err)
	}
	// Le intestazioni HTTP accettano solo ASCII: ntfy supporta la codifica RFC 2047.
	req.Header.Set("Title", mime.QEncoding.Encode("utf-8", a.Oggetto))
	prio := "default"
	for _, e := range a.Eventi {
		if e.Caduto {
			prio = "urgent"
		}
	}
	req.Header.Set("Priority", prio)
	if prio == "urgent" {
		req.Header.Set("Tags", "rotating_light")
	} else {
		req.Header.Set("Tags", "white_check_mark")
	}
	return controllaRisposta(clientHTTP.Do(req))
}

// ---------------------------------------------------------------- Webhook

// Webhook invia il messaggio a una chat tramite "incoming webhook":
// Discord, Slack, Microsoft Teams, Google Chat, Mattermost e simili.
type Webhook struct {
	URL string
}

func (Webhook) Nome() string { return "Chat (Discord, Slack, Teams…)" }

func (w Webhook) Invia(ctx context.Context, a Avviso) error {
	if w.URL == "" {
		return fmt.Errorf("manca l'indirizzo del webhook")
	}
	testo := "**" + a.Oggetto + "**\n" + a.Testo
	// "content" è il campo di Discord, "text" quello di Slack, Teams e Google Chat.
	corpo, _ := json.Marshal(map[string]string{"content": testo, "text": testo})
	return richiesta(ctx, http.MethodPost, w.URL, "application/json", corpo)
}
