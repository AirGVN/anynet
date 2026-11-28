package speed

import (
	"context"
	"net"
	"time"

	"github.com/AirGVN/anynet/internal/ping"
)

// Perdite riassume una serie di ping: pacchetti persi, latenza e jitter.
type Perdite struct {
	Inviati, Ricevuti int
	Min, Media, Max   time.Duration
	Jitter            time.Duration // variazione media tra ping consecutivi
	Metodo            string        // "icmp" o "tcp"
}

// Persi restituisce il numero di pacchetti senza risposta.
func (p Perdite) Persi() int { return p.Inviati - p.Ricevuti }

// Percentuale restituisce la percentuale di pacchetti persi.
func (p Perdite) Percentuale() float64 {
	if p.Inviati == 0 {
		return 0
	}
	return float64(p.Persi()) * 100 / float64(p.Inviati)
}

// MisuraPerdite invia n ping a ip, uno ogni intervallo, e ne calcola le
// statistiche. avanz(fatti, n) è chiamata dopo ogni ping (può essere nil).
func MisuraPerdite(ctx context.Context, ip net.IP, n int, intervallo, timeout time.Duration, avanz func(fatti, totale int)) (Perdite, error) {
	var p Perdite
	var somma, sommaJitter time.Duration
	var prec time.Duration
	coppie := 0
	for i := 0; i < n && ctx.Err() == nil; i++ {
		partenza := time.Now()
		r, err := ping.Uno(ip, timeout)
		if err != nil {
			return p, err
		}
		p.Inviati++
		p.Metodo = r.Metodo
		if r.Raggiunto {
			p.Ricevuti++
			somma += r.Tempo
			if p.Min == 0 || r.Tempo < p.Min {
				p.Min = r.Tempo
			}
			p.Max = max(p.Max, r.Tempo)
			if prec > 0 {
				d := r.Tempo - prec
				if d < 0 {
					d = -d
				}
				sommaJitter += d
				coppie++
			}
			prec = r.Tempo
		}
		if avanz != nil {
			avanz(i+1, n)
		}
		if i < n-1 {
			select {
			case <-ctx.Done():
			case <-time.After(intervallo - time.Since(partenza)):
			}
		}
	}
	if p.Ricevuti > 0 {
		p.Media = somma / time.Duration(p.Ricevuti)
	}
	if coppie > 0 {
		p.Jitter = sommaJitter / time.Duration(coppie)
	}
	return p, ctx.Err()
}
