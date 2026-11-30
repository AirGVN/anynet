package discovery

import (
	"encoding/binary"
	"net"
	"testing"
)

func TestNetBIOS(t *testing.T) {
	q := richiestaNetBIOS(0x1234)
	if len(q) != 50 || string(q[13:15]) != "CK" {
		t.Fatalf("richiesta errata: %d byte %q", len(q), q[13:15])
	}
	// Risposta: stessa intestazione e nome, poi 2 nomi (gruppo e computer).
	r := append([]byte{}, q[:12]...)
	r = append(r, q[12:46]...)
	r = append(r, 0, 0x21, 0, 1, 0, 0, 0, 0)
	voce := func(nome string, suffisso byte, flag uint16) []byte {
		b := []byte(nome + "               ")[:15]
		b = append(b, suffisso)
		return binary.BigEndian.AppendUint16(b, flag)
	}
	dati := append([]byte{2}, voce("WORKGROUP", 0, 0x8400)...)
	dati = append(dati, voce("SEC-PORTINCASA", 0, 0x0400)...)
	r = binary.BigEndian.AppendUint16(r, uint16(len(dati)))
	r = append(r, dati...)
	n, err := leggiNetBIOS(r)
	if err != nil || n != "SEC-PORTINCASA" {
		t.Fatalf("nome %q, errore %v", n, err)
	}
}

func TestNomeInverso(t *testing.T) {
	if n := nomeInverso(net.IPv4(192, 168, 1, 112)); n != "112.1.168.192.in-addr.arpa." {
		t.Fatal(n)
	}
}
