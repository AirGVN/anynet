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
}

func (r Rete) String() string { return r.Rete.String() + " (" + r.Interfaccia + ")" }

// Dispositivo è un host che ha risposto.
type Dispositivo struct {
	IP     net.IP
	Nome   string
	Tempo  time.Duration
	Metodo string
	Questo bool // è questo computer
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
			reti = append(reti, Rete{Interfaccia: i.Name, IP: n.IP.To4(), Rete: rete})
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
	Nomi      bool // cerca il nome di ogni dispositivo (DNS inverso)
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
	miei := map[string]bool{}
	if reti, err := RetiLocali(); err == nil {
		for _, r := range reti {
			miei[r.IP.String()] = true
		}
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
			d, ok := sonda(ip, o.Timeout)
			if ok {
				d.Questo = miei[ip.String()]
				if o.Nomi {
					d.Nome = nome(ctx, ip)
				}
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

// sonda prova ICMP e TCP insieme e tiene la prima risposta.
func sonda(ip net.IP, timeout time.Duration) (Dispositivo, bool) {
	ch := make(chan ping.Risposta, 2)
	go func() {
		r, err := ping.Uno(ip, timeout)
		if err != nil {
			r = ping.Risposta{}
		}
		ch <- r
	}()
	go func() { ch <- ping.TCP(ip, timeout) }()
	for range 2 {
		if r := <-ch; r.Raggiunto {
			return Dispositivo{IP: ip, Tempo: r.Tempo, Metodo: r.Metodo}, true
		}
	}
	return Dispositivo{}, false
}

func nome(ctx context.Context, ip net.IP) string {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	nomi, err := net.DefaultResolver.LookupAddr(ctx, ip.String())
	if err != nil || len(nomi) == 0 {
		return ""
	}
	return strings.TrimSuffix(nomi[0], ".")
}
