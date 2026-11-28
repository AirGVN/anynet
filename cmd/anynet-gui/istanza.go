package main

import (
	"bufio"
	"net"
	"time"

	"fyne.io/fyne/v2"
)

// indirizzoIstanza è la porta locale con cui le istanze di Anynet si
// riconoscono: la prima la occupa, le successive la usano per chiederle
// di mostrarsi e poi escono.
const indirizzoIstanza = "127.0.0.1:47913"

// istanzaAttiva dice se c'è già un Anynet aperto su questo PC.
func istanzaAttiva() bool { return chiedi("anynet-ping") }

// mostraIstanza chiede all'Anynet già aperto di tornare in primo piano.
func mostraIstanza() bool {
	permettiPrimoPiano() // lascia che l'altra istanza si porti davanti
	return chiedi("anynet-mostra")
}

func chiedi(comando string) bool {
	conn, err := net.DialTimeout("tcp", indirizzoIstanza, 500*time.Millisecond)
	if err != nil {
		return false
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte(comando + "\n")); err != nil {
		return false
	}
	risposta, err := bufio.NewReader(conn).ReadString('\n')
	return err == nil && risposta == "anynet-ok\n"
}

// ascoltaIstanze occupa la porta e chiama mostra quando un nuovo avvio
// chiede di riaprire questa istanza. Se un'altra istanza la occupa già
// (l'utente ha scelto di aprirne una nuova) questa resta senza ascolto.
// Se la porta non è disponibile Anynet funziona comunque, senza il
// controllo dell'istanza unica.
func ascoltaIstanze(mostra func()) { ascoltaIstanzeCon(mostra, fyne.Do) }

// ascoltaIstanzeCon è ascoltaIstanze con il modo di eseguire mostra
// sul thread grafico reso sostituibile (per i test).
func ascoltaIstanzeCon(mostra func(), esegui func(func())) {
	ln, err := net.Listen("tcp", indirizzoIstanza)
	if err != nil {
		return
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				c.SetDeadline(time.Now().Add(2 * time.Second))
				msg, err := bufio.NewReader(c).ReadString('\n')
				if err != nil || (msg != "anynet-mostra\n" && msg != "anynet-ping\n") {
					return
				}
				c.Write([]byte("anynet-ok\n"))
				if msg == "anynet-mostra\n" {
					esegui(mostra)
				}
			}(conn)
		}
	}()
}
