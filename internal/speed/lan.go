package speed

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PortaLAN è la porta TCP predefinita del ricevitore Anynet.
const PortaLAN = 47123

const (
	saluto      = "ANYNET-SPEED 1"
	maxSessione = 2 * time.Minute // un test non dura mai di più
)

// Ricevitore è il lato "server" del test di banda in LAN: va avviato su un
// secondo PC (anche lui con Anynet) e risponde ai test degli altri.
type Ricevitore struct {
	ln   net.Listener
	wg   sync.WaitGroup
	mu   sync.Mutex
	conn map[net.Conn]bool
}

// AvviaRicevitore mette questo PC in ascolto sulla porta indicata.
func AvviaRicevitore(porta int) (*Ricevitore, error) {
	ln, err := net.Listen("tcp4", ":"+strconv.Itoa(porta))
	if err != nil {
		return nil, fmt.Errorf("non riesco ad aprire la porta %d: %w", porta, err)
	}
	r := &Ricevitore{ln: ln, conn: map[net.Conn]bool{}}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			r.mu.Lock()
			r.conn[c] = true
			r.mu.Unlock()
			r.wg.Add(1)
			go func() {
				defer r.wg.Done()
				servi(c)
				r.mu.Lock()
				delete(r.conn, c)
				r.mu.Unlock()
			}()
		}
	}()
	return r, nil
}

// Porta restituisce la porta su cui il ricevitore è in ascolto.
func (r *Ricevitore) Porta() int { return r.ln.Addr().(*net.TCPAddr).Port }

// Chiudi ferma il ricevitore e chiude i test in corso.
func (r *Ricevitore) Chiudi() {
	r.ln.Close()
	r.mu.Lock()
	for c := range r.conn {
		c.Close()
	}
	r.mu.Unlock()
	r.wg.Wait()
}

func servi(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	riga, err := bufio.NewReaderSize(c, 64).ReadString('\n')
	if err != nil || !strings.HasPrefix(riga, saluto+" ") {
		return
	}
	c.SetDeadline(time.Now().Add(maxSessione))
	if _, err := io.WriteString(c, saluto+" OK\n"); err != nil {
		return
	}
	switch strings.TrimSpace(strings.TrimPrefix(riga, saluto+" ")) {
	case "SCARICA": // il client scarica: inviamo dati finché resta collegato
		buf := make([]byte, 128*1024)
		for {
			if _, err := c.Write(buf); err != nil {
				return
			}
		}
	case "CARICA": // il client carica: riceviamo e buttiamo via
		io.Copy(io.Discard, c)
	}
}

// collegaLAN apre una connessione al ricevitore e annuncia il comando.
func collegaLAN(ctx context.Context, indirizzo, comando string) (net.Conn, error) {
	d := net.Dialer{Timeout: 3 * time.Second}
	c, err := d.DialContext(ctx, "tcp4", indirizzo)
	if err != nil {
		return nil, errors.New("non riesco a collegarmi: sull'altro PC Anynet deve essere in \"Ricevi test\" e il firewall deve permetterlo")
	}
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(c, saluto+" "+comando+"\n"); err != nil {
		c.Close()
		return nil, err
	}
	risposta := make([]byte, len(saluto)+4)
	if _, err := io.ReadFull(c, risposta); err != nil || string(risposta) != saluto+" OK\n" {
		c.Close()
		return nil, errors.New("dall'altra parte non c'è un ricevitore Anynet")
	}
	c.SetDeadline(time.Time{})
	// Chiude la connessione quando il test finisce.
	go func() { <-ctx.Done(); c.Close() }()
	return c, nil
}

// DownloadLAN misura quanto velocemente questo PC riceve dati dal
// ricevitore Anynet all'indirizzo host:porta.
func DownloadLAN(ctx context.Context, indirizzo string, flussi int, durata time.Duration, av Avanzamento) (float64, error) {
	return misura(ctx, flussi, durata, func(ctx context.Context, conta func(int)) error {
		c, err := collegaLAN(ctx, indirizzo, "SCARICA")
		if err != nil {
			return err
		}
		defer c.Close()
		buf := make([]byte, 128*1024)
		for {
			n, err := c.Read(buf)
			conta(n)
			if err != nil {
				return nil
			}
		}
	}, av)
}

// UploadLAN misura quanto velocemente questo PC invia dati al ricevitore.
func UploadLAN(ctx context.Context, indirizzo string, flussi int, durata time.Duration, av Avanzamento) (float64, error) {
	return misura(ctx, flussi, durata, func(ctx context.Context, conta func(int)) error {
		c, err := collegaLAN(ctx, indirizzo, "CARICA")
		if err != nil {
			return err
		}
		defer c.Close()
		buf := make([]byte, 128*1024)
		for {
			n, err := c.Write(buf)
			conta(n)
			if err != nil {
				return nil
			}
		}
	}, av)
}
