// Package scan contiene la scansione delle porte TCP.
package scan

import (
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
	if paralleli < 1 {
		paralleli = 1
	}
	risultati := make([]Risultato, len(porte))
	sem := make(chan struct{}, paralleli)
	var wg sync.WaitGroup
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
		}(i, p)
	}
	wg.Wait()
	return risultati
}
