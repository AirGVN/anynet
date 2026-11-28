package nat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNoUPnP indica che il router non ha risposto via UPnP
// (spesso perché l'UPnP è disattivato nelle impostazioni del router).
var ErrNoUPnP = errors.New("il router non risponde via UPnP")

// IPWANRouter chiede al router, via UPnP, il suo indirizzo IP sul lato Internet (WAN).
func IPWANRouter(ctx context.Context) (net.IP, error) {
	posizioni := cercaRouter(ctx, 2*time.Second)
	if len(posizioni) == 0 {
		return nil, ErrNoUPnP
	}
	client := &http.Client{Timeout: 3 * time.Second}
	for _, loc := range posizioni {
		ctrl, tipo, err := servizioWAN(ctx, client, loc)
		if err != nil {
			continue
		}
		ip, err := chiediIPEsterno(ctx, client, ctrl, tipo)
		if err == nil {
			return ip, nil
		}
	}
	return nil, ErrNoUPnP
}

// cercaRouter manda una richiesta SSDP in multicast e raccoglie gli indirizzi
// delle descrizioni dei dispositivi che rispondono.
func cercaRouter(ctx context.Context, attesa time.Duration) []string {
	conn, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return nil
	}
	defer conn.Close()
	dest := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
	for _, st := range []string{
		"urn:schemas-upnp-org:device:InternetGatewayDevice:1",
		"urn:schemas-upnp-org:device:InternetGatewayDevice:2",
		"urn:schemas-upnp-org:service:WANIPConnection:1",
		"urn:schemas-upnp-org:service:WANPPPConnection:1",
	} {
		msg := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: " + st + "\r\n\r\n"
		conn.WriteTo([]byte(msg), dest)
	}

	scadenza := time.Now().Add(attesa)
	if d, ok := ctx.Deadline(); ok && d.Before(scadenza) {
		scadenza = d
	}
	conn.SetReadDeadline(scadenza)

	visto := map[string]bool{}
	var out []string
	buf := make([]byte, 2048)
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			break
		}
		if loc := leggiLocation(buf[:n]); loc != "" && !visto[loc] {
			visto[loc] = true
			out = append(out, loc)
		}
	}
	return out
}

func leggiLocation(risposta []byte) string {
	sc := bufio.NewScanner(bytes.NewReader(risposta))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), "location") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

type descrizione struct {
	URLBase string      `xml:"URLBase"`
	Device  dispositivo `xml:"device"`
}

type dispositivo struct {
	Servizi     []servizio    `xml:"serviceList>service"`
	Dispositivi []dispositivo `xml:"deviceList>device"`
}

type servizio struct {
	Tipo       string `xml:"serviceType"`
	ControlURL string `xml:"controlURL"`
}

// servizioWAN scarica la descrizione del router e trova il servizio WANIP/WANPPP.
func servizioWAN(ctx context.Context, client *http.Client, loc string) (ctrl, tipo string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loc, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	dati, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", "", err
	}
	return trovaServizioWAN(dati, loc)
}

func trovaServizioWAN(dati []byte, loc string) (ctrl, tipo string, err error) {
	var d descrizione
	if err := xml.Unmarshal(dati, &d); err != nil {
		return "", "", err
	}
	base := loc
	if d.URLBase != "" {
		base = d.URLBase
	}
	var cerca func(dispositivo) *servizio
	cerca = func(dv dispositivo) *servizio {
		for i, s := range dv.Servizi {
			if strings.Contains(s.Tipo, "WANIPConnection") || strings.Contains(s.Tipo, "WANPPPConnection") {
				return &dv.Servizi[i]
			}
		}
		for _, figlio := range dv.Dispositivi {
			if s := cerca(figlio); s != nil {
				return s
			}
		}
		return nil
	}
	s := cerca(d.Device)
	if s == nil {
		return "", "", errors.New("servizio WAN non trovato")
	}
	b, err := url.Parse(base)
	if err != nil {
		return "", "", err
	}
	r, err := url.Parse(strings.TrimSpace(s.ControlURL))
	if err != nil {
		return "", "", err
	}
	return b.ResolveReference(r).String(), strings.TrimSpace(s.Tipo), nil
}

func chiediIPEsterno(ctx context.Context, client *http.Client, ctrl, tipo string) (net.IP, error) {
	corpo := `<?xml version="1.0"?>` +
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">` +
		`<s:Body><u:GetExternalIPAddress xmlns:u="` + tipo + `"/></s:Body></s:Envelope>`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ctrl, strings.NewReader(corpo))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"`+tipo+`#GetExternalIPAddress"`)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	dati, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return leggiIPEsterno(dati)
}

func leggiIPEsterno(dati []byte) (net.IP, error) {
	s := string(dati)
	i := strings.Index(s, "NewExternalIPAddress")
	if i < 0 {
		return nil, errors.New("risposta UPnP senza indirizzo")
	}
	s = s[i:]
	a := strings.Index(s, ">")
	b := strings.Index(s, "<")
	if a < 0 || b < 0 || b < a {
		return nil, errors.New("risposta UPnP non valida")
	}
	ip := net.ParseIP(strings.TrimSpace(s[a+1 : b]))
	if ip == nil || ip.IsUnspecified() {
		return nil, errors.New("il router non ha ancora un IP WAN")
	}
	if ip4 := ip.To4(); ip4 != nil {
		return ip4, nil
	}
	return ip, nil
}
