package discovery

import (
	"context"
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// nome cerca il nome del dispositivo in tre modi insieme e tiene il
// migliore disponibile: DNS inverso (es. il router di casa o il dominio
// aziendale), NetBIOS (PC Windows e NAS) e mDNS/Bonjour (iPhone, Mac,
// stampanti, dispositivi smart).
func nome(ctx context.Context, ip net.IP) string {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	fonti := []func(context.Context, net.IP) string{nomeDNS, nomeNetBIOS, nomeMDNS}
	risultati := make([]chan string, len(fonti))
	for i, f := range fonti {
		risultati[i] = make(chan string, 1)
		go func(i int, f func(context.Context, net.IP) string) { risultati[i] <- f(ctx, ip) }(i, f)
	}
	// In ordine di preferenza: il primo nome non vuoto vince.
	for _, ch := range risultati {
		if n := <-ch; n != "" {
			return n
		}
	}
	return ""
}

func nomeDNS(ctx context.Context, ip net.IP) string {
	nomi, err := net.DefaultResolver.LookupAddr(ctx, ip.String())
	if err != nil || len(nomi) == 0 {
		return ""
	}
	return strings.TrimSuffix(nomi[0], ".")
}

// domandaUDP invia una richiesta e restituisce la prima risposta.
func domandaUDP(ctx context.Context, indirizzo string, richiesta []byte) ([]byte, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp4", indirizzo)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	scadenza, ok := ctx.Deadline()
	if !ok {
		scadenza = time.Now().Add(time.Second)
	}
	conn.SetDeadline(scadenza)
	if _, err := conn.Write(richiesta); err != nil {
		return nil, err
	}
	buf := make([]byte, 1500)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	return buf[:n], nil
}

// richiestaNetBIOS è una "node status request" (RFC 1002) per il nome "*".
func richiestaNetBIOS(id uint16) []byte {
	b := make([]byte, 0, 50)
	b = binary.BigEndian.AppendUint16(b, id)
	b = append(b, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0) // flag, 1 domanda
	b = append(b, 32)
	nome := append([]byte{'*'}, make([]byte, 15)...)
	for _, c := range nome {
		b = append(b, 'A'+c>>4, 'A'+c&0x0f)
	}
	b = append(b, 0, 0, 0x21, 0, 1) // fine nome, tipo NBSTAT, classe IN
	return b
}

// leggiNetBIOS estrae il nome del computer da una node status response.
func leggiNetBIOS(b []byte) (string, error) {
	errBreve := errors.New("risposta NetBIOS troppo corta")
	if len(b) < 12 {
		return "", errBreve
	}
	i := 12
	for i < len(b) && b[i] != 0 { // salta il nome
		if b[i]&0xc0 == 0xc0 {
			i++
			break
		}
		i += int(b[i]) + 1
	}
	i++                // zero finale (o secondo byte del puntatore)
	i += 2 + 2 + 4 + 2 // tipo, classe, TTL, lunghezza
	if i >= len(b) {
		return "", errBreve
	}
	quanti := int(b[i])
	i++
	for k := 0; k < quanti && i+18 <= len(b); k, i = k+1, i+18 {
		suffisso := b[i+15]
		gruppo := b[i+16]&0x80 != 0
		if suffisso == 0x00 && !gruppo {
			return strings.TrimRight(string(b[i:i+15]), " \x00"), nil
		}
	}
	return "", errors.New("nessun nome NetBIOS")
}

func nomeNetBIOS(ctx context.Context, ip net.IP) string {
	risposta, err := domandaUDP(ctx, net.JoinHostPort(ip.String(), "137"), richiestaNetBIOS(uint16(rand.Uint32())))
	if err != nil {
		return ""
	}
	n, _ := leggiNetBIOS(risposta)
	return n
}

// nomeInverso è il nome PTR dell'indirizzo, es. 4.3.2.1.in-addr.arpa.
func nomeInverso(ip net.IP) string {
	v := ip.To4()
	return strings.Join([]string{itoa(v[3]), itoa(v[2]), itoa(v[1]), itoa(v[0]), "in-addr", "arpa", ""}, ".")
}

func itoa(b byte) string { return strconv.Itoa(int(b)) }

// nomeMDNS chiede il nome direttamente al dispositivo con una domanda
// mDNS "unicast" (RFC 6762, sez. 6.7), come fanno gli scanner di rete.
func nomeMDNS(ctx context.Context, ip net.IP) string {
	if ip.To4() == nil {
		return ""
	}
	q, err := dnsmessage.NewName(nomeInverso(ip))
	if err != nil {
		return ""
	}
	m := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: uint16(rand.Uint32())},
		Questions: []dnsmessage.Question{{Name: q, Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET}},
	}
	richiesta, err := m.Pack()
	if err != nil {
		return ""
	}
	risposta, err := domandaUDP(ctx, net.JoinHostPort(ip.String(), "5353"), richiesta)
	if err != nil {
		return ""
	}
	var r dnsmessage.Message
	if err := r.Unpack(risposta); err != nil {
		return ""
	}
	for _, a := range r.Answers {
		if p, ok := a.Body.(*dnsmessage.PTRResource); ok {
			return strings.TrimSuffix(p.PTR.String(), ".")
		}
	}
	return ""
}
