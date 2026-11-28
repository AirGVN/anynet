package speed

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"net"
	"os"
	"strconv"
	"strings"
)

func dettagliSistema(c *Collegamento) {
	if f, err := os.Open("/proc/net/route"); err == nil {
		defer f.Close()
		s := bufio.NewScanner(f)
		for s.Scan() {
			campi := strings.Fields(s.Text())
			if len(campi) < 3 || campi[1] != "00000000" {
				continue
			}
			if c.Nome != "" && campi[0] != c.Nome {
				continue
			}
			if b, err := hex.DecodeString(campi[2]); err == nil && len(b) == 4 {
				gw := make(net.IP, 4)
				binary.BigEndian.PutUint32(gw, binary.LittleEndian.Uint32(b))
				if !gw.Equal(net.IPv4zero) {
					c.Gateway = gw
				}
			}
			break
		}
	}
	if c.Nome == "" {
		return
	}
	if _, err := os.Stat("/sys/class/net/" + c.Nome + "/wireless"); err == nil {
		c.Wifi = true
	}
	if b, err := os.ReadFile("/sys/class/net/" + c.Nome + "/speed"); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && v > 0 {
			c.VelocitaMbit = float64(v)
		}
	}
}
