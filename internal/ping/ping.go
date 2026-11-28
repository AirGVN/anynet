// Package ping misura la raggiungibilità di un host.
//
// Su Windows usa l'API ICMP di sistema (come il comando ping), che non
// richiede privilegi di amministratore. Altrove, dove l'ICMP richiede
// privilegi, ripiega su un tentativo di connessione TCP.
package ping

import (
	"errors"
	"net"
	"strconv"
	"time"
)

// Risposta descrive l'esito di un singolo ping.
type Risposta struct {
	Raggiunto bool
	Tempo     time.Duration
	Metodo    string // "icmp" o "tcp"
}

// ErrNonIPv4 indica un indirizzo che non è IPv4.
var ErrNonIPv4 = errors.New("indirizzo non IPv4")

// Uno invia un solo ping all'indirizzo ip con il timeout indicato.
func Uno(ip net.IP, timeout time.Duration) (Risposta, error) {
	if ip.To4() == nil {
		return Risposta{}, ErrNonIPv4
	}
	return icmp(ip.To4(), timeout)
}

// porteTCP sono porte che di solito rispondono (aperte o rifiutate) su
// PC, telefoni, stampanti e router.
var porteTCP = []int{80, 443, 445, 139, 135, 22, 53, 62078, 8080, 5353}

// TCP considera raggiungibile l'host se almeno una porta risponde, anche
// rifiutando la connessione.
func TCP(ip net.IP, timeout time.Duration) Risposta {
	ch := make(chan time.Duration, len(porteTCP))
	inizio := time.Now()
	for _, p := range porteTCP {
		go func(p int) {
			conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(p)), timeout)
			if err == nil {
				conn.Close()
				ch <- time.Since(inizio)
				return
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				ch <- -1
				return
			}
			// "connessione rifiutata": l'host esiste. Altri errori (rete
			// irraggiungibile ecc.) non contano.
			if isRifiutata(err) {
				ch <- time.Since(inizio)
				return
			}
			ch <- -1
		}(p)
	}
	for range porteTCP {
		if d := <-ch; d >= 0 {
			return Risposta{Raggiunto: true, Tempo: d, Metodo: "tcp"}
		}
	}
	return Risposta{Metodo: "tcp"}
}
