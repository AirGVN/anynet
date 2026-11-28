package speed

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestLAN(t *testing.T) {
	r, err := AvviaRicevitore(0)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Chiudi()
	ind := "127.0.0.1:" + strconv.Itoa(r.Porta())
	ctx := context.Background()
	for nome, f := range map[string]func(context.Context, string, int, time.Duration, Avanzamento) (float64, error){
		"download": DownloadLAN, "upload": UploadLAN,
	} {
		chiamate := 0
		v, err := f(ctx, ind, 2, time.Second, func(float64, float64) { chiamate++ })
		if err != nil || v <= 0 || chiamate == 0 {
			t.Errorf("%s: %v Mbit/s, err=%v, avanzamenti=%d", nome, v, err, chiamate)
		}
		t.Logf("%s su loopback: %.0f Mbit/s", nome, v)
	}
}

func TestLANSenzaRicevitore(t *testing.T) {
	ln, _ := net.Listen("tcp4", "127.0.0.1:0")
	ind := ln.Addr().String()
	ln.Close()
	if _, err := DownloadLAN(context.Background(), ind, 1, 500*time.Millisecond, nil); err == nil {
		t.Fatal("atteso un errore senza ricevitore")
	}
}

func TestHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			io.Copy(io.Discard, r.Body)
			return
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
		buf := make([]byte, 64*1024)
		for n > 0 {
			k := min(n, len(buf))
			if _, err := w.Write(buf[:k]); err != nil {
				return
			}
			n -= k
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	d, err := DownloadHTTP(ctx, srv.URL+"/?bytes=", 2, time.Second, nil)
	if err != nil || d <= 0 {
		t.Fatalf("download: %v %v", d, err)
	}
	u, err := UploadHTTP(ctx, srv.URL, 2, time.Second, nil)
	if err != nil || u <= 0 {
		t.Fatalf("upload: %v %v", u, err)
	}
	t.Logf("HTTP loopback: giù %.0f, su %.0f Mbit/s", d, u)
}

func TestPerditeLocalhost(t *testing.T) {
	p, err := MisuraPerdite(context.Background(), net.IPv4(127, 0, 0, 1), 3, 50*time.Millisecond, time.Second, nil)
	if err != nil || p.Inviati != 3 {
		t.Fatalf("%+v %v", p, err)
	}
	t.Logf("%+v", p)
}

func TestCollegamento(t *testing.T) {
	c, err := TrovaCollegamento()
	t.Logf("%+v %v", c, err)
}
