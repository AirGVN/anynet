package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// recordDNS è una riga dei risultati.
type recordDNS struct{ tipo, valore, dettagli string }

var tipiDNS = []string{"Tutti", "A", "AAAA", "MX", "NS", "TXT", "CNAME"}

func schedaDNS(a fyne.App, w fyne.Window) fyne.CanvasObject {
	imp := &impostazioni{app: a, titolo: "DNS", campi: []campo{
		{chiave: "dns.timeout", etichetta: "Tempo di risposta (ms)", aiuto: "Attesa massima per ogni domanda al DNS", pred: 3000, min: 500, max: 15000},
	}}

	nome := widget.NewEntry()
	nome.SetPlaceHolder("Nome di dominio, es. google.com (o un IP per il nome inverso)")
	tipo := widget.NewSelect(tipiDNS, nil)
	tipo.SetSelected("Tutti")
	server := widget.NewEntry()
	server.SetPlaceHolder("Server DNS (vuoto = quello del PC), es. 1.1.1.1")
	stato := widget.NewLabel("Scrivi un nome e premi Cerca.")
	stato.Wrapping = fyne.TextWrapWord

	var risultati []recordDNS
	tabella := widget.NewTable(
		func() (int, int) { return len(risultati) + 1, 3 },
		func() fyne.CanvasObject { return widget.NewLabel("CNAME") },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			l.TextStyle = fyne.TextStyle{Bold: id.Row == 0}
			if id.Row == 0 {
				l.SetText([]string{"Tipo", "Valore", "Dettagli"}[id.Col])
				return
			}
			r := risultati[id.Row-1]
			l.SetText([]string{r.tipo, r.valore, r.dettagli}[id.Col])
		},
	)
	tabella.SetColumnWidth(0, 70)
	tabella.SetColumnWidth(1, 420)
	tabella.SetColumnWidth(2, 160)

	var bottone *widget.Button
	bottone = widget.NewButtonWithIcon("Cerca", theme.SearchIcon(), func() {
		n := strings.TrimSuffix(strings.TrimSpace(nome.Text), ".")
		if n == "" {
			stato.SetText("Scrivi prima un nome di dominio.")
			return
		}
		srv := strings.TrimSpace(server.Text)
		res, err := risolutore(srv)
		if err != nil {
			stato.SetText(err.Error())
			return
		}
		t, timeout := tipo.Selected, imp.ms("dns.timeout")
		bottone.Disable()
		risultati = nil
		tabella.Refresh()
		stato.SetText("Cerco " + n + "…")
		go func() {
			inizio := time.Now()
			rec, err := cercaDNS(res, n, t, timeout)
			durata := time.Since(inizio)
			fyne.Do(func() {
				bottone.Enable()
				risultati = rec
				tabella.Refresh()
				da := "dal DNS del PC"
				if srv != "" {
					da = "da " + srv
				}
				switch {
				case len(rec) > 0:
					stato.SetText(fmt.Sprintf("%d risultati per %s, %s in %s.", len(rec), n, da, tempo(durata)))
				case err != nil:
					stato.SetText(err.Error())
				default:
					stato.SetText("Nessun record trovato per " + n + ".")
				}
			})
		}()
	})
	bottone.Importance = widget.HighImportance
	nome.OnSubmitted = func(string) { bottone.OnTapped() }
	server.OnSubmitted = nome.OnSubmitted

	alto := container.NewVBox(
		intestazione("DNS", "Cerca indirizzi e record DNS di un nome di dominio. Con un indirizzo IP trova il suo nome.", func() { imp.mostra(w) }),
		container.NewBorder(nil, nil, nil, tipo, nome),
		server,
		bottone,
		stato,
	)
	return container.NewBorder(alto, nil, nil, nil, tabella)
}

// risolutore usa il DNS del PC oppure il server indicato (porta 53 se manca).
func risolutore(server string) (*net.Resolver, error) {
	if server == "" {
		return net.DefaultResolver, nil
	}
	indirizzo := server
	if _, _, err := net.SplitHostPort(server); err != nil {
		indirizzo = net.JoinHostPort(strings.Trim(server, "[]"), "53")
	}
	if h, _, _ := net.SplitHostPort(indirizzo); net.ParseIP(h) == nil {
		return nil, errors.New("Il server DNS deve essere un indirizzo IP, es. 1.1.1.1 o 8.8.8.8.")
	}
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, rete, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, rete, indirizzo)
	}}, nil
}

// cercaDNS fa le domande richieste e raccoglie i record trovati, in ordine.
func cercaDNS(res *net.Resolver, nome, tipo string, timeout time.Duration) ([]recordDNS, error) {
	if ip := net.ParseIP(nome); ip != nil {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		nomi, err := res.LookupAddr(ctx, ip.String())
		var rec []recordDNS
		for _, n := range nomi {
			rec = append(rec, recordDNS{"PTR", strings.TrimSuffix(n, "."), "nome dell'indirizzo"})
		}
		return rec, spiegaDNS(err, nome)
	}

	domande := map[string]func(context.Context) ([]recordDNS, error){
		"A":    func(c context.Context) ([]recordDNS, error) { return indirizzi(c, res, "ip4", "A", nome) },
		"AAAA": func(c context.Context) ([]recordDNS, error) { return indirizzi(c, res, "ip6", "AAAA", nome) },
		"MX": func(c context.Context) ([]recordDNS, error) {
			mx, err := res.LookupMX(c, nome)
			var rec []recordDNS
			for _, m := range mx {
				rec = append(rec, recordDNS{"MX", strings.TrimSuffix(m.Host, "."), fmt.Sprintf("priorità %d", m.Pref)})
			}
			return rec, err
		},
		"NS": func(c context.Context) ([]recordDNS, error) {
			ns, err := res.LookupNS(c, nome)
			var rec []recordDNS
			for _, n := range ns {
				rec = append(rec, recordDNS{"NS", strings.TrimSuffix(n.Host, "."), "server del dominio"})
			}
			return rec, err
		},
		"TXT": func(c context.Context) ([]recordDNS, error) {
			txt, err := res.LookupTXT(c, nome)
			var rec []recordDNS
			for _, t := range txt {
				rec = append(rec, recordDNS{"TXT", t, ""})
			}
			return rec, err
		},
		"CNAME": func(c context.Context) ([]recordDNS, error) {
			cn, err := res.LookupCNAME(c, nome)
			cn = strings.TrimSuffix(cn, ".")
			if err != nil || strings.EqualFold(cn, nome) {
				return nil, err // nessun alias: il nome è già quello vero
			}
			return []recordDNS{{"CNAME", cn, "nome vero (alias)"}}, nil
		},
	}
	scelti := []string{tipo}
	if tipo == "Tutti" || domande[tipo] == nil {
		scelti = tipiDNS[1:]
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	var rec []recordDNS
	var primoErr error
	for _, t := range scelti {
		wg.Add(1)
		go func(t string) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			r, err := domande[t](ctx)
			mu.Lock()
			defer mu.Unlock()
			rec = append(rec, r...)
			if err != nil && primoErr == nil {
				primoErr = err
			}
		}(t)
	}
	wg.Wait()
	ordine := map[string]int{}
	for i, t := range tipiDNS {
		ordine[t] = i
	}
	sort.SliceStable(rec, func(i, j int) bool {
		if rec[i].tipo != rec[j].tipo {
			return ordine[rec[i].tipo] < ordine[rec[j].tipo]
		}
		return rec[i].valore < rec[j].valore
	})
	return rec, spiegaDNS(primoErr, nome)
}

func indirizzi(ctx context.Context, res *net.Resolver, rete, tipo, nome string) ([]recordDNS, error) {
	ips, err := res.LookupIP(ctx, rete, nome)
	var rec []recordDNS
	for _, ip := range ips {
		rec = append(rec, recordDNS{tipo, ip.String(), "indirizzo"})
	}
	return rec, err
}

// spiegaDNS traduce gli errori del DNS in frasi semplici.
func spiegaDNS(err error, nome string) error {
	if err == nil {
		return nil
	}
	var de *net.DNSError
	if errors.As(err, &de) {
		switch {
		case de.IsNotFound:
			return fmt.Errorf("Il nome %s non esiste, o non ha record di questo tipo.", nome)
		case de.IsTimeout:
			return errors.New("Il server DNS non ha risposto in tempo: controlla la connessione o prova un altro server.")
		}
	}
	return fmt.Errorf("Il DNS ha risposto con un errore: %v", err)
}
