//go:build !windows

package discovery

import (
	"bufio"
	"net"
	"os"
	"strings"
	"time"
)

// arpAttivo non è disponibile senza privilegi fuori da Windows.
func arpAttivo(net.IP) (net.HardwareAddr, time.Duration, bool) { return nil, 0, false }

// macInCache cerca il MAC nella tabella ARP del sistema (Linux), che il
// ping appena fatto ha riempito.
func macInCache(ip net.IP) net.HardwareAddr {
	f, err := os.Open("/proc/net/arp")
	if err != nil {
		return nil
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		c := strings.Fields(s.Text())
		if len(c) >= 4 && c[0] == ip.String() {
			if mac, err := net.ParseMAC(c[3]); err == nil && !isZero(mac) {
				return mac
			}
		}
	}
	return nil
}
