package main

import (
	"fmt"
	"net"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/scan"
)

// Insiemi di porte proposti all'utente, dal più veloce al più completo.
// Per le porte comuni l'elenco UDP è diverso da quello TCP.
var insiemi = []struct{ nome, tcp, udp string }{
	{"Porte comuni (veloce)", "21,22,23,25,53,80,110,143,443,445,3306,3389,5432,6379,8080", scan.PorteUDPComuni},
	{"Prime 1024 porte", "1-1024", "1-1024"},
	{"Tutte le porte", "1-65535", "1-65535"},
}

// riga è una porta trovata, TCP o UDP.
type riga struct {
	porta      int
	protocollo string
	stato      string
	servizio   string
}

// descrizioni spiega in parole semplici a cosa serve un servizio.
var descrizioni = map[string]string{
	"ftp":        "Trasferimento file",
	"ssh":        "Accesso remoto sicuro",
	"telnet":     "Accesso remoto non cifrato",
	"smtp":       "Invio email",
	"dns":        "Risoluzione nomi",
	"http":       "Sito web",
	"pop3":       "Ricezione email",
	"imap":       "Ricezione email",
	"https":      "Sito web sicuro",
	"smb":        "Condivisione file Windows",
	"mysql":      "Database MySQL",
	"rdp":        "Desktop remoto Windows",
	"postgresql": "Database PostgreSQL",
	"redis":      "Database Redis",
	"http-alt":   "Sito web (porta alternativa)",
	"dhcp":       "Assegna gli indirizzi IP",
	"tftp":       "Trasferimento file semplice",
	"ntp":        "Ora esatta",
	"netbios":    "Nomi dei PC Windows",
	"snmp":       "Monitoraggio dispositivi",
	"ike":        "VPN IPsec",
	"ipsec-nat":  "VPN IPsec (dietro NAT)",
	"syslog":     "Raccolta log",
	"openvpn":    "VPN OpenVPN",
	"ssdp":       "Scoperta dispositivi UPnP",
	"sip":        "Telefonia VoIP",
	"mdns":       "Nomi .local in rete",
	"wireguard":  "VPN WireGuard",
}

type testPorte struct {
	contenuto fyne.CanvasObject
	host      *widget.Entry
}

// imposta scrive un indirizzo nel campo host (usato dalla Discovery).
func (t *testPorte) imposta(host string) { t.host.SetText(host) }

func nuovoTestPorte(a fyne.App, w fyne.Window) *testPorte {
	imp := &impostazioni{app: a, titolo: "Port forwarding test", campi: []campo{
		{chiave: "porte.paralleli", etichetta: "Connessioni in parallelo", aiuto: "Quante porte controllare insieme", pred: 1000, min: 1, max: 5000},
		{chiave: "porte.timeout", etichetta: "Tempo di risposta TCP (ms)", aiuto: "Attesa per porta; 0 = automatico", pred: 0, min: 0, max: 10000},
		{chiave: "porte.timeout_udp", etichetta: "Tempo di risposta UDP (ms)", aiuto: "Attesa per porta UDP (2 tentativi)", pred: 1500, min: 100, max: 10000},
		{chiave: "porte.filtrate", etichetta: "Mostra UDP aperte|filtrate", aiuto: "Elenca anche le porte UDP senza risposta", pred: 1, min: 0, max: 1, interruttore: true},
	}}

	host := widget.NewEntry()
	host.SetPlaceHolder("Indirizzo da controllare, es. 192.168.1.1 o example.com")

	nomi := make([]string, len(insiemi))
	for i, s := range insiemi {
		nomi[i] = s.nome
	}
	scelta := widget.NewSelect(nomi, nil)
	scelta.SetSelectedIndex(0)
	protocollo := widget.NewRadioGroup([]string{"TCP", "UDP", "TCP e UDP"}, nil)
	protocollo.Horizontal = true
	protocollo.Required = true
	protocollo.SetSelected("TCP")
	spiegaUDP := widget.NewLabel("UDP: se una porta non risponde non si può sapere se è aperta o bloccata da un firewall; in quel caso compare come \"aperta|filtrata\".")
	spiegaUDP.Wrapping = fyne.TextWrapWord
	spiegaUDP.Importance = widget.LowImportance
	spiegaUDP.Hide()
	protocollo.OnChanged = func(v string) {
		if v == "TCP" {
			spiegaUDP.Hide()
		} else {
			spiegaUDP.Show()
		}
	}

	stato := widget.NewLabel("Scrivi un indirizzo e premi Scansiona.")
	stato.Wrapping = fyne.TextWrapWord
	barra := widget.NewProgressBar()
	barra.Hide()

	var righe []riga
	tabella := widget.NewTable(
		func() (int, int) { return len(righe) + 1, 5 },
		func() fyne.CanvasObject { return widget.NewLabel("Desktop remoto Windows") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			l.TextStyle = fyne.TextStyle{Bold: id.Row == 0}
			if id.Row == 0 {
				l.SetText([]string{"Porta", "Protocollo", "Stato", "Servizio", "A cosa serve"}[id.Col])
				return
			}
			r := righe[id.Row-1]
			switch id.Col {
			case 0:
				l.SetText(fmt.Sprint(r.porta))
			case 1:
				l.SetText(r.protocollo)
			case 2:
				l.SetText(r.stato)
			case 3:
				l.SetText(valore(r.servizio, "sconosciuto"))
			case 4:
				l.SetText(valore(descrizioni[r.servizio], "—"))
			}
		},
	)
	tabella.SetColumnWidth(0, 70)
	tabella.SetColumnWidth(1, 90)
	tabella.SetColumnWidth(2, 130)
	tabella.SetColumnWidth(3, 110)
	tabella.SetColumnWidth(4, 230)

	var bottone *widget.Button
	bottone = widget.NewButtonWithIcon("Scansiona", theme.SearchIcon(), func() {
		h := strings.TrimSpace(host.Text)
		if h == "" {
			stato.SetText("Scrivi prima un indirizzo.")
			return
		}
		ins := insiemi[scelta.SelectedIndex()]
		var porteTCP, porteUDP []int
		if protocollo.Selected != "UDP" {
			porteTCP, _ = scan.ParsePorte(ins.tcp)
		}
		if protocollo.Selected != "TCP" {
			porteUDP, _ = scan.ParsePorte(ins.udp)
		}
		totale := len(porteTCP) + len(porteUDP)
		paralleli, timeout := imp.int("porte.paralleli"), imp.ms("porte.timeout")
		timeoutUDP, mostraFiltrate := imp.ms("porte.timeout_udp"), imp.bool("porte.filtrate")

		bottone.Disable()
		righe = nil
		tabella.Refresh()
		barra.SetValue(0)
		barra.Show()
		stato.SetText("Controllo " + h + "…")

		go func() {
			fine := func(msg string) {
				fyne.Do(func() {
					barra.Hide()
					stato.SetText(msg)
					bottone.Enable()
				})
			}
			if _, err := net.LookupHost(h); err != nil {
				fine("Non trovo l'indirizzo \"" + h + "\". Controlla di averlo scritto bene.")
				return
			}
			inizio := time.Now()
			fatteTCP := 0
			avanza := func(base int) func(fatte, tot int) {
				return func(fatte, tot int) {
					if fatte%50 == 0 || fatte == tot {
						fyne.Do(func() { barra.SetValue(float64(base+fatte) / float64(totale)) })
					}
				}
			}
			var trovate []riga
			aperteTCP, aperteUDP, filtrate := 0, 0, 0

			if len(porteTCP) > 0 {
				if timeout == 0 {
					fyne.Do(func() { stato.SetText("Misuro la velocità di risposta di " + h + "…") })
					timeout = scan.StimaTimeout(h, 800*time.Millisecond)
				}
				fyne.Do(func() {
					stato.SetText(fmt.Sprintf("Controllo %d porte TCP su %s (attesa %s per porta)…", len(porteTCP), h, timeout))
				})
				for _, r := range scan.TCPConAvanzamento(h, porteTCP, timeout, paralleli, avanza(0)) {
					if r.Aperta {
						aperteTCP++
						trovate = append(trovate, riga{r.Porta, "TCP", "aperta", r.Servizio})
					}
				}
				fatteTCP = len(porteTCP)
			}
			if len(porteUDP) > 0 {
				fyne.Do(func() {
					stato.SetText(fmt.Sprintf("Controllo %d porte UDP su %s (attesa %s per porta)…", len(porteUDP), h, timeoutUDP))
				})
				var senzaRisposta []riga
				for _, r := range scan.UDP(h, porteUDP, timeoutUDP, paralleli, avanza(fatteTCP)) {
					switch r.Stato {
					case scan.UDPAperta:
						aperteUDP++
						trovate = append(trovate, riga{r.Porta, "UDP", "aperta", r.Servizio})
					case scan.UDPApertaFiltrata:
						filtrate++
						senzaRisposta = append(senzaRisposta, riga{r.Porta, "UDP", "aperta|filtrata", r.Servizio})
					}
				}
				// Se un firewall blocca tutto, le porte senza risposta sono
				// migliaia: in quel caso si mostra solo il conteggio.
				if mostraFiltrate && len(senzaRisposta) <= maxFiltrate {
					trovate = append(trovate, senzaRisposta...)
				}
			}
			durata := time.Since(inizio).Round(100 * time.Millisecond)
			fyne.Do(func() {
				righe = trovate
				tabella.Refresh()
			})

			var parti []string
			if len(porteTCP) > 0 {
				parti = append(parti, fmt.Sprintf("TCP: %d aperte su %d", aperteTCP, len(porteTCP)))
			}
			if len(porteUDP) > 0 {
				p := fmt.Sprintf("UDP: %d aperte, %d aperte|filtrate su %d", aperteUDP, filtrate, len(porteUDP))
				if mostraFiltrate && filtrate > maxFiltrate {
					p += fmt.Sprintf(" (le aperte|filtrate sono più di %d e non sono elencate: probabilmente c'è un firewall)", maxFiltrate)
				}
				parti = append(parti, p)
			}
			fine(fmt.Sprintf("%s. %s. Tempo: %s.", h, strings.Join(parti, "; "), durata))
		}()
	})
	bottone.Importance = widget.HighImportance
	host.OnSubmitted = func(string) { bottone.OnTapped() }

	alto := container.NewVBox(
		intestazione("Port forwarding test", "Controlla quali porte TCP e UDP sono aperte su un dispositivo.", func() { imp.mostra(w) }),
		host,
		container.NewBorder(nil, nil, protocollo, nil, scelta),
		spiegaUDP,
		bottone,
		barra,
		stato,
	)
	return &testPorte{contenuto: container.NewBorder(alto, nil, nil, nil, tabella), host: host}
}

// maxFiltrate è il numero massimo di porte UDP "aperta|filtrata" elencate.
const maxFiltrate = 100
