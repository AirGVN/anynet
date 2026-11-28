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

// istanzaEsistente prova a svegliare un Anynet già aperto. Restituisce
// true se c'era (e allora questo processo deve uscire).
func istanzaEsistente() bool {
	conn, err := net.DialTimeout("tcp", indirizzoIstanza, 500*time.Millisecond)
	if err != nil {
		return false
	}
	defer conn.Close()
	permettiPrimoPiano() // lascia che l'altra istanza si porti davanti
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte("anynet-mostra\n")); err != nil {
		return false
	}
	risposta, err := bufio.NewReader(conn).ReadString('\n')
	return err == nil && risposta == "anynet-ok\n"
}

// ascoltaIstanze occupa la porta e, a ogni nuovo avvio, chiama mostra.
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
				if err != nil || msg != "anynet-mostra\n" {
					return
				}
				c.Write([]byte("anynet-ok\n"))
				esegui(mostra)
			}(conn)
		}
	}()
}
