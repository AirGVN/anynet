//go:build windows

package nat

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Su Windows usiamo IcmpSendEcho di iphlpapi.dll: è quello che usa tracert
// e funziona senza permessi di amministratore.
var (
	iphlpapi        = syscall.NewLazyDLL("iphlpapi.dll")
	icmpCreateFile  = iphlpapi.NewProc("IcmpCreateFile")
	icmpCloseHandle = iphlpapi.NewProc("IcmpCloseHandle")
	icmpSendEcho    = iphlpapi.NewProc("IcmpSendEcho")
)

const (
	ipSuccess           = 0
	ipTTLExpiredTransit = 11013
)

type ipOptionInformation struct {
	Ttl         uint8
	Tos         uint8
	Flags       uint8
	OptionsSize uint8
	OptionsData uintptr
}

type icmpEchoReply struct {
	Address       uint32
	Status        uint32
	RoundTripTime uint32
	DataSize      uint16
	Reserved      uint16
	Data          uintptr
	Options       ipOptionInformation
}

func traceroute(ctx context.Context, dest net.IP, maxHop int, timeout time.Duration, avanzamento func(Hop)) ([]Hop, error) {
	d4 := dest.To4()
	if d4 == nil {
		return nil, errors.New("serve un indirizzo IPv4")
	}
	if err := icmpCreateFile.Find(); err != nil {
		return nil, err
	}
	destAddr := binary.LittleEndian.Uint32(d4)

	// Tutti i passaggi in parallelo: molto più veloce del tracert classico.
	hops := make([]Hop, maxHop)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for ttl := 1; ttl <= maxHop; ttl++ {
		wg.Add(1)
		go func(ttl int) {
			defer wg.Done()
			h := Hop{N: ttl}
			for prova := 0; prova < 2 && h.IP == nil && ctx.Err() == nil; prova++ {
				h = sondaTTL(destAddr, ttl, timeout)
			}
			if h.IP != nil && h.IP.Equal(d4) {
				h.Raggiunto = true
			}
			mu.Lock()
			hops[ttl-1] = h
			mu.Unlock()
			if avanzamento != nil {
				avanzamento(h)
			}
		}(ttl)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return tagliaAllaDestinazione(hops), nil
}

func sondaTTL(destAddr uint32, ttl int, timeout time.Duration) Hop {
	h := Hop{N: ttl}
	handle, _, _ := icmpCreateFile.Call()
	if handle == 0 || handle == ^uintptr(0) {
		return h
	}
	defer icmpCloseHandle.Call(handle)

	dati := []byte("anynet-trace-0123456789abcdef")
	opz := ipOptionInformation{Ttl: uint8(ttl)}
	risposta := make([]byte, int(unsafe.Sizeof(icmpEchoReply{}))+len(dati)+64)
	inizio := time.Now()
	icmpSendEcho.Call(
		handle,
		uintptr(destAddr),
		uintptr(unsafe.Pointer(&dati[0])),
		uintptr(len(dati)),
		uintptr(unsafe.Pointer(&opz)),
		uintptr(unsafe.Pointer(&risposta[0])),
		uintptr(len(risposta)),
		uintptr(timeout.Milliseconds()),
	)
	r := (*icmpEchoReply)(unsafe.Pointer(&risposta[0]))
	if r.Address == 0 || (r.Status != ipSuccess && r.Status != ipTTLExpiredTransit) {
		return h
	}
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], r.Address)
	h.IP = net.IPv4(b[0], b[1], b[2], b[3]).To4()
	h.Tempo = time.Duration(r.RoundTripTime) * time.Millisecond
	if h.Tempo == 0 {
		h.Tempo = time.Since(inizio)
	}
	return h
}
