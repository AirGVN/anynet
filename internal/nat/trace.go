package nat

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"
)

// Traceroute traccia il percorso verso dest. avanzamento (può essere nil)
// viene chiamato man mano che i passaggi rispondono, anche fuori ordine.
func Traceroute(ctx context.Context, dest net.IP, maxHop int, timeout time.Duration, avanzamento func(Hop)) ([]Hop, error) {
	if maxHop < 1 {
		maxHop = 1
	}
	if maxHop > 64 {
		maxHop = 64
	}
	return traceroute(ctx, dest, maxHop, timeout, avanzamento)
}

// tagliaAllaDestinazione toglie i passaggi dopo quello che ha raggiunto la destinazione.
func tagliaAllaDestinazione(hops []Hop) []Hop {
	for i, h := range hops {
		if h.Raggiunto {
			return hops[:i+1]
		}
	}
	return hops
}

// leggiTraceroute interpreta l'uscita di "traceroute -n -q 1".
func leggiTraceroute(out string, dest net.IP) []Hop {
	var hops []Hop
	for _, riga := range strings.Split(out, "\n") {
		campi := strings.Fields(riga)
		if len(campi) < 2 {
			continue
		}
		n, err := strconv.Atoi(campi[0])
		if err != nil {
			continue
		}
		h := Hop{N: n}
		if ip := net.ParseIP(campi[1]); ip != nil {
			h.IP = ip.To4()
			if len(campi) >= 4 && campi[3] == "ms" {
				if ms, err := strconv.ParseFloat(campi[2], 64); err == nil {
					h.Tempo = time.Duration(ms * float64(time.Millisecond))
				}
			}
			h.Raggiunto = dest != nil && h.IP.Equal(dest)
		}
		hops = append(hops, h)
	}
	return tagliaAllaDestinazione(hops)
}
