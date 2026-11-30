package oui

import (
	"net"
	"testing"
)

func TestProduttore(t *testing.T) {
	casi := map[string]string{
		"90:EC:77:3B:38:7B": "silicom",
		"BC:AD:28:0D:0B:A3": "Hangzhou Hikvision Digital Technology Co.,Ltd.",
		"98:DA:C4:A2:BD:EA": "TP-LINK TECHNOLOGIES CO.,LTD.",
		"00:D0:1A:C9:3F:BA": "URMET TLC S.P.A.",
		"1A:68:CB:07:15:E1": "",
	}
	for m, atteso := range casi {
		mac, _ := net.ParseMAC(m)
		if p := Produttore(mac); p != atteso {
			t.Errorf("%s: %q, atteso %q", m, p, atteso)
		}
	}
	mac, _ := net.ParseMAC("1A:68:CB:07:15:E1")
	if !Casuale(mac) {
		t.Error("1A:… dovrebbe essere un MAC casuale")
	}
}
