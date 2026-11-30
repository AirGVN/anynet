package discovery

import (
	"encoding/binary"
	"net"
	"syscall"
	"time"
	"unsafe"
)

var procSendARP = syscall.NewLazyDLL("iphlpapi.dll").NewProc("SendARP")

// arpAttivo chiede il MAC con una richiesta ARP (SendARP di Windows, senza
// privilegi di amministratore). Risponde anche chi blocca il ping, quindi
// serve pure a trovare i PC con il firewall chiuso.
func arpAttivo(ip net.IP) (net.HardwareAddr, time.Duration, bool) {
	ip4 := ip.To4()
	if ip4 == nil {
		return nil, 0, false
	}
	mac := make([]byte, 8)
	n := uint32(len(mac))
	inizio := time.Now()
	r, _, _ := procSendARP.Call(
		uintptr(binary.LittleEndian.Uint32(ip4)),
		0,
		uintptr(unsafe.Pointer(&mac[0])),
		uintptr(unsafe.Pointer(&n)),
	)
	if r != 0 || n < 6 || isZero(mac[:6]) {
		return nil, 0, false
	}
	return net.HardwareAddr(mac[:6]), time.Since(inizio), true
}

// macInCache non serve su Windows: arpAttivo legge già la tabella ARP.
func macInCache(net.IP) net.HardwareAddr { return nil }
