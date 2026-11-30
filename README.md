# Anynet

**Anynet** è un tool di diagnostica di rete completo ma estremamente semplificato: pensato come un "nmap per tutti", offre le funzioni essenziali per capire cosa succede su una rete senza dover imparare decine di opzioni.

## Obiettivo

Rendere la diagnostica di rete accessibile: pochi comandi chiari, output leggibile, impostazioni predefinite sensate.

## Funzionalità previste

- **Scoperta host**: individuare i dispositivi attivi in una rete o in un intervallo di indirizzi
- **Scansione porte**: verificare quali porte TCP/UDP sono aperte su un host
- **Identificazione servizi**: riconoscere i servizi più comuni in ascolto sulle porte aperte
- **Ping e latenza**: misurare raggiungibilità e tempi di risposta
- **Traceroute**: mostrare il percorso dei pacchetti verso una destinazione
- **Risoluzione DNS**: interrogare record DNS di base
- **Report**: esportare i risultati in formato leggibile (testo, JSON)

## Principi

1. **Semplicità prima di tutto**: un comando per ogni operazione comune
2. **Output chiaro**: risultati comprensibili anche a chi non è esperto
3. **Uso responsabile**: da usare solo su reti e sistemi di cui si ha l'autorizzazione

## Versione con finestra (consigliata)

Su Windows basta fare doppio clic su **Anynet.exe**: si apre una finestra con un campo per l'indirizzo, la scelta delle porte e il pulsante **Scansiona**. I risultati compaiono in una tabella con una breve spiegazione di ogni servizio.

### Speed check

La scheda **Speed check** misura download, upload, latenza, jitter e pacchetti persi.

- **Internet (WAN)**: la velocità si misura con il server pubblico di Cloudflare (`speed.cloudflare.com`), i pacchetti persi con dei ping verso `1.1.1.1`.
- **Rete locale (LAN)**: senza un secondo PC Anynet misura i pacchetti persi e la latenza verso il router e mostra la velocità *negoziata* dalla scheda di rete (il massimo teorico, non la velocità reale). Per misurare la banda reale avvia Anynet anche su un altro PC della rete, premi **Ricevi test da un altro PC** e scrivi il suo indirizzo nel primo PC. Il test usa la porta TCP 47123 (modificabile dall'ingranaggio); la prima volta Windows chiede di consentirla nel firewall.

### IP Watchdog

La scheda **IP Watchdog** sorveglia una lista di dispositivi (IP o nomi) e avvisa quando uno smette di rispondere per alcuni controlli di fila, e (se attivo nell'ingranaggio) di nuovo quando torna. Si possono aggiungere interi intervalli (`192.168.1.20-30`, `10.0.0.1-10.0.1.254`, `192.168.1.0/24`, fino a 1024 indirizzi) oppure importare un file `.txt` o `.csv` con un indirizzo o intervallo per riga e il nome facoltativo nella colonna successiva. Gli avvisi si scelgono con il pulsante **Avvisi…** e si possono attivare insieme: notifica di Windows, suono, finestra in primo piano, email (SMTP), chiamata HTTP (centrali d'allarme, PLC, domotica, con `{ip}`, `{nome}`, `{messaggio}`), Telegram, notifica push sul telefono con [ntfy](https://ntfy.sh) e chat con webhook (Discord, Slack, Teams). Ogni canale ha un pulsante di prova. Con la sorveglianza attiva, chiudere la finestra la nasconde vicino all'orologio invece di fermarla.

Per compilarla da Linux per Windows (serve `gcc-mingw-w64-x86-64`):

```sh
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc \
  go build -trimpath -ldflags "-H windowsgui -w" -o dist/Anynet.exe ./cmd/anynet-gui
```

Icona, manifest e informazioni di versione di Windows sono in `cmd/anynet-gui/winres/`; dopo averli modificati rigenera i file `.syso` con `go-winres make --arch amd64,arm64,386` dentro `cmd/anynet-gui`. La tabella dei simboli non viene rimossa (niente `-s`) perché gli eseguibili Go "spogliati" fanno scattare più spesso i falsi positivi degli antivirus.

## Riga di comando

Serve [Go](https://go.dev/dl/) 1.24 o successivo.

```sh
go build -o anynet ./cmd/anynet
```

## Uso

```sh
anynet scan 192.168.1.1                 # porte più comuni
anynet scan 192.168.1.1 -p 22,80,8000-8100
anynet version
```

## Stato

🚧 Progetto in fase iniziale. Disponibile: `scan` (porte TCP). In arrivo: `discover`, `ping`, `trace`, `dns`.

## Aggiornamenti automatici

Anynet controlla da solo, all'avvio e poi ogni 6 ore, se su [GitHub Releases](https://github.com/AirGVN/anynet/releases) c'è una versione più nuova. Se c'è mostra un popup **Aggiornamento disponibile**: con **Aggiorna ora** scarica il nuovo `Anynet.exe`, ne verifica l'impronta SHA-256, prende il posto di quello in uso e riavvia Anynet. Nella cartella resta sempre un solo `Anynet.exe`. In basso a destra ci sono la versione in uso e il pulsante **Cerca aggiornamenti**.

Per pubblicare una nuova versione basta creare un tag: il workflow `.github/workflows/release.yml` compila `Anynet.exe` e crea la release.

```sh
git tag v0.4.0 && git push origin v0.4.0
```

Le build locali senza versione (`dev`) non cercano aggiornamenti da sole; per incorporare una versione: `-ldflags "-X main.versione=v0.4.0"`.

## Licenza

[PolyForm Noncommercial 1.0.0](LICENSE): puoi usare, studiare e modificare Anynet liberamente per scopi non commerciali, ma non venderlo né usarlo a fini commerciali (nemmeno nelle versioni modificate), e devi sempre mantenere la licenza e la riga `Required Notice` con il credito all'autore.
