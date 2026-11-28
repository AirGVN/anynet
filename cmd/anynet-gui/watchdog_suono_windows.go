package main

import "syscall"

var messageBeep = syscall.NewLazyDLL("user32.dll").NewProc("MessageBeep")

// suonoAllarme riproduce il suono di errore di Windows.
func suonoAllarme() {
	const mbIconHand = 0x10
	messageBeep.Call(mbIconHand)
}
