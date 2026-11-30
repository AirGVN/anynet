package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Scelte del tema, nell'ordine in cui compaiono nel selettore.
const (
	temaSistema = "Segui Windows"
	temaScuro   = "Scuro"
	temaChiaro  = "Chiaro"
	chiaveTema  = "aspetto.tema"
)

var sceltaTemi = []string{temaSistema, temaScuro, temaChiaro}

// temaAnynet è il tema di Fyne con più contrasto: pulsanti, campi e
// intestazioni si staccano chiaramente dallo sfondo, i campi hanno un
// bordo ben visibile e il passaggio del mouse si nota. variante forza
// chiaro o scuro; se è nil segue l'impostazione di Windows.
type temaAnynet struct {
	variante *fyne.ThemeVariant
}

func nuovoTema(scelta string) *temaAnynet {
	var v fyne.ThemeVariant
	switch scelta {
	case temaScuro:
		v = theme.VariantDark
	case temaChiaro:
		v = theme.VariantLight
	default:
		return &temaAnynet{}
	}
	return &temaAnynet{variante: &v}
}

func rgb(c uint32, a uint8) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: a}
}

var coloriScuri = map[fyne.ThemeColorName]color.Color{
	theme.ColorNameBackground:          rgb(0x1c1d21, 0xff),
	theme.ColorNameForeground:          rgb(0xf3f4f6, 0xff),
	theme.ColorNameButton:              rgb(0x3b3f48, 0xff),
	theme.ColorNameDisabledButton:      rgb(0x2a2c31, 0xff),
	theme.ColorNameDisabled:            rgb(0x70757f, 0xff),
	theme.ColorNameHeaderBackground:    rgb(0x2c2f36, 0xff),
	theme.ColorNameHover:               rgb(0xffffff, 0x26),
	theme.ColorNamePressed:             rgb(0xffffff, 0x40),
	theme.ColorNameInputBackground:     rgb(0x111215, 0xff),
	theme.ColorNameInputBorder:         rgb(0x80868f, 0xff),
	theme.ColorNameMenuBackground:      rgb(0x2c2f36, 0xff),
	theme.ColorNameOverlayBackground:   rgb(0x25272c, 0xff),
	theme.ColorNamePlaceHolder:         rgb(0x9ca1aa, 0xff),
	theme.ColorNameScrollBar:           rgb(0xb0b5bd, 0x99),
	theme.ColorNameScrollBarBackground: rgb(0x000000, 0x33),
	theme.ColorNameSeparator:           rgb(0x454852, 0xff),
	theme.ColorNameShadow:              rgb(0x000000, 0x80),
}

var coloriChiari = map[fyne.ThemeColorName]color.Color{
	theme.ColorNameBackground:          rgb(0xf2f3f5, 0xff),
	theme.ColorNameForeground:          rgb(0x15171a, 0xff),
	theme.ColorNameButton:              rgb(0xbcc3cd, 0xff),
	theme.ColorNameDisabledButton:      rgb(0xe5e7eb, 0xff),
	theme.ColorNameDisabled:            rgb(0x9aa0a8, 0xff),
	theme.ColorNameHeaderBackground:    rgb(0xe0e3e8, 0xff),
	theme.ColorNameHover:               rgb(0x000000, 0x1f),
	theme.ColorNamePressed:             rgb(0x000000, 0x38),
	theme.ColorNameInputBackground:     rgb(0xffffff, 0xff),
	theme.ColorNameInputBorder:         rgb(0x7b828d, 0xff),
	theme.ColorNameMenuBackground:      rgb(0xffffff, 0xff),
	theme.ColorNameOverlayBackground:   rgb(0xffffff, 0xff),
	theme.ColorNamePlaceHolder:         rgb(0x5f6672, 0xff),
	theme.ColorNameScrollBar:           rgb(0x000000, 0x66),
	theme.ColorNameScrollBarBackground: rgb(0x000000, 0x14),
	theme.ColorNameSeparator:           rgb(0xbfc5ce, 0xff),
	theme.ColorNameShadow:              rgb(0x000000, 0x40),
}

func (t *temaAnynet) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if t.variante != nil {
		v = *t.variante
	}
	colori := coloriScuri
	if v == theme.VariantLight {
		colori = coloriChiari
		// Il blu predefinito è troppo chiaro su sfondo bianco.
		if n == theme.ColorNamePrimary || n == theme.ColorNameHyperlink {
			return rgb(0x1f6fd1, 0xff)
		}
	}
	if c, ok := colori[n]; ok {
		return c
	}
	return theme.DefaultTheme().Color(n, v)
}

// Le frecce che aprono menu, elenchi e sezioni sono colorate come i
// pulsanti principali, così si capisce subito che si possono cliccare.
var iconeEvidenziate = map[fyne.ThemeIconName]bool{
	theme.IconNameArrowDropDown: true,
	theme.IconNameArrowDropUp:   true,
	theme.IconNameMenuExpand:    true,
}

func (t *temaAnynet) Icon(n fyne.ThemeIconName) fyne.Resource {
	ic := theme.DefaultTheme().Icon(n)
	if iconeEvidenziate[n] {
		return theme.NewPrimaryThemedResource(ic)
	}
	return ic
}

func (t *temaAnynet) Font(s fyne.TextStyle) fyne.Resource { return theme.DefaultTheme().Font(s) }

func (t *temaAnynet) Size(n fyne.ThemeSizeName) float32 {
	switch n {
	case theme.SizeNameInputBorder:
		return 2 // bordo dei campi più spesso: si vede dove scrivere
	case theme.SizeNameSelectionRadius, theme.SizeNameInputRadius:
		return 5
	}
	return theme.DefaultTheme().Size(n)
}

// applicaTema imposta il tema salvato nelle preferenze.
func applicaTema(a fyne.App) {
	a.Settings().SetTheme(nuovoTema(a.Preferences().StringWithFallback(chiaveTema, temaSistema)))
}

// selettoreTema è il menu "Tema" in basso: la scelta vale subito e
// resta salvata per i prossimi avvii.
func selettoreTema(a fyne.App) fyne.CanvasObject {
	s := nuovoMenu(sceltaTemi, nil)
	s.SetSelected(a.Preferences().StringWithFallback(chiaveTema, temaSistema))
	s.OnChanged = func(scelta string) {
		a.Preferences().SetString(chiaveTema, scelta)
		applicaTema(a)
	}
	return container.NewHBox(widget.NewLabel("Tema:"), s)
}

// menuTendina è un widget.Select con il bordo dei campi: senza, un menu a
// tendina sembra solo testo.
type menuTendina struct {
	widget.Select
}

func nuovoMenu(opzioni []string, cambiato func(string)) *menuTendina {
	m := &menuTendina{}
	m.Options = opzioni
	m.OnChanged = cambiato
	m.ExtendBaseWidget(m)
	return m
}

func (m *menuTendina) CreateRenderer() fyne.WidgetRenderer {
	bordo := canvas.NewRectangle(color.Transparent)
	r := &rendererMenu{WidgetRenderer: m.Select.CreateRenderer(), bordo: bordo, m: m}
	r.aggiornaBordo()
	return r
}

type rendererMenu struct {
	fyne.WidgetRenderer
	bordo *canvas.Rectangle
	m     *menuTendina
}

func (r *rendererMenu) Layout(s fyne.Size) {
	r.WidgetRenderer.Layout(s)
	r.bordo.Resize(s)
}

func (r *rendererMenu) Objects() []fyne.CanvasObject {
	return append(r.WidgetRenderer.Objects(), r.bordo)
}

func (r *rendererMenu) Refresh() {
	r.WidgetRenderer.Refresh()
	r.aggiornaBordo()
}

func (r *rendererMenu) aggiornaBordo() {
	th := r.m.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()
	r.bordo.StrokeColor = th.Color(theme.ColorNameInputBorder, v)
	r.bordo.StrokeWidth = th.Size(theme.SizeNameInputBorder)
	r.bordo.CornerRadius = th.Size(theme.SizeNameInputRadius)
	r.bordo.Refresh()
}
