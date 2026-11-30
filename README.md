# Anynet

**Anynet** è un programma di diagnostica di rete completo ma semplicissimo da usare: un "nmap per tutti" con una finestra chiara, impostazioni predefinite sensate e spiegazioni in italiano accanto a ogni risultato.

> Usa Anynet solo su reti e dispositivi per cui hai l'autorizzazione.

## Scaricare Anynet

1. Apri l'[ultima release](https://github.com/AirGVN/anynet/releases/latest).
2. Scarica **Anynet.exe** (Windows 10/11, 64 bit).
3. Fai doppio clic: non serve installare nulla.

Da quel momento Anynet si aggiorna da solo (vedi [Aggiornamenti automatici](#aggiornamenti-automatici)).

## Le schede

La finestra ha un menu a sinistra con una scheda per ogni strumento. Ogni scheda ha in alto una breve spiegazione e un **ingranaggio** con le impostazioni (tempi di attesa, numero di controlli in parallelo e così via), che vengono ricordate.

### Discovery

Trova tutti i dispositivi collegati alla rete. La rete del PC è già proposta nel menu (es. `192.168.1.0/24`); si può scriverne un'altra. I risultati sono in una tabella ordinabile cliccando sulle intestazioni:

| Colonna | Cosa mostra |
| --- | --- |
| **Stato** | se il dispositivo risponde |
| **Nome** | il nome del dispositivo, cercato con DNS, NetBIOS e Bonjour (mDNS) |
| **IP** | l'indirizzo IP |
| **Produttore** | la marca della scheda di rete, ricavata dal MAC con il database IEEE OUI incluso nel programma |
| **MAC** | l'indirizzo MAC |

Anynet cerca anche i **servizi** di ogni dispositivo (sito web, cartelle condivise, desktop remoto…): cliccando sul dispositivo si aprono sotto di lui, e cliccando su un servizio web lo si apre nel browser. Da un dispositivo si passa con un clic al **Port forwarding test** già impostato sul suo indirizzo.

### Port forwarding test

Controlla quali porte **TCP**, **UDP** o entrambe sono aperte su un dispositivo, scegliendo tra *Porte comuni (veloce)*, *Prime 1024 porte* e *Tutte le porte*. Ogni porta trovata ha il nome del servizio e una frase che spiega a cosa serve.

### NAT Checker

Mostra il tuo **IP pubblico** (IPv4 e IPv6), chiede al router il suo indirizzo WAN tramite **UPnP** e segue il percorso verso internet. Da questi dati capisce se sei dietro **CGNAT** del provider (in quel caso aprire le porte sul router non basta) o dietro un **doppio NAT** locale.

### Ping

Controlla se un dispositivo risponde e quanto velocemente. Su Windows usa le funzioni ICMP di sistema, quindi non servono permessi di amministratore.

### Speed check

Misura download, upload, latenza, jitter e pacchetti persi.

- **Internet (WAN)**: la velocità si misura con il server pubblico di Cloudflare (`speed.cloudflare.com`), i pacchetti persi con dei ping verso `1.1.1.1`.
- **Rete locale (LAN)**: senza un secondo PC Anynet misura i pacchetti persi e la latenza verso il router e mostra la velocità *negoziata* dalla scheda di rete (il massimo teorico, non la velocità reale). Per misurare la banda reale avvia Anynet anche su un altro PC della rete, premi **Ricevi test da un altro PC** e scrivi il suo indirizzo nel primo PC. Il test usa la porta TCP 47123 (modificabile dall'ingranaggio); la prima volta Windows chiede di consentirla nel firewall.

### IP Watchdog

Sorveglia una lista di dispositivi (IP o nomi) e avvisa quando uno smette di rispondere per alcuni controlli di fila e, se attivo nell'ingranaggio, di nuovo quando torna.

- Si possono aggiungere interi intervalli (`192.168.1.20-30`, `10.0.0.1-10.0.1.254`, `192.168.1.0/24`, fino a 1024 indirizzi) oppure importare un file `.txt` o `.csv` con un indirizzo o intervallo per riga e il nome facoltativo nella colonna successiva.
- Gli avvisi si scelgono con il pulsante **Avvisi…** e si possono attivare insieme: notifica di Windows, suono, finestra in primo piano, email (SMTP), chiamata HTTP (centrali d'allarme, PLC, domotica, con `{ip}`, `{nome}`, `{messaggio}`), Telegram, notifica push sul telefono con [ntfy](https://ntfy.sh) e chat con webhook (Discord, Slack, Teams). Ogni canale ha un pulsante di prova.
- Con la sorveglianza attiva, chiudere la finestra la nasconde vicino all'orologio invece di fermarla.

### Traceroute

Mostra il percorso dei pacchetti verso una destinazione, router dopo router, con indirizzo, nome e tempo di ogni passaggio. Su Windows non servono permessi di amministratore.

### DNS

Cerca i record DNS di un dominio (A, AAAA, MX, NS, TXT, CNAME o tutti insieme), anche usando un server DNS a scelta. Con un indirizzo IP trova il nome associato (ricerca inversa).

## Altre comodità

- **Tema**: in basso a destra si sceglie *Segui Windows* (predefinito), *Scuro* o *Chiaro*. Entrambi i temi sono ad alto contrasto.
- **Icona vicino all'orologio**: dal menu dell'icona si riapre Anynet, si cercano aggiornamenti o si esce.
- **Una sola istanza**: se Anynet è già aperto, un secondo doppio clic riporta in primo piano la finestra esistente invece di aprirne un'altra.

## Aggiornamenti automatici

Anynet controlla da solo, poco dopo l'avvio e poi ogni 6 ore, se su [GitHub Releases](https://github.com/AirGVN/anynet/releases) c'è una versione più nuova. Se c'è mostra un popup **Aggiornamento disponibile**: con **Aggiorna ora** scarica il nuovo `Anynet.exe`, ne verifica l'impronta SHA-256, prende il posto di quello in uso e riavvia Anynet. Nella cartella resta sempre un solo `Anynet.exe`. In basso a destra ci sono la versione in uso e il pulsante **Cerca aggiornamenti**.

## Pubblicare una nuova versione

Il workflow `.github/workflows/release.yml` compila `Anynet.exe` e lo allega alla release (circa 5 minuti). Le versioni hanno la forma `vX.Y.Z` e devono essere sempre crescenti, altrimenti l'aggiornamento automatico non le propone. Due modi equivalenti:

- **Dal sito**: *Releases → Draft a new release*, scrivi il nuovo tag (es. `v0.5.0`), scegli *Create new tag* su `main`, *Generate release notes* e *Publish release*.
- **Da terminale**:

  ```sh
  git tag v0.5.0 && git push origin v0.5.0
  ```

## Compilare da sorgente

Serve [Go](https://go.dev/dl/) 1.24 o successivo. Per compilare la versione con finestra per Windows da Linux serve anche `gcc-mingw-w64-x86-64`:

```sh
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc \
  go build -trimpath -ldflags "-H windowsgui -w -X main.versione=v0.5.0" \
  -o dist/Anynet.exe ./cmd/anynet-gui
```

- Senza `-X main.versione=…` la build è marcata `dev` e non cerca aggiornamenti da sola.
- Icona, manifest e informazioni di versione di Windows sono in `cmd/anynet-gui/winres/`; dopo averli modificati rigenera i file `.syso` con `go-winres make --arch amd64,arm64,386` dentro `cmd/anynet-gui`.
- La tabella dei simboli non viene rimossa (niente `-s`) perché gli eseguibili Go "spogliati" fanno scattare più spesso i falsi positivi degli antivirus.
- I test si lanciano con `go test ./...`.

### Riga di comando

Esiste anche una piccola versione a riga di comando, per ora limitata alla scansione delle porte TCP:

```sh
go build -o anynet ./cmd/anynet
anynet scan 192.168.1.1                 # porte più comuni
anynet scan 192.168.1.1 -p 22,80,8000-8100
anynet version
```

## Struttura del codice

| Cartella | Contenuto |
| --- | --- |
| `cmd/anynet-gui` | la finestra (Fyne): una scheda per file, tema, aggiornamenti, icona vicino all'orologio |
| `cmd/anynet` | la riga di comando |
| `internal/discovery`, `internal/oui` | ricerca dispositivi, nomi, MAC, servizi e database dei produttori |
| `internal/scan` | scansione porte TCP e UDP |
| `internal/nat` | IP pubblico, UPnP, traceroute e analisi CGNAT / doppio NAT |
| `internal/ping`, `internal/speed`, `internal/watchdog` | ping, speed check e IP Watchdog |
| `internal/aggiorna` | aggiornamento automatico da GitHub Releases |

## Licenza

[PolyForm Noncommercial 1.0.0](LICENSE): puoi usare, studiare e modificare Anynet liberamente per scopi non commerciali, ma non venderlo né usarlo a fini commerciali (nemmeno nelle versioni modificate), e devi sempre mantenere la licenza e la riga `Required Notice` con il credito all'autore, Valerio ([AirGVN](https://github.com/AirGVN)).

Il database dei produttori incluso in `internal/oui` ha la propria licenza, in `internal/oui/LICENSE-oui-data`.
