package main

import (
	"syscall"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	procShowWindow               = user32.NewProc("ShowWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	procIsIconic                 = user32.NewProc("IsIconic")
)

const (
	swRestore = 9
	asfwAny   = ^uintptr(0) // ASFW_ANY (-1)
)

// riporta mostra la finestra, la ripristina se era ridotta a icona e la
// porta in primo piano.
func riporta(w fyne.Window) {
	w.Show()
	if nw, ok := w.(driver.NativeWindow); ok {
		nw.RunNative(func(ctx any) {
			if c, ok := ctx.(driver.WindowsWindowContext); ok && c.HWND != 0 {
				if r, _, _ := procIsIconic.Call(c.HWND); r != 0 {
					procShowWindow.Call(c.HWND, swRestore)
				}
				procSetForegroundWindow.Call(c.HWND)
			}
		})
	}
	w.RequestFocus()
}

func permettiPrimoPiano() { procAllowSetForegroundWindow.Call(asfwAny) }
