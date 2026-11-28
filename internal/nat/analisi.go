package nat

import (
	"context"
	"net"
	"sync"
	"time"
)

// Esito del controllo.
type Esito int

const (
	Sconosciuto    Esito = iota // non abbiamo abbastanza dati
	NienteCGNAT                 // il router ha l'IP pubblico: niente CGNAT
	ProbabileNo                 // dal traceroute sembra di no, senza conferma dal router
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
	Destinazione string        // host del traceroute, es. 8.8.8.8
	MaxHop       int           // passaggi massimi
	Timeout      time.Duration // attesa per ogni passaggio
	UsaUPnP      bool          // chiede al router il suo IP WAN
}

// OpzioniPredefinite vanno bene quasi sempre.
func OpzioniPredefinite() Opzioni {
	return Opzioni{Destinazione: "8.8.8.8", MaxHop: 20, Timeout: time.Second, UsaUPnP: true}
}

// Controlla raccoglie in parallelo IP pubblico, IP WAN del router e traceroute.
// fase riceve brevi messaggi di stato; hop riceve i passaggi man mano.
func Controlla(ctx context.Context, o Opzioni, fase func(string), hop func(Hop)) Dati {
	if fase == nil {
		fase = func(string) {}
	}
	d := Dati{IPLocali: IPLocali()}
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		d.IPPubblico, d.ErrPubblico = IPPubblico(ctx, "tcp4")
	}()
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
	go func() {
		defer wg.Done()
		ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", o.Destinazione)
		if err != nil || len(ips) == 0 {
			d.ErrTrace = err
			return
		}
		fase("Traccio il percorso verso " + o.Destinazione + "…")
		d.Hop, d.ErrTrace = Traceroute(ctx, ips[0], o.MaxHop, o.Timeout, hop)
	}()
	fase("Chiedo l'IP pubblico e interrogo il router…")
	wg.Wait()
	return d
}

// Analizza decide se siamo sotto CGNAT.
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

	if d.IPWAN != nil {
		wan := d.IPWAN.String()
		switch {
		case d.IPWAN.Equal(d.IPPubblico):
			return Verdetto{NienteCGNAT, "Non sei sotto CGNAT",
				"Il router ha l'indirizzo pubblico " + pub + ", lo stesso con cui ti vede Internet. Puoi aprire le porte (port forwarding) direttamente sul router."}
		case Classifica(d.IPWAN) == TipoCGNAT:
			return Verdetto{CGNAT, "Sei sotto CGNAT",
				"Il router ha l'indirizzo " + wan + ", che appartiene alla rete 100.64.0.0/10 usata dai provider per il CGNAT. Il tuo IP pubblico " + pub + " è condiviso con altri clienti: aprire le porte sul router non basta. Chiedi al provider un IP pubblico (a volte è gratis o costa poco)."}
		case Classifica(d.IPWAN) == TipoPrivato:
			return Verdetto{DoppioNAT, "Il router è dietro un altro NAT",
				"Il router ha l'indirizzo privato " + wan + ", quindi davanti c'è un altro apparecchio che fa NAT. Se è un secondo modem/router di casa, apri le porte su entrambi (o mettilo in modalità bridge). Se no, è il provider: sei sotto CGNAT e ti serve un IP pubblico dal provider."}
		default:
			return Verdetto{CGNAT, "Sei sotto CGNAT (o usi una VPN)",
				"Il router dice di avere l'IP " + wan + ", ma Internet ti vede come " + pub + ". Se non stai usando una VPN o un proxy, il provider sta facendo NAT davanti a te."}
		}
	}

	// Senza risposta dal router: guardiamo il percorso dopo il primo passaggio (il router di casa).
	primoPubblico := -1
	var cgnat, privati []string
	for i, h := range d.Hop {
		if h.IP == nil {
			continue
		}
		t := Classifica(h.IP)
		if t == TipoPubblico {
			primoPubblico = i
			break
		}
		if i == 0 {
			continue
		}
		if t == TipoCGNAT {
			cgnat = append(cgnat, h.IP.String())
		} else if t == TipoPrivato {
			privati = append(privati, h.IP.String())
		}
	}
	nota := " Per una risposta sicura attiva l'UPnP sul router, oppure confronta l'IP WAN che vedi nella pagina del router con " + pub + "."
	switch {
	case len(cgnat) > 0:
		return Verdetto{ProbabileCGNAT, "Probabilmente sei sotto CGNAT",
			"Subito dopo il tuo router i pacchetti passano da " + cgnat[0] + ", un indirizzo della rete 100.64.0.0/10 usata per il CGNAT." + nota}
	case len(privati) > 0:
		return Verdetto{DoppioNAT, "Possibile doppio NAT o CGNAT",
			"Dopo il tuo router c'è ancora un indirizzo privato (" + privati[0] + "): può essere un secondo router di casa, il CGNAT del provider o solo la rete interna del provider." + nota}
	case primoPubblico >= 1:
		return Verdetto{ProbabileNo, "Probabilmente non sei sotto CGNAT",
			"Subito dopo il tuo router i pacchetti escono su Internet, senza passare da indirizzi privati o di CGNAT." + nota}
	}
	return Verdetto{Sconosciuto, "Non riesco a capirlo",
		"Il router non risponde via UPnP e il traceroute non ha dato abbastanza informazioni." + nota}
}
