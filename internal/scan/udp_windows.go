package scan

import (
	"net"
	"syscall"
	"unsafe"
)

// Su Windows un ICMP "porta irraggiungibile" arriva come WSAECONNRESET.
var errConnReset = syscall.Errno(10054)

// abilitaErroriICMP riattiva SIO_UDP_CONNRESET, che il runtime di Go
// disattiva: senza, le porte UDP chiuse sembrerebbero tutte filtrate.
func abilitaErroriICMP(c *net.UDPConn) {
	rc, err := c.SyscallConn()
	if err != nil {
		return
	}
	rc.Control(func(fd uintptr) {
		attivo := uint32(1)
		var ret uint32
		syscall.WSAIoctl(syscall.Handle(fd), syscall.SIO_UDP_CONNRESET,
			(*byte)(unsafe.Pointer(&attivo)), uint32(unsafe.Sizeof(attivo)), nil, 0, &ret, nil, 0)
	})
}
