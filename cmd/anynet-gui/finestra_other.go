//go:build !windows

package main

import "fyne.io/fyne/v2"

func riporta(w fyne.Window) {
	w.Show()
	w.RequestFocus()
}

func permettiPrimoPiano() {}
