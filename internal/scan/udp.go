package scan

import (
	"encoding/binary"
	"errors"
	"net"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// StatoUDP è l'esito del controllo di una porta UDP.
type StatoUDP int

const (
	// UDPChiusa: l'host ha risposto "porta irraggiungibile" (ICMP).
	UDPChiusa StatoUDP = iota
	// UDPApertaFiltrata: nessuna risposta. La porta può essere aperta
	// (il servizio ignora il pacchetto) oppure bloccata da un firewall.
	UDPApertaFiltrata
	// UDPAperta: il servizio ha risposto.
	UDPAperta
)

func (s StatoUDP) String() string {
	switch s {
	case UDPAperta:
		return "aperta"
	case UDPApertaFiltrata:
		return "aperta|filtrata"
	}
	return "chiusa"
}

// RisultatoUDP descrive lo stato di una porta UDP.
type RisultatoUDP struct {
	Porta    int
	Stato    StatoUDP
	Servizio string
}

// PorteUDPComuni sono le porte UDP più interessanti in una rete domestica
// o aziendale.
const PorteUDPComuni = "53,67,69,123,137,161,500,514,1194,1900,4500,5060,5353,51820"

var serviziUDP = map[int]string{
	53: "dns", 67: "dhcp", 69: "tftp", 123: "ntp", 137: "netbios", 161: "snmp",
	500: "ike", 514: "syslog", 1194: "openvpn", 1900: "ssdp", 4500: "ipsec-nat",
	5060: "sip", 5353: "mdns", 51820: "wireguard",
}

// ServizioUDP restituisce il nome del servizio UDP noto per una porta, o "".
func ServizioUDP(porta int) string { return serviziUDP[porta] }

// sondaUDP restituisce il pacchetto da inviare: per i servizi noti una
// richiesta valida (così il servizio risponde), altrimenti un pacchetto vuoto.
func sondaUDP(porta int) []byte {
	switch porta {
	case 53: // DNS: richiesta dei record NS della radice "."
		return []byte{0x13, 0x37, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 2, 0, 1}
	case 5353: // mDNS: richiesta dei servizi pubblicati
		q := []byte{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0}
		for _, l := range []string{"_services", "_dns-sd", "_udp", "local"} {
			q = append(q, byte(len(l)))
			q = append(q, l...)
		}
		return append(q, 0, 0, 12, 0, 1)
	case 123: // NTP: richiesta client versione 3
		p := make([]byte, 48)
		p[0] = 0x1b
		return p
	case 161: // SNMP v1 GetRequest sysDescr.0 con community "public"
		return []byte{0x30, 0x29, 0x02, 0x01, 0x00, 0x04, 0x06, 'p', 'u', 'b', 'l', 'i', 'c',
			0xa0, 0x1c, 0x02, 0x04, 0x13, 0x37, 0x13, 0x37, 0x02, 0x01, 0x00, 0x02, 0x01, 0x00,
			0x30, 0x0e, 0x30, 0x0c, 0x06, 0x08, 0x2b, 0x06, 0x01, 0x02, 0x01, 0x01, 0x01, 0x00, 0x05, 0x00}
	case 137: // NetBIOS: richiesta di stato del nome "*"
		p := []byte{0x13, 0x37, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0x20, 'C', 'K'}
		for range 30 {
			p = append(p, 'A')
		}
		return append(p, 0, 0, 0x21, 0, 1)
	case 1900: // SSDP: ricerca di dispositivi UPnP
		return []byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: ssdp:all\r\n\r\n")
	case 5060: // SIP OPTIONS
		return []byte("OPTIONS sip:anynet SIP/2.0\r\nVia: SIP/2.0/UDP anynet;branch=z9hG4bK1337\r\nFrom: <sip:anynet@anynet>;tag=1\r\nTo: <sip:anynet>\r\nCall-ID: 1337@anynet\r\nCSeq: 1 OPTIONS\r\nMax-Forwards: 70\r\nContent-Length: 0\r\n\r\n")
	case 69: // TFTP: lettura di un file inesistente (risponde con un errore)
		return []byte("\x00\x01anynet-test\x00octet\x00")
	case 500, 4500: // IKE: inizio di uno scambio ISAKMP
		p := make([]byte, 28)
		binary.BigEndian.PutUint64(p[0:8], 0x1337133713371337)
		p[17] = 0x10 // versione 1.0
		p[18] = 2    // identity protection
		binary.BigEndian.PutUint32(p[24:28], 28)
		if porta == 4500 {
			return append([]byte{0, 0, 0, 0}, p...)
		}
		return p
	case 1194: // OpenVPN: P_CONTROL_HARD_RESET_CLIENT_V2
		return []byte{0x38, 0x13, 0x37, 0x13, 0x37, 0x13, 0x37, 0x13, 0x37, 0, 0, 0, 0, 0}
	}
	return []byte{}
}

// UDP controlla le porte UDP indicate. Ogni porta riceve due tentativi
// nell'arco del timeout; avanzamento può essere nil.
func UDP(host string, porte []int, timeout time.Duration, paralleli int, avanzamento func(fatte, totale int)) []RisultatoUDP {
	if paralleli < 1 {
		paralleli = 1
	}
	host = risolvi(host)
	risultati := make([]RisultatoUDP, len(porte))
	sem := make(chan struct{}, paralleli)
	var wg sync.WaitGroup
	var mu sync.Mutex
	fatte := 0
	for i, p := range porte {
		wg.Add(1)
		sem <- struct{}{}
		go func(i, p int) {
			defer wg.Done()
			defer func() { <-sem }()
			risultati[i] = RisultatoUDP{Porta: p, Stato: provaUDP(host, p, timeout), Servizio: ServizioUDP(p)}
			if avanzamento != nil {
				mu.Lock()
				fatte++
				n := fatte
				mu.Unlock()
				avanzamento(n, len(porte))
			}
		}(i, p)
	}
	wg.Wait()
	return risultati
}

func provaUDP(host string, porta int, timeout time.Duration) StatoUDP {
	conn, err := net.Dial("udp", net.JoinHostPort(host, strconv.Itoa(porta)))
	if err != nil {
		return UDPApertaFiltrata
	}
	defer conn.Close()
	abilitaErroriICMP(conn.(*net.UDPConn))

	sonda := sondaUDP(porta)
	buf := make([]byte, 1500)
	for tentativo := 0; tentativo < 2; tentativo++ {
		if _, err := conn.Write(sonda); err != nil {
			if rifiutata(err) {
				return UDPChiusa
			}
			return UDPApertaFiltrata
		}
		conn.SetReadDeadline(time.Now().Add(timeout / 2))
		n, err := conn.Read(buf)
		if err == nil && n >= 0 {
			return UDPAperta
		}
		if rifiutata(err) {
			return UDPChiusa
		}
	}
	return UDPApertaFiltrata
}

// rifiutata riconosce l'errore causato da un ICMP "porta irraggiungibile".
func rifiutata(err error) bool {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return false
	}
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, errConnReset)
}
