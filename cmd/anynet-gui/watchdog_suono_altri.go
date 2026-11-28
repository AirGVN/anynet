//go:build !windows

package main

import "os"

// suonoAllarme emette il segnale acustico del terminale, se c'è.
func suonoAllarme() { os.Stderr.WriteString("\a") }
