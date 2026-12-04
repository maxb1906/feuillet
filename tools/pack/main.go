// Repris de casse/tools/pack (même format d'archive pour tools/distrib du socle).
// Commande pack produit les archives de publication, reproductibles (date
// fixe, ordre trié) : dist/feuillet-<version>-windows-<arch>.zip, contenant la
// disposition livrée (feuillet.exe, LICENSE.txt, README, licences tierces) et un SHA256SUMS
// aux chemins relatifs à l'archive ; les empreintes des archives sont
// ajoutées au SHA256SUMS global de dist/.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func main() {
	dist := flag.String("dist", "dist", "dossier de sortie de make windows")
	ver := flag.String("version", "0.0.0", "version")
	flag.Parse()
	dirs, _ := filepath.Glob(filepath.Join(*dist, "windows-*"))
	sort.Strings(dirs)
	var zipSums []string
	for _, d := range dirs {
		if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
			continue
		}
		name := fmt.Sprintf("feuillet-%s-%s.zip", *ver, filepath.Base(d))
		out := filepath.Join(*dist, name)
		if err := pack(out, d); err != nil {
			fail(err)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			fail(err)
		}
		h := sha256.Sum256(b)
		zipSums = append(zipSums, hex.EncodeToString(h[:])+"  "+name)
		fmt.Println("✓", out)
	}
	f, err := os.OpenFile(filepath.Join(*dist, "SHA256SUMS"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		fail(err)
	}
	defer func() { _ = f.Close() }()
	for _, l := range zipSums {
		fmt.Fprintln(f, l)
	}
}

func pack(out, dir string) error {
	var files []string
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		return err
	}
	sort.Strings(files)
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	z := zip.NewWriter(f)
	date := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	add := func(name string, b []byte) error {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: date})
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	}
	var sums strings.Builder
	for _, p := range files {
		rel, _ := filepath.Rel(dir, p)
		rel = strings.ReplaceAll(rel, string(filepath.Separator), "/")
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := add(rel, b); err != nil {
			return err
		}
		h := sha256.Sum256(b)
		sums.WriteString(hex.EncodeToString(h[:]) + "  " + rel + "\n")
	}
	if err := add("SHA256SUMS", []byte(sums.String())); err != nil {
		return err
	}
	return z.Close()
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
