package scan

import (
	"net"
	"reflect"
	"testing"
	"time"
)

func TestParsePorte(t *testing.T) {
	got, err := ParsePorte("80, 22,20-23")
	if err != nil {
		t.Fatal(err)
	}
	want := []int{20, 21, 22, 23, 80}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, bad := range []string{"", "0", "70000", "10-5", "abc"} {
		if _, err := ParsePorte(bad); err == nil {
			t.Errorf("atteso errore per %q", bad)
		}
	}
}

func TestTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	aperta := ln.Addr().(*net.TCPAddr).Port

	// Una porta chiusa: apri e chiudi subito un listener per ottenerla.
	tmp, _ := net.Listen("tcp", "127.0.0.1:0")
	chiusa := tmp.Addr().(*net.TCPAddr).Port
	tmp.Close()

	res := TCP("127.0.0.1", []int{aperta, chiusa}, time.Second, 2)
	if !res[0].Aperta || res[1].Aperta {
		t.Fatalf("risultati inattesi: %+v", res)
	}
}

func TestStimaTimeout(t *testing.T) {
	// Su localhost le porte chiuse rispondono subito: timeout minimo.
	if got := StimaTimeout("127.0.0.1", 5*time.Second); got != TimeoutMinimo {
		t.Fatalf("timeout stimato %v, atteso %v", got, TimeoutMinimo)
	}
}

func TestUDP(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 1500)
		for {
			n, da, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			pc.WriteTo(buf[:n], da)
		}
	}()
	aperta := pc.LocalAddr().(*net.UDPAddr).Port
	tmp, _ := net.ListenPacket("udp", "127.0.0.1:0")
	chiusa := tmp.LocalAddr().(*net.UDPAddr).Port
	tmp.Close()

	res := UDP("127.0.0.1", []int{aperta, chiusa}, time.Second, 2, nil)
	if res[0].Stato != UDPAperta || res[1].Stato != UDPChiusa {
		t.Fatalf("risultati inattesi: %+v", res)
	}
}

func TestSondeUDP(t *testing.T) {
	for p := range serviziUDP {
		_ = sondaUDP(p)
	}
	if len(sondaUDP(123)) != 48 {
		t.Fatal("sonda NTP errata")
	}
	if s := sondaUDP(161); int(s[1]) != len(s)-2 {
		t.Fatalf("lunghezza SNMP errata: %d vs %d", s[1], len(s)-2)
	}
}
