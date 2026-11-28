package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"

	"fyne.io/fyne/v2"
)

// icona disegna l'icona di Anynet (tre nodi collegati su fondo blu), usata
// per la finestra, la barra delle applicazioni e l'area di notifica.
func icona() fyne.Resource {
	return fyne.NewStaticResource("anynet.png", disegnaIcona(64))
}

// disegnaIcona restituisce l'icona come PNG di lato n pixel.
func disegnaIcona(n int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	blu := color.NRGBA{0x1e, 0x6f, 0xd9, 0xff}
	bianco := color.NRGBA{0xff, 0xff, 0xff, 0xff}
	k := float64(n) / 64 // le misure sono pensate per 64 px
	nodi := [][2]float64{{32 * k, 16 * k}, {16 * k, 46 * k}, {48 * k, 46 * k}}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			if !dentroArrotondato(fx, fy, float64(n), 12*k) {
				continue
			}
			img.Set(x, y, blu)
			for i, a := range nodi {
				b := nodi[(i+1)%len(nodi)]
				if distanzaSegmento(fx, fy, a, b) < 2.5*k {
					img.Set(x, y, bianco)
				}
			}
			for _, c := range nodi {
				if math.Hypot(fx-c[0], fy-c[1]) < 7*k {
					img.Set(x, y, bianco)
				}
			}
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func dentroArrotondato(x, y float64, n, r float64) bool {
	cx := math.Max(r, math.Min(x, n-r))
	cy := math.Max(r, math.Min(y, n-r))
	return math.Hypot(x-cx, y-cy) <= r
}

func distanzaSegmento(x, y float64, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	t := ((x-a[0])*dx + (y-a[1])*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(x-(a[0]+t*dx), y-(a[1]+t*dy))
}
