// Package speed misura banda (download/upload), latenza e pacchetti persi,
// sia verso internet (WAN) sia dentro la rete locale (LAN).
package speed

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Server pubblico usato per la misura verso internet (non serve account).
const (
	URLDownload = "https://speed.cloudflare.com/__down?bytes="
	URLUpload   = "https://speed.cloudflare.com/__up"
)

// Avanzamento riceve la velocità attuale in Mbit/s e la frazione di test
// completata (0..1). Può essere nil.
type Avanzamento func(mbps, frazione float64)

// flusso trasferisce dati finché ctx è attivo, chiamando conta(n) per ogni
// blocco di n byte trasferiti.
type flusso func(ctx context.Context, conta func(n int)) error

// misura esegue "flussi" copie di f in parallelo per la durata indicata e
// restituisce la velocità media in Mbit/s. Il primo 20% del tempo è
// considerato riscaldamento (TCP slow start) ed escluso dalla media.
func misura(ctx context.Context, flussi int, durata time.Duration, f flusso, av Avanzamento) (float64, error) {
	if flussi < 1 {
		flussi = 1
	}
	ctx, annulla := context.WithTimeout(ctx, durata)
	defer annulla()

	var totale atomic.Int64
	conta := func(n int) { totale.Add(int64(n)) }

	var wg sync.WaitGroup
	errs := make(chan error, flussi)
	for i := 0; i < flussi; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Se un flusso cade lo si riavvia finché c'è tempo.
			for ctx.Err() == nil {
				if err := f(ctx, conta); err != nil && ctx.Err() == nil {
					errs <- err
					return
				}
			}
		}()
	}

	inizio := time.Now()
	riscaldamento := durata / 5
	var byteInizio int64
	var tInizio time.Time
	precByte, precT := int64(0), inizio
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	fatti := make(chan struct{})
	go func() { wg.Wait(); close(fatti) }()

	var primoErr error
ciclo:
	for {
		select {
		case <-tick.C:
			ora, b := time.Now(), totale.Load()
			if tInizio.IsZero() && ora.Sub(inizio) >= riscaldamento {
				tInizio, byteInizio = ora, b
			}
			if av != nil {
				istante := mbit(b-precByte, ora.Sub(precT))
				av(istante, min(1, float64(ora.Sub(inizio))/float64(durata)))
			}
			precByte, precT = b, ora
		case err := <-errs:
			if primoErr == nil {
				primoErr = err
			}
		case <-fatti:
			break ciclo
		}
	}
	fine, b := time.Now(), totale.Load()
	if b == 0 {
		if primoErr == nil {
			primoErr = errors.New("nessun dato trasferito")
		}
		return 0, primoErr
	}
	if tInizio.IsZero() || fine.Sub(tInizio) < 200*time.Millisecond {
		tInizio, byteInizio = inizio, 0
	}
	return mbit(b-byteInizio, fine.Sub(tInizio)), nil
}

func mbit(byte int64, d time.Duration) float64 {
	if d <= 0 {
		return 0
	}
	return float64(byte) * 8 / d.Seconds() / 1e6
}

var clientHTTP = &http.Client{Transport: &http.Transport{
	Proxy:               http.ProxyFromEnvironment,
	DisableCompression:  true,
	ForceAttemptHTTP2:   false,
	MaxIdleConnsPerHost: 16,
}}

// DownloadHTTP misura la velocità di download scaricando ripetutamente
// blocchi da url+<byte> (es. URLDownload) con più connessioni in parallelo.
func DownloadHTTP(ctx context.Context, url string, flussi int, durata time.Duration, av Avanzamento) (float64, error) {
	const blocco = 50_000_000
	return misura(ctx, flussi, durata, func(ctx context.Context, conta func(int)) error {
		req, err := http.NewRequestWithContext(ctx, "GET", url+strconv.Itoa(blocco), nil)
		if err != nil {
			return err
		}
		resp, err := clientHTTP.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return errors.New("il server di prova ha risposto " + resp.Status)
		}
		buf := make([]byte, 64*1024)
		for {
			n, err := resp.Body.Read(buf)
			conta(n)
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
		}
	}, av)
}

// UploadHTTP misura la velocità di upload inviando blocchi con POST a url.
func UploadHTTP(ctx context.Context, url string, flussi int, durata time.Duration, av Avanzamento) (float64, error) {
	const blocco = 25_000_000
	return misura(ctx, flussi, durata, func(ctx context.Context, conta func(int)) error {
		corpo := &zeri{ctx: ctx, resto: blocco, conta: conta}
		req, err := http.NewRequestWithContext(ctx, "POST", url, corpo)
		if err != nil {
			return err
		}
		req.ContentLength = blocco
		req.Header.Set("Content-Type", "application/octet-stream")
		resp, err := clientHTTP.Do(req)
		if err != nil {
			return err
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			return errors.New("il server di prova ha risposto " + resp.Status)
		}
		return nil
	}, av)
}

// zeri è un io.Reader che produce "resto" byte a zero contando quelli letti.
type zeri struct {
	ctx   context.Context
	resto int
	conta func(int)
}

func (z *zeri) Read(p []byte) (int, error) {
	if z.ctx.Err() != nil {
		return 0, z.ctx.Err()
	}
	if z.resto <= 0 {
		return 0, io.EOF
	}
	n := min(len(p), z.resto, 64*1024)
	clear(p[:n])
	z.resto -= n
	z.conta(n)
	return n, nil
}
