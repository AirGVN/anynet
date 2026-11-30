package nat

import (
	"net"
	"testing"
	"time"
)

func ip(s string) net.IP { return net.ParseIP(s).To4() }

func TestClassifica(t *testing.T) {
	casi := map[string]Tipo{
		"192.168.1.1": TipoPrivato, "10.1.2.3": TipoPrivato, "172.20.0.1": TipoPrivato,
		"100.64.0.1": TipoCGNAT, "100.127.255.254": TipoCGNAT, "100.128.0.1": TipoPubblico,
		"8.8.8.8": TipoPubblico, "172.32.0.1": TipoPubblico,
	}
	for s, atteso := range casi {
		if got := Classifica(ip(s)); got != atteso {
			t.Errorf("%s: %v, atteso %v", s, got, atteso)
		}
	}
	if Classifica(nil) != TipoNessuno {
		t.Error("nil dovrebbe essere TipoNessuno")
	}
}

func hops(ips ...string) []Hop {
	var out []Hop
	for i, s := range ips {
		h := Hop{N: i + 1}
		if s != "*" {
			h.IP = ip(s)
		}
		out = append(out, h)
	}
	return out
}

func TestAnalizza(t *testing.T) {
	pub := ip("93.1.2.3")
	casi := []struct {
		nome   string
		d      Dati
		atteso Esito
	}{
		{"senza IP pubblico", Dati{}, Sconosciuto},
		{"PC con IP pubblico", Dati{IPPubblico: pub, IPLocali: []net.IP{pub}}, NienteCGNAT},
		{"un solo salto", Dati{IPPubblico: pub, Hop: hops("93.1.2.3")}, NienteCGNAT},
		{"un solo salto anche se UPnP dice altro", Dati{IPPubblico: pub, IPWAN: ip("10.0.0.2"), Hop: hops("93.1.2.3")}, NienteCGNAT},
		{"due salti", Dati{IPPubblico: pub, Hop: hops("192.168.1.1", "93.1.2.3")}, DoppioNAT},
		{"due salti, PC con Tailscale", Dati{IPPubblico: pub, IPLocali: []net.IP{ip("100.101.102.103"), ip("192.168.50.10")}, Hop: hops("192.168.50.1", "93.1.2.3")}, DoppioNAT},
		{"molti salti", Dati{IPPubblico: pub, Hop: hops("192.168.1.1", "10.1.1.1", "*", "93.1.2.3")}, CGNAT},
		{"salti con 100.64", Dati{IPPubblico: pub, Hop: hops("192.168.1.1", "100.65.0.1")}, CGNAT},
		{"esce di casa e non torna", Dati{IPPubblico: pub, Hop: hops("192.168.1.1", "*", "*")}, CGNAT},
		{"nessuna risposta, UPnP uguale", Dati{IPPubblico: pub, IPWAN: pub, Hop: hops("*", "*")}, NienteCGNAT},
		{"nessuna risposta, UPnP 100.64", Dati{IPPubblico: pub, IPWAN: ip("100.70.1.2"), Hop: hops("*", "*")}, CGNAT},
		{"nessuna risposta, UPnP privato", Dati{IPPubblico: pub, IPWAN: ip("10.0.0.5"), Hop: hops("*")}, ProbabileCGNAT},
		{"nessuna risposta", Dati{IPPubblico: pub, Hop: hops("*", "*")}, Sconosciuto},
	}
	for _, c := range casi {
		if got := Analizza(c.d).Esito; got != c.atteso {
			t.Errorf("%s: esito %v, atteso %v", c.nome, got, c.atteso)
		}
	}
}

func TestLeggiTraceroute(t *testing.T) {
	out := `traceroute to 8.8.8.8 (8.8.8.8), 20 hops max, 60 byte packets
 1  192.168.1.1  0.512 ms
 2  *
 3  100.64.3.1  8.120 ms
 4  8.8.8.8  12.0 ms
 5  8.8.8.8  12.0 ms
`
	h := leggiTraceroute(out, ip("8.8.8.8"))
	if len(h) != 4 || h[1].IP != nil || !h[3].Raggiunto || h[2].Tempo == 0 {
		t.Fatalf("hop letti male: %+v", h)
	}
}

func TestUPnP(t *testing.T) {
	desc := `<?xml version="1.0"?><root><device><deviceList><device><deviceList><device>
<serviceList><service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType>
<controlURL>/ctl/IPConn</controlURL></service></serviceList></device></deviceList></device></deviceList></device></root>`
	ctrl, tipo, err := trovaServizioWAN([]byte(desc), "http://192.168.1.1:5000/rootDesc.xml")
	if err != nil || ctrl != "http://192.168.1.1:5000/ctl/IPConn" || tipo != "urn:schemas-upnp-org:service:WANIPConnection:1" {
		t.Fatalf("servizio WAN: %q %q %v", ctrl, tipo, err)
	}
	risp := `<s:Envelope><s:Body><u:GetExternalIPAddressResponse><NewExternalIPAddress>100.64.12.34</NewExternalIPAddress></u:GetExternalIPAddressResponse></s:Body></s:Envelope>`
	got, err := leggiIPEsterno([]byte(risp))
	if err != nil || !got.Equal(ip("100.64.12.34")) {
		t.Fatalf("IP esterno: %v %v", got, err)
	}
	if loc := leggiLocation([]byte("HTTP/1.1 200 OK\r\nLOCATION: http://192.168.1.1:5000/rootDesc.xml\r\n\r\n")); loc != "http://192.168.1.1:5000/rootDesc.xml" {
		t.Fatalf("location: %q", loc)
	}
}

func TestDoppioNATInCasa(t *testing.T) {
	h := hops("192.168.50.1", "203.0.113.7")
	h[1].Tempo = time.Millisecond
	v := Analizza(Dati{IPPubblico: ip("203.0.113.7"), Hop: h})
	if v.Esito != DoppioNAT || v.Titolo != "Doppio NAT in casa, non CGNAT" {
		t.Fatalf("verdetto: %+v", v)
	}
	if DescriviIPLocale(ip("100.101.102.103")) != "100.101.102.103 (VPN, es. Tailscale)" {
		t.Fatal("IP Tailscale non etichettato")
	}
}
