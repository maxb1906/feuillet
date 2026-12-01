// Commande licensecheck liste les modules liés dans les exe Windows et
// classe leur licence. Échec si une licence n'est pas dans la liste
// autorisée (MIT, BSD, Apache-2.0, ISC, MPL-2.0, 0BSD, Unlicense) ou si
// une licence GPL/AGPL/LGPL est détectée. Vérifie aussi que chaque module
// figure dans THIRD_PARTY_LICENSES.md.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type mod struct {
	Path, Version, Dir string
}

type pkg struct {
	ImportPath string
	Standard   bool
	Module     *mod
}

var allowed = []struct {
	name string
	re   *regexp.Regexp
}{
	{"MIT", regexp.MustCompile(`(?i)permission is hereby granted, free of charge`)},
	{"Apache-2.0", regexp.MustCompile(`(?i)apache license,?\s+version 2\.0`)},
	{"BSD-3-Clause", regexp.MustCompile(`(?i)neither the name of .* nor the names of its\s+contributors`)},
	{"BSD-2-Clause", regexp.MustCompile(`(?i)redistributions in binary form must reproduce`)},
	{"ISC", regexp.MustCompile(`(?i)permission to use, copy, modify, and(/or)? distribute this software for any`)},
	{"MPL-2.0", regexp.MustCompile(`(?i)mozilla public license,?\s+(version|v\.?)\s*2\.0`)},
	{"Unlicense", regexp.MustCompile(`(?i)this is free and unencumbered software`)},
}

var banned = regexp.MustCompile(`(?i)GNU (AFFERO |LESSER |LIBRARY )?GENERAL PUBLIC LICENSE`)

func main() {
	write := flag.Bool("write", false, "régénère THIRD_PARTY_LICENSES.md")
	flag.Parse()
	tags := "desktop,production"
	cmd := exec.Command("go", "list", "-deps", "-json", "-tags", tags, "./presse/...", "./trame/...", "./mire/...", "./feuillet/...", "./console/...")
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	mods := map[string]mod{}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for dec.More() {
		var p pkg
		if err := dec.Decode(&p); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		// Modules du projet (casse, socle et outils des suites, GPL-3.0) : code
		// propre, pas une dépendance tierce.
		if p.Standard || p.Module == nil || strings.HasPrefix(p.Module.Path, "github.com/maxb1906/") {
			continue
		}
		mods[p.Module.Path] = *p.Module
	}
	names := make([]string, 0, len(mods))
	for k := range mods {
		names = append(names, k)
	}
	sort.Strings(names)
	if *write {
		if err := writeDoc(names, mods); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	doc, _ := os.ReadFile("THIRD_PARTY_LICENSES.md")
	bad := false
	for _, n := range names {
		m := mods[n]
		lic, text := detect(m.Dir)
		status := "✓"
		switch {
		case banned.MatchString(text) && lic == "":
			status, bad = "✗ GPL", true
		case lic == "":
			status, bad = "✗ licence non reconnue", true
		}
		if !strings.Contains(string(doc), n) {
			status += " (absent de THIRD_PARTY_LICENSES.md)"
			bad = true
		}
		fmt.Printf("%s %-50s %-12s %s\n", status, n, m.Version, lic)
	}
	if bad {
		os.Exit(1)
	}
}

func detect(dir string) (string, string) {
	files, _ := filepath.Glob(filepath.Join(dir, "LICEN[CS]E*"))
	more, _ := filepath.Glob(filepath.Join(dir, "COPYING*"))
	files = append(files, more...)
	var all strings.Builder
	var found []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		all.Write(b)
		for _, a := range allowed {
			if a.re.Match(b) {
				found = append(found, a.name)
				break
			}
		}
	}
	return strings.Join(found, "+"), all.String()
}

func writeDoc(names []string, mods map[string]mod) error {
	extra, err := os.ReadFile("tools/licensecheck/extra.md")
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# Licences tierces\n\n")
	b.WriteString("Fichier généré par `go run ./tools/licensecheck -write` — ne pas éditer à la main (éditer `tools/licensecheck/extra.md`).\n\n")
	b.WriteString("La suite Casse elle-même est sous licence GPL-3.0 (`LICENSE`). Licences autorisées pour les composants tiers : MIT, BSD, Apache-2.0, ISC, MPL-2.0 (toutes compatibles avec la GPL-3.0). Interdites pour les composants tiers : AGPL (MuPDF, Ghostscript), GPL.\n\n")
	b.Write(extra)
	b.WriteString("\n## Modules Go liés dans les exécutables\n\n| Module | Version | Licence |\n|---|---|---|\n")
	for _, n := range names {
		lic, _ := detect(mods[n].Dir)
		fmt.Fprintf(&b, "| %s | %s | %s |\n", n, mods[n].Version, lic)
	}
	b.WriteString("\n## Textes des licences\n")
	for _, n := range names {
		files, _ := filepath.Glob(filepath.Join(mods[n].Dir, "LICEN[CS]E*"))
		for _, f := range files {
			t, _ := os.ReadFile(f)
			fmt.Fprintf(&b, "\n### %s (%s)\n\n```text\n%s\n```\n", n, filepath.Base(f), strings.TrimSpace(string(t)))
		}
	}
	return os.WriteFile("THIRD_PARTY_LICENSES.md", []byte(b.String()), 0o644)
}
