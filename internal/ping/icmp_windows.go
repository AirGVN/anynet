package ping

import (
	"encoding/binary"
	"net"
	"syscall"
	"time"
	"unsafe"
)

var (
	iphlpapi           = syscall.NewLazyDLL("iphlpapi.dll")
	procCreateFile     = iphlpapi.NewProc("IcmpCreateFile")
	procCloseHandle    = iphlpapi.NewProc("IcmpCloseHandle")
	procSendEcho       = iphlpapi.NewProc("IcmpSendEcho")
	errWSAECONNREFUSED = syscall.Errno(10061)
)

const ipSuccess = 0

// icmp invia un echo request con IcmpSendEcho (iphlpapi.dll).
func icmp(ip net.IP, timeout time.Duration) (Risposta, error) {
	h, _, err := procCreateFile.Call()
	if h == uintptr(syscall.InvalidHandle) {
		return Risposta{}, err
	}
	defer procCloseHandle.Call(h)

	dati := []byte("anynet-ping-0123456789abcdef")
	// ICMP_ECHO_REPLY + dati + 8 byte per un eventuale errore ICMP.
	risposta := make([]byte, 64+len(dati)+8)
	ms := uint32(timeout / time.Millisecond)
	if ms < 1 {
		ms = 1
	}
	inizio := time.Now()
	n, _, _ := procSendEcho.Call(
		h,
		uintptr(binary.LittleEndian.Uint32(ip)),
		uintptr(unsafe.Pointer(&dati[0])),
		uintptr(len(dati)),
		0,
		uintptr(unsafe.Pointer(&risposta[0])),
		uintptr(len(risposta)),
		uintptr(ms),
	)
	trascorso := time.Since(inizio)
	if n == 0 {
		return Risposta{Metodo: "icmp"}, nil
	}
	// Layout di ICMP_ECHO_REPLY: Address uint32, Status uint32, RoundTripTime uint32, ...
	da := risposta[0:4]
	stato := binary.LittleEndian.Uint32(risposta[4:8])
	rtt := time.Duration(binary.LittleEndian.Uint32(risposta[8:12])) * time.Millisecond
	if stato != ipSuccess || !net.IP(da).Equal(ip) {
		return Risposta{Metodo: "icmp"}, nil
	}
	if rtt == 0 && trascorso < time.Millisecond {
		rtt = trascorso
	}
	return Risposta{Raggiunto: true, Tempo: rtt, Metodo: "icmp"}, nil
}
