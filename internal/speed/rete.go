package speed

import (
	"errors"
	"net"
)

// Collegamento descrive la scheda di rete usata per uscire verso internet.
type Collegamento struct {
	Nome          string // es. "Wi-Fi" o "Ethernet"
	IP            net.IP
	Gateway       net.IP // router; nil se non trovato
	Wifi          bool
	VelocitaMbit  float64 // velocità negoziata dalla scheda (0 = sconosciuta)
	RicezioneMbit float64 // se diversa dalla trasmissione (Wi-Fi), altrimenti 0
}

// IPLocale restituisce l'indirizzo IPv4 con cui questo PC raggiunge verso.
// Non invia pacchetti: chiede solo al sistema quale percorso userebbe.
func IPLocale(verso string) (net.IP, error) {
	c, err := net.Dial("udp4", net.JoinHostPort(verso, "53"))
	if err != nil {
		return nil, err
	}
	defer c.Close()
	ip := c.LocalAddr().(*net.UDPAddr).IP.To4()
	if ip == nil {
		return nil, errors.New("nessun indirizzo IPv4")
	}
	return ip, nil
}

// TrovaCollegamento individua scheda di rete, gateway e velocità del
// collegamento usati per raggiungere internet.
func TrovaCollegamento() (Collegamento, error) {
	ip, err := IPLocale("1.1.1.1")
	if err != nil {
		return Collegamento{}, errors.New("questo PC non sembra collegato a nessuna rete")
	}
	c := Collegamento{IP: ip}
	if ifs, err := net.Interfaces(); err == nil {
		for _, i := range ifs {
			ind, _ := i.Addrs()
			for _, a := range ind {
				if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
					c.Nome = i.Name
				}
			}
		}
	}
	dettagliSistema(&c)
	return c, nil
}
