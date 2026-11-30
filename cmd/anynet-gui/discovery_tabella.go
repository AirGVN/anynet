package main

import (
	"encoding/binary"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/AirGVN/anynet/internal/discovery"
	"github.com/AirGVN/anynet/internal/oui"
)

// Colonne della tabella, come negli scanner di rete più diffusi.
var colonneDiscovery = []struct {
	titolo    string
	larghezza float32
}{
	{"Stato", 140}, {"Nome", 250}, {"IP", 115}, {"Produttore", 240}, {"Indirizzo MAC", 160},
}

// rigaDiscovery è una riga visibile: un dispositivo oppure, sotto un
// dispositivo aperto, uno dei suoi servizi o il collegamento al test porte.
type rigaDiscovery struct {
	d        *discovery.Dispositivo
	servizio *discovery.Servizio
	porte    bool
}

type tabellaDiscovery struct {
	tabella   *widget.Table
	disp      []discovery.Dispositivo
	righe     []rigaDiscovery
	aperti    map[string]bool // IP dei dispositivi con i servizi in vista
	colonna   int             // colonna di ordinamento
	crescente bool
}

func nuovaTabellaDiscovery(a fyne.App, apriPorte func(ip string)) *tabellaDiscovery {
	t := &tabellaDiscovery{aperti: map[string]bool{}, colonna: 2, crescente: true}
	t.tabella = widget.NewTable(
		func() (int, int) { return len(t.righe), len(colonneDiscovery) },
		func() fyne.CanvasObject {
			freccia := widget.NewIcon(theme.MenuExpandIcon())
			pc := widget.NewIcon(theme.ComputerIcon())
			l := widget.NewLabel("nome-dispositivo.local")
			l.Truncation = fyne.TextTruncateEllipsis
			return container.New(layoutCella{}, l, container.NewHBox(freccia, pc))
		},
		t.aggiornaCella,
	)
	t.tabella.ShowHeaderRow = true
	t.tabella.CreateHeader = func() fyne.CanvasObject {
		b := widget.NewButton("Indirizzo MAC", nil)
		b.Alignment = widget.ButtonAlignLeading
		b.Importance = widget.LowImportance
		return b
	}
	t.tabella.UpdateHeader = func(id widget.TableCellID, o fyne.CanvasObject) {
		b := o.(*widget.Button)
		b.SetText(colonneDiscovery[id.Col].titolo)
		b.SetIcon(nil)
		if id.Col == t.colonna {
			if t.crescente {
				b.SetIcon(theme.MenuDropUpIcon())
			} else {
				b.SetIcon(theme.MenuDropDownIcon())
			}
		}
		col := id.Col
		b.OnTapped = func() { t.ordina(col) }
	}
	for i, c := range colonneDiscovery {
		t.tabella.SetColumnWidth(i, c.larghezza)
	}
	t.tabella.OnSelected = func(id widget.TableCellID) {
		t.tabella.UnselectAll()
		if id.Row < 0 || id.Row >= len(t.righe) {
			return
		}
		r := t.righe[id.Row]
		switch {
		case r.porte:
			apriPorte(r.d.IP.String())
		case r.servizio != nil:
			if u, err := url.Parse(r.servizio.URL); err == nil && r.servizio.URL != "" {
				a.OpenURL(u)
			}
		case len(r.d.Servizi) > 0:
			ip := r.d.IP.String()
			t.aperti[ip] = !t.aperti[ip]
			t.ricostruisci()
		default:
			apriPorte(r.d.IP.String())
		}
	}
	return t
}

// imposta mostra i dispositivi trovati (nil svuota la tabella).
func (t *tabellaDiscovery) imposta(d []discovery.Dispositivo) {
	t.disp = d
	t.aperti = map[string]bool{}
	t.ordinaDispositivi()
	t.ricostruisci()
}

// ordina cambia la colonna di ordinamento; un secondo clic inverte l'ordine.
func (t *tabellaDiscovery) ordina(col int) {
	if t.colonna == col {
		t.crescente = !t.crescente
	} else {
		t.colonna, t.crescente = col, true
	}
	t.ordinaDispositivi()
	t.ricostruisci()
}

func (t *tabellaDiscovery) ordinaDispositivi() {
	numero := func(d discovery.Dispositivo) uint32 { return binary.BigEndian.Uint32(d.IP.To4()) }
	chiave := func(d discovery.Dispositivo) string {
		switch t.colonna {
		case 0:
			return testoStato(d)
		case 1:
			return strings.ToLower(d.Nome)
		case 3:
			return strings.ToLower(d.Produttore)
		case 4:
			return d.MAC.String()
		}
		return ""
	}
	sort.SliceStable(t.disp, func(i, j int) bool {
		a, b := t.disp[i], t.disp[j]
		if t.colonna != 2 {
			ka, kb := chiave(a), chiave(b)
			if ka != kb {
				// I valori mancanti vanno sempre in fondo.
				if ka == "" || kb == "" {
					return kb == ""
				}
				return (ka < kb) == t.crescente
			}
			return numero(a) < numero(b)
		}
		return (numero(a) < numero(b)) == t.crescente
	})
}

func (t *tabellaDiscovery) ricostruisci() {
	t.righe = t.righe[:0]
	for i := range t.disp {
		d := &t.disp[i]
		t.righe = append(t.righe, rigaDiscovery{d: d})
		if !t.aperti[d.IP.String()] {
			continue
		}
		for k := range d.Servizi {
			t.righe = append(t.righe, rigaDiscovery{d: d, servizio: &d.Servizi[k]})
		}
		t.righe = append(t.righe, rigaDiscovery{d: d, porte: true})
	}
	t.tabella.Refresh()
}

func testoStato(d discovery.Dispositivo) string {
	if d.Questo {
		return "Questo PC"
	}
	return "Online"
}

func (t *tabellaDiscovery) aggiornaCella(id widget.TableCellID, o fyne.CanvasObject) {
	c := o.(*fyne.Container)
	l := c.Objects[0].(*widget.Label)
	icone := c.Objects[1].(*fyne.Container)
	freccia, pc := icone.Objects[0].(*widget.Icon), icone.Objects[1].(*widget.Icon)
	l.Importance = widget.MediumImportance
	l.TextStyle = fyne.TextStyle{}
	icone.Hide()
	defer c.Refresh() // ridispone icone e testo
	if id.Row >= len(t.righe) {
		l.SetText("")
		return
	}
	r := t.righe[id.Row]
	d := r.d

	if r.servizio != nil || r.porte {
		testo := ""
		switch {
		case id.Col == 1 && r.porte:
			testo = "Controlla tutte le porte…"
			l.Importance = widget.HighImportance
		case id.Col == 1:
			testo = r.servizio.Nome
		case id.Col == 2 && r.servizio != nil:
			testo = "porta " + strconv.Itoa(r.servizio.Porta)
		case id.Col == 3 && r.servizio != nil && r.servizio.URL != "":
			testo = "Apri: " + r.servizio.URL
			l.Importance = widget.HighImportance
		}
		l.SetText(testo)
		return
	}

	switch id.Col {
	case 0:
		icone.Show()
		if len(d.Servizi) > 0 {
			if t.aperti[d.IP.String()] {
				freccia.SetResource(theme.MenuDropDownIcon())
			} else {
				freccia.SetResource(theme.MenuExpandIcon())
			}
		} else {
			freccia.SetResource(nil) // spazio vuoto, per allineare le icone
		}
		if d.Questo {
			pc.SetResource(theme.HomeIcon())
		} else {
			pc.SetResource(theme.ComputerIcon())
		}
		l.SetText(testoStato(*d))
	case 1:
		l.SetText(valore(d.Nome, d.IP.String()))
		l.TextStyle = fyne.TextStyle{Bold: d.Questo}
	case 2:
		l.SetText(d.IP.String())
	case 3:
		switch {
		case d.Produttore != "":
			l.SetText(d.Produttore)
		case oui.Casuale(d.MAC):
			l.SetText("MAC privato (casuale)")
			l.Importance = widget.LowImportance
		default:
			l.SetText("")
		}
	case 4:
		if d.MAC == nil {
			l.SetText("")
		} else {
			l.SetText(strings.ToUpper(d.MAC.String()))
		}
	}
	l.Refresh()
}

// layoutCella mette le icone (se visibili) a sinistra e il testo nello
// spazio che resta; senza icone il testo occupa tutta la cella.
type layoutCella struct{}

func (layoutCella) Layout(o []fyne.CanvasObject, size fyne.Size) {
	testo, icone := o[0], o[1]
	x := float32(0)
	if icone.Visible() {
		w := icone.MinSize().Width
		icone.Move(fyne.NewPos(0, (size.Height-icone.MinSize().Height)/2))
		icone.Resize(fyne.NewSize(w, icone.MinSize().Height))
		x = w
	}
	testo.Move(fyne.NewPos(x, 0))
	testo.Resize(fyne.NewSize(size.Width-x, size.Height))
}

func (layoutCella) MinSize(o []fyne.CanvasObject) fyne.Size {
	m := o[0].MinSize()
	if o[1].Visible() {
		i := o[1].MinSize()
		m = fyne.NewSize(m.Width+i.Width, max(m.Height, i.Height))
	}
	return m
}
