package oui

import (
	"net"
	"testing"
)

func TestProduttore(t *testing.T) {
	casi := map[string]string{
		"90:EC:77:12:34:56": "silicom",
		"BC:AD:28:AB:CD:01": "Hangzhou Hikvision Digital Technology Co.,Ltd.",
		"98:DA:C4:10:20:30": "TP-LINK TECHNOLOGIES CO.,LTD.",
		"00:D0:1A:01:02:03": "URMET TLC S.P.A.",
		"1A:2B:3C:4D:5E:6F": "",
	}
	for m, atteso := range casi {
		mac, _ := net.ParseMAC(m)
		if p := Produttore(mac); p != atteso {
			t.Errorf("%s: %q, atteso %q", m, p, atteso)
		}
	}
	mac, _ := net.ParseMAC("1A:2B:3C:4D:5E:6F")
	if !Casuale(mac) {
		t.Error("1A:… dovrebbe essere un MAC casuale")
	}
}
