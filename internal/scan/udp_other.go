//go:build !windows

package scan

import (
	"net"
	"syscall"
)

var errConnReset = syscall.ECONNRESET

// Fuori da Windows gli errori ICMP arrivano già sui socket UDP connessi.
func abilitaErroriICMP(*net.UDPConn) {}
