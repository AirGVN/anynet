package nat

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"
)

// Esito del controllo.
type Esito int

const (
	Sconosciuto    Esito = iota // non abbiamo abbastanza dati
	NienteCGNAT                 // il router ha l'IP pubblico: niente CGNAT
	DoppioNAT                   // il router è dietro un altro NAT (provider o secondo router)
	ProbabileCGNAT              // dal traceroute sembra di sì, senza conferma dal router
	CGNAT                       // confermato
)

// Dati raccolti da Controlla.
type Dati struct {
	IPPubblico  net.IP // IPv4 con cui Internet ci vede
	IPv6        net.IP // IPv6 pubblico, se c'è
	IPWAN       net.IP // IP WAN dichiarato dal router via UPnP (nil se non disponibile)
	IPLocali    []net.IP
	Hop         []Hop
	ErrPubblico error
	ErrTrace    error
}

// Verdetto spiegato in parole semplici.
type Verdetto struct {
	Esito       Esito
	Titolo      string
	Spiegazione string
}

// Opzioni del controllo.
type Opzioni struct {
	MaxHop  int           // passaggi massimi del traceroute
	Timeout time.Duration // attesa per ogni passaggio
	UsaUPnP bool          // chiede al router il suo IP WAN (conferma in più)
}

// OpzioniPredefinite vanno bene quasi sempre.
func OpzioniPredefinite() Opzioni {
	return Opzioni{MaxHop: 15, Timeout: time.Second, UsaUPnP: true}
}

// Controlla legge l'IP pubblico e poi fa un traceroute verso sé stessi:
// se l'IP pubblico è sul router di casa risponde al primo salto, se invece
// è su un apparecchio del provider (CGNAT) servono più salti.
// In parallelo chiede al router il suo IP WAN via UPnP.
// fase riceve brevi messaggi di stato; hop riceve i passaggi man mano.
func Controlla(ctx context.Context, o Opzioni, fase func(string), hop func(Hop)) Dati {
	if fase == nil {
		fase = func(string) {}
	}
	d := Dati{IPLocali: IPLocali()}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		c, annulla := context.WithTimeout(ctx, 5*time.Second)
		defer annulla()
		d.IPv6, _ = IPPubblico(c, "tcp6")
	}()
	go func() {
		defer wg.Done()
		if !o.UsaUPnP {
			return
		}
		c, annulla := context.WithTimeout(ctx, 6*time.Second)
		defer annulla()
		d.IPWAN, _ = IPWANRouter(c)
	}()

	fase("Chiedo a Internet il tuo IP pubblico…")
	d.IPPubblico, d.ErrPubblico = IPPubblico(ctx, "tcp4")
	if d.IPPubblico != nil {
		fase("Traceroute verso il tuo IP pubblico " + d.IPPubblico.String() + "…")
		d.Hop, d.ErrTrace = Traceroute(ctx, d.IPPubblico, o.MaxHop, o.Timeout, hop)
	}
	wg.Wait()
	return d
}

// SaltiVersoSe dice a quale salto ha risposto il proprio IP pubblico (0 se mai).
func SaltiVersoSe(d Dati) int {
	for _, h := range d.Hop {
		if h.IP != nil && d.IPPubblico != nil && h.IP.Equal(d.IPPubblico) {
			return h.N
		}
	}
	return 0
}

// Analizza decide se siamo sotto CGNAT. Il criterio principale è il
// traceroute verso il proprio IP pubblico: un solo salto vuol dire che
// l'IP è sul router di casa, più salti che c'è un altro NAT davanti.
func Analizza(d Dati) Verdetto {
	if d.IPPubblico == nil {
		return Verdetto{Sconosciuto, "Non riesco a capirlo",
			"Non sono riuscito a ottenere l'IP pubblico: controlla di essere connesso a Internet."}
	}
	pub := d.IPPubblico.String()

	for _, l := range d.IPLocali {
		if l.Equal(d.IPPubblico) {
			return Verdetto{NienteCGNAT, "Nessun NAT: sei direttamente su Internet",
				"Questo computer ha proprio l'IP pubblico " + pub + ", senza router che fa da filtro. Attenzione: tutte le porte aperte sul PC sono visibili da Internet."}
		}
	}

	n := SaltiVersoSe(d)
	var cgnat []string
	altri := 0 // salti dopo il primo che hanno risposto
	for _, h := range d.Hop {
		if h.IP == nil || h.IP.Equal(d.IPPubblico) {
			continue
		}
		if Classifica(h.IP) == TipoCGNAT {
			cgnat = append(cgnat, h.IP.String())
		}
		if h.N > 1 {
			altri++
		}
	}
	primo := Hop{}
	if len(d.Hop) > 0 {
		primo = d.Hop[0]
	}

	switch {
	case n == 1:
		return Verdetto{NienteCGNAT, "Non sei sotto CGNAT",
			"Il traceroute verso il tuo IP pubblico " + pub + " arriva in 1 solo salto: quell'indirizzo è proprio sul tuo router. Puoi aprire le porte (port forwarding) direttamente sul router."}
	case n > 1 && len(cgnat) > 0:
		return Verdetto{CGNAT, "Sei sotto CGNAT",
			fmt.Sprintf("Il traceroute verso il tuo IP pubblico %s fa %d salti e passa da %s, un indirizzo della rete 100.64.0.0/10 usata dai provider per il CGNAT. L'IP pubblico è condiviso con altri clienti: aprire le porte sul router non basta. Chiedi al provider un IP pubblico.", pub, n, cgnat[0])}
	case n == 2 && tempoSalto(d, 2) <= 5*time.Millisecond:
		return Verdetto{DoppioNAT, "Doppio NAT in casa, non CGNAT",
			"Il tuo IP pubblico " + pub + " risponde al 2° salto in " + tempoSalto(d, 2).String() + ": è un apparecchio in casa tua (per esempio un gateway multi-WAN o il modem del provider) davanti al tuo router. Non sei sotto CGNAT. Per aprire le porte, inoltrale prima su quell'apparecchio verso il tuo router e poi sul router verso il PC, oppure metti l'apparecchio in modalità bridge."}
	case n == 2:
		return Verdetto{DoppioNAT, "Doppio NAT: c'è un altro apparecchio davanti al tuo router",
			"Il tuo IP pubblico " + pub + " risponde al 2° salto: è sull'apparecchio subito dopo il tuo router. Di solito è un modem/gateway di casa (o del provider), quindi un doppio NAT e non CGNAT: apri le porte su entrambi o metti quell'apparecchio in modalità bridge. Il tempo di risposta (" + tempoSalto(d, 2).String() + ") è un po' alto, quindi potrebbe anche essere un CGNAT del provider."}
	case n > 2:
		return Verdetto{CGNAT, "Sei sotto CGNAT",
			fmt.Sprintf("Il traceroute verso il tuo IP pubblico %s fa %d salti: l'indirizzo non è sul tuo router ma dentro la rete del provider, quindi è condiviso (CGNAT). Aprire le porte sul router non basta: chiedi al provider un IP pubblico.", pub, n)}
	case primo.IP != nil || altri > 0:
		// Il tuo IP non ha risposto, ma il router ha inoltrato il pacchetto
		// invece di tenerselo: quindi l'IP pubblico non è suo.
		return Verdetto{CGNAT, "Sei sotto CGNAT",
			"Il traceroute verso il tuo IP pubblico " + pub + " non si ferma al tuo router: il pacchetto esce di casa e non torna. Vuol dire che l'IP pubblico non è sul tuo router ma su un apparecchio del provider (CGNAT). Aprire le porte sul router non basta."}
	}

	// Nessuno ha risposto al traceroute: ci affidiamo al router (UPnP), se possibile.
	if d.IPWAN != nil {
		wan := d.IPWAN.String()
		switch {
		case d.IPWAN.Equal(d.IPPubblico):
			return Verdetto{NienteCGNAT, "Non sei sotto CGNAT",
				"Il traceroute non ha avuto risposte, ma il router dice di avere l'IP " + pub + ", lo stesso con cui ti vede Internet."}
		case Classifica(d.IPWAN) == TipoCGNAT:
			return Verdetto{CGNAT, "Sei sotto CGNAT",
				"Il router ha l'indirizzo " + wan + ", della rete 100.64.0.0/10 usata per il CGNAT, mentre Internet ti vede come " + pub + "."}
		default:
			return Verdetto{ProbabileCGNAT, "Probabilmente sei sotto CGNAT",
				"Il router dice di avere l'IP " + wan + ", ma Internet ti vede come " + pub + ": davanti al router c'è un altro NAT (provider o secondo router), oppure stai usando una VPN."}
		}
	}
	return Verdetto{Sconosciuto, "Non riesco a capirlo",
		"Nessuno ha risposto al traceroute verso il tuo IP pubblico " + pub + " (forse il router blocca il ping). Prova ad aumentare il tempo di risposta dall'ingranaggio, oppure confronta l'IP WAN nella pagina del router con " + pub + "."}
}

// tempoSalto restituisce il tempo di risposta del salto n.
func tempoSalto(d Dati, n int) time.Duration {
	for _, h := range d.Hop {
		if h.N == n {
			return h.Tempo
		}
	}
	return 0
}

// DescriviIPLocale spiega un indirizzo del PC: i 100.64.0.0/10 sul PC
// sono quasi sempre una VPN come Tailscale, non un indizio di CGNAT.
func DescriviIPLocale(ip net.IP) string {
	if Classifica(ip) == TipoCGNAT {
		return ip.String() + " (VPN, es. Tailscale)"
	}
	return ip.String()
}
