// Package oui trova il produttore di una scheda di rete dal suo indirizzo
// MAC, con il registro IEEE incorporato nel programma (nessun accesso a
// Internet). Il database si rigenera con ./genera dal pacchetto npm
// "oui-data" (licenza in LICENSE-oui-data), che riprende il registro IEEE.
package oui

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/hex"
	"net"
	"strings"
	"sync"
)

//go:embed oui.txt.gz
var dati []byte

var (
	carica sync.Once
	nomi   map[string]string // prefisso esadecimale (6, 7 o 9 cifre) → nome
)

func leggi() {
	nomi = make(map[string]string, 60000)
	z, err := gzip.NewReader(bytes.NewReader(dati))
	if err != nil {
		return
	}
	s := bufio.NewScanner(z)
	for s.Scan() {
		if k, v, ok := strings.Cut(s.Text(), "\t"); ok {
			nomi[k] = v
		}
	}
}

// Produttore restituisce il nome del produttore della scheda, o "" se il
// MAC non è registrato. I blocchi più piccoli (MA-S, MA-M) hanno la
// precedenza su quello grande (MA-L) che li contiene.
func Produttore(mac net.HardwareAddr) string {
	if len(mac) < 6 {
		return ""
	}
	carica.Do(leggi)
	h := strings.ToUpper(hex.EncodeToString(mac))
	for _, n := range []int{9, 7, 6} {
		if v, ok := nomi[h[:n]]; ok {
			return v
		}
	}
	return ""
}

// Casuale dice se il MAC è "amministrato localmente": di solito è un
// indirizzo privato casuale di telefoni e PC recenti, che non ha produttore.
func Casuale(mac net.HardwareAddr) bool {
	return len(mac) > 0 && mac[0]&0x02 != 0
}
