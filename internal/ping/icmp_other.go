//go:build !windows

package ping

import (
	"net"
	"syscall"
	"time"
)

var errWSAECONNREFUSED = syscall.ECONNREFUSED

// Fuori da Windows l'ICMP richiede privilegi: si usa il ping TCP.
func icmp(ip net.IP, timeout time.Duration) (Risposta, error) {
	return TCP(ip, timeout), nil
}
