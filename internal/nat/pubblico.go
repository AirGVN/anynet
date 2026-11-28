package nat

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Servizi che rispondono con il solo indirizzo IP in chiaro.
var serviziIP = []string{
	"https://api64.ipify.org",
	"https://icanhazip.com",
	"https://ifconfig.me/ip",
	"https://checkip.amazonaws.com",
}

// IPPubblico chiede a un servizio esterno con quale indirizzo ci vede.
// rete è "tcp4" per l'IPv4 o "tcp6" per l'IPv6.
func IPPubblico(ctx context.Context, rete string) (net.IP, error) {
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, rete, addr)
		},
		TLSHandshakeTimeout: 4 * time.Second,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 6 * time.Second}

	errUltimo := errors.New("nessun servizio ha risposto")
	for _, url := range serviziIP {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "anynet")
		resp, err := client.Do(req)
		if err != nil {
			errUltimo = err
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}
		corpo, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		resp.Body.Close()
		ip := net.ParseIP(strings.TrimSpace(string(corpo)))
		if resp.StatusCode == http.StatusOK && ip != nil {
			if rete == "tcp4" {
				if ip4 := ip.To4(); ip4 != nil {
					return ip4, nil
				}
				continue
			}
			return ip, nil
		}
		errUltimo = errors.New("risposta non valida da " + url)
	}
	return nil, errUltimo
}
