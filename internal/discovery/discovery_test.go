package discovery

import (
	"context"
	"testing"
	"time"
)

func TestHost(t *testing.T) {
	n, err := ParseRete("192.168.1.77")
	if err != nil {
		t.Fatal(err)
	}
	ips, err := Host(n)
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) != 254 || ips[0].String() != "192.168.1.1" || ips[253].String() != "192.168.1.254" {
		t.Fatalf("host inattesi: %d, %v ... %v", len(ips), ips[0], ips[len(ips)-1])
	}
	if _, err := ParseRete("10.0.0.0/8"); err != nil {
		t.Fatal(err)
	}
	big, _ := ParseRete("10.0.0.0/8")
	if _, err := Host(big); err == nil {
		t.Fatal("atteso errore per rete troppo grande")
	}
}

func TestCercaLoopback(t *testing.T) {
	n, _ := ParseRete("127.0.0.0/30")
	d, err := Cerca(context.Background(), n, Opzioni{Paralleli: 4, Timeout: 500 * time.Millisecond}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(d) == 0 || d[0].IP.String() != "127.0.0.1" {
		t.Fatalf("127.0.0.1 dovrebbe rispondere: %+v", d)
	}
}
