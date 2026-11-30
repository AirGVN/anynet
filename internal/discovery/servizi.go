package discovery

import (
	"net"
	"strconv"
	"sync"
	"time"
)

// Servizio è una porta aperta trovata su un dispositivo.
type Servizio struct {
	Porta int
	Nome  string // es. "Sito web (HTTP)"
	URL   string // indirizzo da aprire nel browser, se ha senso
}

// serviziComuni sono le porte controllate su ogni dispositivo trovato:
// quelle che dicono cos'è (PC, stampante, telecamera…) e come raggiungerlo.
var serviziComuni = []struct {
	porta int
	nome  string
	url   string // schema, se si apre nel browser
}{
	{21, "File (FTP)", "ftp"},
	{22, "Terminale (SSH)", ""},
	{23, "Terminale (Telnet)", ""},
	{80, "Sito web (HTTP)", "http"},
	{443, "Sito web (HTTPS)", "https"},
	{445, "Cartelle condivise (SMB)", ""},
	{554, "Video (RTSP)", ""},
	{631, "Stampante (IPP)", ""},
	{1883, "Domotica (MQTT)", ""},
	{3389, "Desktop remoto (RDP)", ""},
	{5900, "Controllo remoto (VNC)", ""},
	{8000, "Sito web (HTTP 8000)", "http"},
	{8080, "Sito web (HTTP 8080)", "http"},
	{8443, "Sito web (HTTPS 8443)", "https"},
	{9100, "Stampante (RAW)", ""},
}

// servizi controlla le porte comuni in parallelo.
func servizi(ip net.IP, timeout time.Duration) []Servizio {
	aperte := make([]bool, len(serviziComuni))
	var wg sync.WaitGroup
	for i, s := range serviziComuni {
		wg.Add(1)
		go func(i, porta int) {
			defer wg.Done()
			c, err := net.DialTimeout("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(porta)), timeout)
			if err == nil {
				c.Close()
				aperte[i] = true
			}
		}(i, s.porta)
	}
	wg.Wait()
	var trovati []Servizio
	for i, s := range serviziComuni {
		if !aperte[i] {
			continue
		}
		sv := Servizio{Porta: s.porta, Nome: s.nome}
		if s.url != "" {
			sv.URL = s.url + "://" + ip.String()
			if s.porta != 80 && s.porta != 443 && s.porta != 21 {
				sv.URL += ":" + strconv.Itoa(s.porta)
			}
		}
		trovati = append(trovati, sv)
	}
	return trovati
}
