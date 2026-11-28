// Package nat capisce se la connessione è dietro un CGNAT del provider:
// legge l'IP pubblico, chiede al router il suo IP WAN (UPnP) e guarda
// il percorso dei pacchetti (traceroute).
package nat

import (
	"net"
	"time"
)

// Hop è un passaggio del traceroute.
type Hop struct {
	N         int           // numero del passaggio, da 1
	IP        net.IP        // nil se nessuno ha risposto
	Tempo     time.Duration // tempo di risposta
	Raggiunto bool          // true se è la destinazione
}

var (
	reteCGNAT   = mustCIDR("100.64.0.0/10")
	retiPrivate = []*net.IPNet{
		mustCIDR("10.0.0.0/8"),
		mustCIDR("172.16.0.0/12"),
		mustCIDR("192.168.0.0/16"),
	}
	retiSpeciali = []*net.IPNet{
		mustCIDR("127.0.0.0/8"),
		mustCIDR("169.254.0.0/16"),
		mustCIDR("0.0.0.0/8"),
	}
)

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// Tipo di indirizzo, spiegato in parole semplici.
type Tipo int

const (
	TipoNessuno  Tipo = iota // nessuna risposta
	TipoPrivato              // rete di casa o interna (10.x, 172.16-31.x, 192.168.x)
	TipoCGNAT                // 100.64.0.0/10, usato dai provider per il CGNAT
	TipoPubblico             // indirizzo raggiungibile da Internet
)

// Classifica dice che tipo di indirizzo è ip.
func Classifica(ip net.IP) Tipo {
	ip4 := ip.To4()
	if ip4 == nil {
		if ip == nil {
			return TipoNessuno
		}
		if ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLoopback() {
			return TipoPrivato
		}
		return TipoPubblico
	}
	if reteCGNAT.Contains(ip4) {
		return TipoCGNAT
	}
	for _, n := range retiPrivate {
		if n.Contains(ip4) {
			return TipoPrivato
		}
	}
	for _, n := range retiSpeciali {
		if n.Contains(ip4) {
			return TipoPrivato
		}
	}
	return TipoPubblico
}

// Descrizione restituisce un'etichetta breve per il tipo.
func (t Tipo) String() string {
	switch t {
	case TipoPrivato:
		return "Indirizzo privato"
	case TipoCGNAT:
		return "CGNAT del provider"
	case TipoPubblico:
		return "Internet"
	}
	return "Nessuna risposta"
}

// IPLocali restituisce gli indirizzi IPv4 del computer (escluso 127.x).
func IPLocali() []net.IP {
	var out []net.IP
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip4 := n.IP.To4(); ip4 != nil && !ip4.IsLoopback() {
				out = append(out, ip4)
			}
		}
	}
	return out
}
