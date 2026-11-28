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

## Installazione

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

## Licenza

Da definire (vedi [LICENSE](LICENSE)).
