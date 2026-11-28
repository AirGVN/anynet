// Anynet: diagnostica di rete semplificata.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/AirGVN/anynet/internal/scan"
)

const versione = "0.1.0-dev"

const uso = `Anynet - diagnostica di rete semplificata

Uso:
  anynet scan <host> [-p porte] [-t timeout]   Scansione porte TCP
  anynet version                               Mostra la versione

In arrivo: discover, ping, trace, dns

Usa Anynet solo su reti e sistemi per cui hai l'autorizzazione.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(uso)
		os.Exit(2)
	}
	switch os.Args[1] {
	case "scan":
		os.Exit(cmdScan(os.Args[2:]))
	case "version", "--version", "-v":
		fmt.Println("anynet", versione)
	case "help", "--help", "-h":
		fmt.Print(uso)
	case "discover", "ping", "trace", "dns":
		fmt.Fprintf(os.Stderr, "il comando %q non è ancora implementato\n", os.Args[1])
		os.Exit(1)
	default:
		fmt.Fprintf(os.Stderr, "comando sconosciuto: %q\n\n%s", os.Args[1], uso)
		os.Exit(2)
	}
}

func cmdScan(args []string) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	porte := fs.String("p", "21,22,23,25,53,80,110,143,443,445,3306,3389,5432,6379,8080", "porte da scansionare (es. 22,80,8000-8100)")
	timeout := fs.Duration("t", 0, "timeout per porta (0 = stimato automaticamente)")
	paralleli := fs.Int("c", 1000, "connessioni in parallelo")

	// Permette sia "scan host -p 80" sia "scan -p 80 host".
	var host string
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		host, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if host == "" && fs.NArg() > 0 {
		host = fs.Arg(0)
	}
	if host == "" {
		fmt.Fprintln(os.Stderr, "specifica un host, es: anynet scan 192.168.1.1")
		return 2
	}
	lista, err := scan.ParsePorte(*porte)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}

	if *timeout <= 0 {
		*timeout = scan.StimaTimeout(host, 800*time.Millisecond)
	}

	inizio := time.Now()
	aperte := 0
	fmt.Printf("Scansione di %s (%d porte)\n\n", host, len(lista))
	fmt.Printf("%-8s %-8s %s\n", "PORTA", "STATO", "SERVIZIO")
	for _, r := range scan.TCP(host, lista, *timeout, *paralleli) {
		if r.Aperta {
			aperte++
			fmt.Printf("%-8d %-8s %s\n", r.Porta, "aperta", r.Servizio)
		}
	}
	if aperte == 0 {
		fmt.Println("(nessuna porta aperta)")
	}
	fmt.Printf("\n%d aperte su %d, in %s\n", aperte, len(lista), time.Since(inizio).Round(time.Millisecond))
	return 0
}
