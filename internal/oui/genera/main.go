// genera ricrea oui.txt.gz, il database dei produttori incorporato in
// Anynet, dal file index.json del pacchetto npm "oui-data" (registro IEEE
// MA-L, MA-M e MA-S):
//
//	curl -sO https://registry.npmjs.org/oui-data/-/oui-data-<versione>.tgz
//	tar xzf oui-data-*.tgz
//	go run ./internal/oui/genera package/index.json internal/oui/oui.txt.gz
package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "uso: genera index.json oui.txt.gz")
		os.Exit(2)
	}
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var voci map[string]string
	if err := json.Unmarshal(b, &voci); err != nil {
		panic(err)
	}
	chiavi := make([]string, 0, len(voci))
	for k := range voci {
		chiavi = append(chiavi, k)
	}
	sort.Strings(chiavi)
	f, err := os.Create(os.Args[2])
	if err != nil {
		panic(err)
	}
	z, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	for _, k := range chiavi {
		// Solo la prima riga (il nome), senza indirizzo.
		nome := strings.TrimSpace(strings.SplitN(voci[k], "\n", 2)[0])
		if nome == "" {
			continue
		}
		fmt.Fprintf(z, "%s\t%s\n", strings.ToUpper(k), nome)
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	if err := f.Close(); err != nil {
		panic(err)
	}
}
