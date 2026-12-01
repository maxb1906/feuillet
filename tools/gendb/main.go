// Commande gendb régénère les bases embarquées (compressées, datées) à
// partir des sources publiques. Usage :
//
//	go run ./tools/gendb trust   internal/trust/data/eu-tl.json.gz
//
// Les fichiers produits sont versionnés dans le dépôt ; la date de la base
// est inscrite en première ligne (« # date: AAAA-MM-JJ »).
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: gendb trust <source>")
		os.Exit(7)
	}
	var err error
	switch os.Args[1] {
	case "trust":
		err = genTrust(os.Args[2])
	default:
		err = fmt.Errorf("base inconnue : %s", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
