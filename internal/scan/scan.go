// Package scan contiene la scansione delle porte TCP.
package scan

import (
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Risultato descrive lo stato di una singola porta.
type Risultato struct {
	Porta    int
	Aperta   bool
	Servizio string
}

// serviziNoti associa le porte più comuni al nome del servizio.
var serviziNoti = map[int]string{
	21: "ftp", 22: "ssh", 23: "telnet", 25: "smtp", 53: "dns",
	80: "http", 110: "pop3", 143: "imap", 443: "https", 445: "smb",
	3306: "mysql", 3389: "rdp", 5432: "postgresql", 6379: "redis", 8080: "http-alt",
}

// Servizio restituisce il nome del servizio noto per una porta, o "".
func Servizio(porta int) string { return serviziNoti[porta] }

// ParsePorte interpreta una lista come "22,80,8000-8010".
func ParsePorte(s string) ([]int, error) {
	visto := map[int]bool{}
	var porte []int
	for _, parte := range strings.Split(s, ",") {
		parte = strings.TrimSpace(parte)
		if parte == "" {
			continue
		}
		da, a := parte, parte
		if i := strings.Index(parte, "-"); i >= 0 {
			da, a = parte[:i], parte[i+1:]
		}
		inizio, err1 := strconv.Atoi(da)
		fine, err2 := strconv.Atoi(a)
		if err1 != nil || err2 != nil || inizio < 1 || fine > 65535 || inizio > fine {
			return nil, fmt.Errorf("intervallo di porte non valido: %q", parte)
		}
		for p := inizio; p <= fine; p++ {
			if !visto[p] {
				visto[p] = true
				porte = append(porte, p)
			}
		}
	}
	if len(porte) == 0 {
		return nil, fmt.Errorf("nessuna porta indicata")
	}
	sort.Ints(porte)
	return porte, nil
}

// TCP prova a connettersi a ogni porta dell'host in parallelo.
func TCP(host string, porte []int, timeout time.Duration, paralleli int) []Risultato {
	return TCPConAvanzamento(host, porte, timeout, paralleli, nil)
}

// TCPConAvanzamento è come TCP, ma chiama avanzamento(fatte, totale) dopo
// ogni porta controllata (può essere chiamata da più goroutine; nil = nessuna).
func TCPConAvanzamento(host string, porte []int, timeout time.Duration, paralleli int, avanzamento func(fatte, totale int)) []Risultato {
	if paralleli < 1 {
		paralleli = 1
	}
	host = risolvi(host)
	risultati := make([]Risultato, len(porte))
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
			conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(p)), timeout)
			if err == nil {
				conn.Close()
			}
			risultati[i] = Risultato{Porta: p, Aperta: err == nil, Servizio: Servizio(p)}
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

// Limiti del timeout stimato da StimaTimeout.
const (
	TimeoutMinimo  = 250 * time.Millisecond
	TimeoutMassimo = 1200 * time.Millisecond
)

// porteSonda sono porte spesso aperte (o almeno che rispondono) su router,
// PC e server: servono a misurare quanto è veloce l'host a rispondere.
var porteSonda = []int{80, 443, 22, 53, 445, 139, 135, 8080, 8443, 23, 21, 3389}

// StimaTimeout misura il tempo di risposta dell'host connettendosi ad alcune
// porte comuni e restituisce un timeout per porta adatto a quella rete:
// circa 4 volte la risposta più veloce, tra TimeoutMinimo e TimeoutMassimo.
// Se nessuna porta risponde restituisce predefinito.
func StimaTimeout(host string, predefinito time.Duration) time.Duration {
	type misura struct {
		d  time.Duration
		ok bool
	}
	host = risolvi(host)
	ch := make(chan misura, len(porteSonda))
	for _, p := range porteSonda {
		go func(p int) {
			inizio := time.Now()
			conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(p)), 2*time.Second)
			d := time.Since(inizio)
			if err == nil {
				conn.Close()
				ch <- misura{d, true}
				return
			}
			// Una connessione rifiutata è comunque una risposta dell'host.
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				ch <- misura{}
				return
			}
			ch <- misura{d, true}
		}(p)
	}
	migliore := time.Duration(-1)
	for range porteSonda {
		if m := <-ch; m.ok && (migliore < 0 || m.d < migliore) {
			migliore = m.d
		}
	}
	if migliore < 0 {
		return predefinito
	}
	t := 4*migliore + 100*time.Millisecond
	return min(max(t, TimeoutMinimo), TimeoutMassimo)
}

// risolvi converte un nome in indirizzo IP una volta sola, così le migliaia
// di connessioni di una scansione non interrogano il DNS ogni volta.
func risolvi(host string) string {
	if net.ParseIP(host) != nil {
		return host
	}
	if ind, err := net.LookupHost(host); err == nil && len(ind) > 0 {
		return ind[0]
	}
	return host
}
