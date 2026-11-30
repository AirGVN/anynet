// Package discovery trova i dispositivi raggiungibili nelle reti locali.
package discovery

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/AirGVN/anynet/internal/oui"
	"github.com/AirGVN/anynet/internal/ping"
)

// MaxHost è il numero massimo di indirizzi controllati per rete, per non
// lanciare per sbaglio la scansione di una rete enorme.
const MaxHost = 4096

// Rete è una rete IPv4 locale a cui il computer è collegato.
type Rete struct {
	Interfaccia string
	IP          net.IP     // indirizzo di questo computer
	Rete        *net.IPNet // es. 192.168.1.0/24
	MAC         net.HardwareAddr
}

func (r Rete) String() string { return r.Rete.String() + " (" + r.Interfaccia + ")" }

// Dispositivo è un host che ha risposto.
type Dispositivo struct {
	IP         net.IP
	Nome       string
	MAC        net.HardwareAddr // nil se non trovato (es. dispositivo dietro un router)
	Produttore string           // dal MAC; "" se sconosciuto
	Tempo      time.Duration
	Metodo     string     // "icmp", "tcp" o "arp"
	Servizi    []Servizio // porte comuni aperte
	Questo     bool       // è questo computer
}

// RetiLocali elenca le reti IPv4 delle interfacce attive (esclusa loopback).
func RetiLocali() ([]Rete, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var reti []Rete
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		indirizzi, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range indirizzi {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || n.IP.IsLinkLocalUnicast() {
				continue
			}
			rete := &net.IPNet{IP: n.IP.To4().Mask(n.Mask), Mask: n.Mask}
			reti = append(reti, Rete{Interfaccia: i.Name, IP: n.IP.To4(), Rete: rete, MAC: i.HardwareAddr})
		}
	}
	return reti, nil
}

// ParseRete interpreta "192.168.1.0/24" o un singolo IP (trattato come /24).
func ParseRete(s string) (*net.IPNet, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "/") {
		s += "/24"
	}
	ip, n, err := net.ParseCIDR(s)
	if err != nil || ip.To4() == nil {
		return nil, errors.New("rete non valida, esempio: 192.168.1.0/24")
	}
	return n, nil
}

// Host restituisce gli indirizzi utilizzabili della rete (senza indirizzo di
// rete e broadcast), al massimo MaxHost.
func Host(n *net.IPNet) ([]net.IP, error) {
	uni, bit := n.Mask.Size()
	if bit != 32 {
		return nil, errors.New("solo reti IPv4")
	}
	totale := uint64(1) << uint(32-uni)
	if totale > MaxHost+2 {
		return nil, errors.New("rete troppo grande: usa al massimo una /20 (4096 indirizzi)")
	}
	base := binary.BigEndian.Uint32(n.IP.To4())
	var ips []net.IP
	da, a := uint64(1), totale-1
	if totale <= 2 { // /31 e /32: tutti gli indirizzi sono host
		da, a = 0, totale
	}
	for i := da; i < a; i++ {
		ip := make(net.IP, 4)
		binary.BigEndian.PutUint32(ip, base+uint32(i))
		ips = append(ips, ip)
	}
	return ips, nil
}

// Opzioni regola la ricerca.
type Opzioni struct {
	Paralleli int
	Timeout   time.Duration
	Nomi      bool // cerca il nome di ogni dispositivo (DNS, NetBIOS, mDNS)
	Servizi   bool // controlla le porte più comuni dei dispositivi trovati
}

// Cerca controlla ogni indirizzo della rete con ping ICMP e TCP in
// parallelo e restituisce quelli che rispondono, ordinati per indirizzo.
// avanzamento (può essere nil) viene chiamata dopo ogni indirizzo.
func Cerca(ctx context.Context, n *net.IPNet, o Opzioni, avanzamento func(fatte, totale int)) ([]Dispositivo, error) {
	ips, err := Host(n)
	if err != nil {
		return nil, err
	}
	if o.Paralleli < 1 {
		o.Paralleli = 1
	}
	miei := map[string]net.HardwareAddr{}
	var locali []*net.IPNet
	if reti, err := RetiLocali(); err == nil {
		for _, r := range reti {
			miei[r.IP.String()] = r.MAC
			locali = append(locali, r.Rete)
		}
	}
	// Il MAC si vede solo nelle reti a cui il computer è collegato
	// direttamente: oltre un router si vedrebbe quello del router.
	inLocale := func(ip net.IP) bool {
		for _, l := range locali {
			if l.Contains(ip) {
				return true
			}
		}
		return false
	}

	var (
		mu      sync.Mutex
		trovati []Dispositivo
		fatte   int
		wg      sync.WaitGroup
		sem     = make(chan struct{}, o.Paralleli)
	)
	for _, ip := range ips {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(ip net.IP) {
			defer wg.Done()
			defer func() { <-sem }()
			locale := inLocale(ip)
			d, ok := sonda(ip, o.Timeout, locale)
			if ok {
				mac, questo := miei[ip.String()]
				d.Questo = questo
				if questo {
					d.MAC = mac
				} else if d.MAC == nil && locale {
					d.MAC = macInCache(ip)
				}
				d.Produttore = oui.Produttore(d.MAC)
				var wg sync.WaitGroup
				if o.Nomi {
					wg.Add(1)
					go func() { defer wg.Done(); d.Nome = nome(ctx, ip) }()
				}
				if o.Servizi {
					wg.Add(1)
					go func() { defer wg.Done(); d.Servizi = servizi(ip, min(o.Timeout, time.Second)) }()
				}
				wg.Wait()
			}
			mu.Lock()
			if ok {
				trovati = append(trovati, d)
			}
			fatte++
			f := fatte
			mu.Unlock()
			if avanzamento != nil {
				avanzamento(f, len(ips))
			}
		}(ip)
	}
	wg.Wait()
	sort.Slice(trovati, func(i, j int) bool {
		return binary.BigEndian.Uint32(trovati[i].IP) < binary.BigEndian.Uint32(trovati[j].IP)
	})
	return trovati, ctx.Err()
}

// sonda prova ICMP, TCP e (nelle reti locali) ARP insieme. Basta una
// risposta per dire che il dispositivo c'è; dall'ARP arriva anche il MAC.
func sonda(ip net.IP, timeout time.Duration, locale bool) (Dispositivo, bool) {
	type esito struct {
		r   ping.Risposta
		mac net.HardwareAddr
		arp bool
	}
	ch := make(chan esito, 3)
	attese := 2
	go func() {
		r, err := ping.Uno(ip, timeout)
		if err != nil {
			r = ping.Risposta{}
		}
		ch <- esito{r: r}
	}()
	go func() { ch <- esito{r: ping.TCP(ip, timeout)} }()
	if locale {
		attese++
		go func() {
			mac, t, ok := arpAttivo(ip)
			ch <- esito{r: ping.Risposta{Raggiunto: ok, Tempo: t, Metodo: "arp"}, mac: mac, arp: true}
		}()
	}
	// Dopo il tempo massimo non si aspetta più l'ARP, che su Windows
	// per gli indirizzi vuoti impiega qualche secondo a rinunciare.
	scadenza := time.NewTimer(timeout + 300*time.Millisecond)
	defer scadenza.Stop()
	var d Dispositivo
	trovato, arpFatto := false, !locale
	for attese > 0 && !(trovato && arpFatto) {
		select {
		case e := <-ch:
			attese--
			if e.arp {
				arpFatto = true
				d.MAC = e.mac
			}
			if e.r.Raggiunto && (!trovato || d.Metodo == "arp") {
				d.Tempo, d.Metodo = e.r.Tempo, e.r.Metodo
				trovato = true
			}
		case <-scadenza.C:
			attese = 0
		}
	}
	if !trovato {
		return Dispositivo{}, false
	}
	d.IP = ip
	return d, true
}

func isZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}
