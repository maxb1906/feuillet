// Commande gendb régénère les bases embarquées (compressées, datées) à
// partir des sources publiques. Usage :
//
//	go run ./tools/gendb oui     <oui.txt IEEE>
//	go run ./tools/gendb usbids  <usb.ids>
//	go run ./tools/gendb trust   casse/feuillet/internal/trust/data/eu-tl.json.gz
//
// Les fichiers produits sont versionnés dans le dépôt ; la date de la base
// est inscrite en première ligne (« # date: AAAA-MM-JJ »).
package main

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: gendb oui|usbids <source>")
		os.Exit(4)
	}
	var err error
	switch os.Args[1] {
	case "oui":
		err = genOUI(os.Args[2], "shared/discovery/data/oui.txt.gz")
	case "usbids":
		err = genUSBIDs(os.Args[2], "casse/trame/internal/usbids/data/usb.ids.gz")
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

func writeGz(path string, header string, lines []string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	zw.ModTime = time.Time{} // reproductible
	fmt.Fprintf(zw, "%s\n", header)
	for _, l := range lines {
		fmt.Fprintln(zw, l)
	}
	return zw.Close()
}

var ouiRe = regexp.MustCompile(`^([0-9A-F]{6})\s+\(base 16\)\s+(.+)$`)

func genOUI(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	seen := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if m := ouiRe.FindStringSubmatch(strings.TrimSpace(sc.Text())); m != nil {
			seen[m[1]] = strings.TrimSpace(m[2])
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]string, len(keys))
	for i, k := range keys {
		lines[i] = k + "\t" + seen[k]
	}
	fmt.Printf("OUI : %d entrées\n", len(lines))
	return writeGz(dst, "# date: "+time.Now().UTC().Format("2006-01-02")+" source: IEEE MA-L oui.txt", lines)
}

func genUSBIDs(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	// usb.ids est conservé tel quel (format documenté), sans les commentaires.
	var lines []string
	version := ""
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "# Version:") || strings.HasPrefix(l, "# Date:") {
			version += strings.TrimSpace(strings.TrimPrefix(l, "#")) + " "
		}
		if strings.HasPrefix(l, "#") || strings.TrimSpace(l) == "" {
			continue
		}
		lines = append(lines, strings.TrimRight(l, "\r "))
	}
	fmt.Printf("usb.ids : %d lignes (%s)\n", len(lines), version)
	return writeGz(dst, "# "+strings.TrimSpace(version)+" licence: BSD-3-Clause (double licence GPL-2.0-or-later / BSD-3-Clause, branche BSD retenue)", lines)
}
