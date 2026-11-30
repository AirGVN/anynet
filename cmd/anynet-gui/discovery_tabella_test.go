package main

import (
	"image/png"
	"net"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/discovery"
	"github.com/AirGVN/anynet/internal/oui"
)

func esempioDispositivi() []discovery.Dispositivo {
	mac := func(s string) net.HardwareAddr { m, _ := net.ParseMAC(s); return m }
	d := []discovery.Dispositivo{
		{IP: net.IPv4(192, 168, 1, 164).To4(), Nome: "SEC-TRAMONTANI.securcom.it", MAC: mac("68:7A:64:B7:C1:40"), Questo: true,
			Servizi: []discovery.Servizio{{Porta: 445, Nome: "Cartelle condivise (SMB)"}, {Porta: 3389, Nome: "Desktop remoto (RDP)"}}},
		{IP: net.IPv4(192, 168, 1, 1).To4(), Nome: "AGGPON_2024.homenet.telecomitalia.it", MAC: mac("90:EC:77:3B:38:7B"),
			Servizi: []discovery.Servizio{{Porta: 80, Nome: "Sito web (HTTP)", URL: "http://192.168.1.1"}, {Porta: 443, Nome: "Sito web (HTTPS)", URL: "https://192.168.1.1"}}},
		{IP: net.IPv4(192, 168, 1, 33).To4(), Nome: "PC-2021156", MAC: mac("BC:AD:28:0D:0B:A3"),
			Servizi: []discovery.Servizio{{Porta: 554, Nome: "Video (RTSP)"}}},
		{IP: net.IPv4(192, 168, 1, 112).To4(), Nome: "iPhonedaddalena.home", MAC: mac("08:91:15:74:73:CF")},
		{IP: net.IPv4(192, 168, 1, 150).To4(), MAC: mac("1A:68:CB:07:15:E1")},
		{IP: net.IPv4(192, 168, 1, 183).To4(), MAC: mac("98:DA:C4:A2:BD:EA")},
	}
	for i := range d {
		d[i].Produttore = oui.Produttore(d[i].MAC)
	}
	return d
}

func TestTabellaDiscovery(t *testing.T) {
	a := test.NewApp()
	var porte string
	tab := nuovaTabellaDiscovery(a, func(ip string) { porte = ip })
	tab.imposta(esempioDispositivi())
	if len(tab.righe) != 6 || tab.righe[0].d.IP.String() != "192.168.1.1" {
		t.Fatalf("righe iniziali errate: %d", len(tab.righe))
	}
	// Clic sul router: si aprono i suoi 2 servizi più "Controlla tutte le porte".
	tab.tabella.OnSelected(widget.TableCellID{Row: 0, Col: 1})
	if len(tab.righe) != 9 || tab.righe[1].servizio.Porta != 80 || !tab.righe[3].porte {
		t.Fatalf("espansione errata: %d righe", len(tab.righe))
	}
	tab.tabella.OnSelected(widget.TableCellID{Row: 3, Col: 1})
	if porte != "192.168.1.1" {
		t.Fatalf("test porte aperto su %q", porte)
	}
	// Dispositivo senza servizi: si va diretti al test porte.
	tab.tabella.OnSelected(widget.TableCellID{Row: 6, Col: 2})
	if porte != "192.168.1.150" {
		t.Fatalf("test porte aperto su %q", porte)
	}
	// Ordine per nome: quelli senza nome in fondo.
	tab.ordina(1)
	if n := tab.disp[0].Nome; n != "AGGPON_2024.homenet.telecomitalia.it" || tab.disp[5].Nome != "" {
		t.Fatalf("ordine per nome errato: %q", n)
	}
	tab.ordina(2)
	tab.ordina(2) // IP decrescente
	if tab.disp[0].IP.String() != "192.168.1.183" {
		t.Fatalf("ordine per IP decrescente errato: %v", tab.disp[0].IP)
	}

	if dir := os.Getenv("ANYNET_SCREENSHOT"); dir != "" {
		tab.ordina(2)
		w := test.NewWindow(tab.tabella)
		w.Resize(fyne.NewSize(900, 420))
		f, err := os.Create(filepath.Join(dir, "Discovery-tabella.png"))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, w.Canvas().Capture())
		f.Close()
	}
}
