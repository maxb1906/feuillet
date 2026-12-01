package meta

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

// FileReport est l'analyse « avant envoi » d'un fichier.
type FileReport struct {
	Path   string        `json:"path"`
	Kind   string        `json:"kind"` // pdf, jpeg, png, docx, xlsx, pptx, autre
	Issues []Issue       `json:"issues"`
	PDF    *PDFReport    `json:"pdf,omitempty"`
	Office *OfficeReport `json:"office,omitempty"`
	Exif   *Exif         `json:"exif,omitempty"`
	Error  string        `json:"error,omitempty"`
}

// Issue est un point d'attention (code + valeur), traduit par l'outil.
type Issue struct {
	Code  string `json:"code"` // author, gps, comments, revisions, hidden_sheets, javascript, attachments, encrypted…
	Value string `json:"value,omitempty"`
	Risk  int    `json:"risk"` // 1 info, 2 attention, 3 critique
}

// Kind détecte le type d'un fichier (contenu, pas extension).
func Kind(b []byte, name string) string {
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")) || bytes.Contains(b[:min(len(b), 1024)], []byte("%PDF-")):
		return "pdf"
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "jpeg"
	case bytes.HasPrefix(b, pngSig):
		return "png"
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		switch strings.ToLower(filepath.Ext(name)) {
		case ".docx", ".docm", ".dotx":
			return "docx"
		case ".xlsx", ".xlsm":
			return "xlsx"
		case ".pptx", ".pptm":
			return "pptx"
		}
	}
	return "autre"
}

// InspectBytes analyse un fichier en mémoire.
func InspectBytes(name string, b []byte) FileReport {
	r := FileReport{Path: name, Kind: Kind(b, name)}
	add := func(code, value string, risk int) { r.Issues = append(r.Issues, Issue{code, value, risk}) }
	switch r.Kind {
	case "pdf":
		d, err := pdf.Open(b, "")
		if err != nil {
			if errors.Is(err, pdf.ErrPassword) {
				add("encrypted", "", 1)
				return r
			}
			r.Error = err.Error()
			return r
		}
		p := InspectPDF(d)
		r.PDF = p
		for _, k := range []string{"Author", "Creator", "Producer", "Title", "Subject", "Keywords"} {
			if v := p.Info[k]; v != "" {
				risk := 1
				if k == "Author" || k == "Title" || k == "Subject" || k == "Keywords" {
					risk = 2
				}
				add("info."+strings.ToLower(k), v, risk)
			}
		}
		if v := p.XMP["dc:creator"]; v != "" {
			add("xmp.creator", v, 2)
		}
		if p.JavaScript > 0 {
			add("javascript", "", 3)
		}
		for _, a := range p.Attachments {
			add("attachment", a, 3)
		}
		if p.Revisions > 1 {
			add("revisions", "", 2)
		}
		n := 0
		for t, c := range p.Annotations {
			if commentTypes[pdf.Name(t)] {
				n += c
			}
		}
		if n > 0 {
			add("comments", "", 2)
		}
		if p.HiddenLayers > 0 {
			add("hidden_layers", "", 2)
		}
		if p.Signatures > 0 {
			add("signed", "", 1)
		}
	case "jpeg":
		e, other, err := JPEGInfo(b)
		if err != nil {
			r.Error = err.Error()
			return r
		}
		r.Exif = e
		if e != nil {
			if e.GPS != nil {
				add("gps", strings.TrimSpace(formatGPS(e.GPS)), 3)
			}
			for _, k := range []string{"Artist", "XPAuthor", "CameraOwnerName", "Copyright"} {
				if v := e.Tags[k]; v != "" {
					add("author", v, 2)
				}
			}
			for _, k := range []string{"Make", "Model", "BodySerialNumber", "DateTimeOriginal", "Software"} {
				if v := e.Tags[k]; v != "" {
					add("exif."+strings.ToLower(k), v, 1)
				}
			}
		}
		for _, o := range other {
			add("image.meta", o, 1)
		}
	case "png":
		txt, _ := PNGText(b)
		for _, t := range txt {
			add("image.meta", t, 1)
		}
	case "docx", "xlsx", "pptx":
		o, err := InspectOffice(b)
		if err != nil {
			r.Error = err.Error()
			return r
		}
		r.Office = o
		for _, k := range []string{"creator", "lastModifiedBy"} {
			if v := o.Core[k]; v != "" {
				add("author", v, 2)
			}
		}
		for _, k := range []string{"Company", "Manager", "Template"} {
			if v := o.App[k]; v != "" {
				add("office."+strings.ToLower(k), v, 1)
			}
		}
		if len(o.Comments) > 0 {
			add("comments", "", 3)
		}
		if o.Insertions+o.Deletions > 0 {
			add("revisions.tracked", strings.Join(o.RevAuthors, ", "), 3)
		}
		for _, s := range o.HiddenSheets {
			add("hidden_sheet", s, 3)
		}
		if o.HiddenSlides > 0 {
			add("hidden_slides", "", 2)
		}
		if o.Macros {
			add("macros", "", 2)
		}
		for _, e := range o.Embedded {
			add("embedded", e, 2)
		}
		if o.Custom > 0 {
			add("custom_properties", "", 1)
		}
	}
	return r
}

func formatGPS(g *GPS) string { return fmt.Sprintf("%.6f, %.6f", g.Lat, g.Lon) }

// InspectFolder analyse tous les fichiers d'un dossier (récursivement si demandé).
func InspectFolder(dir string, recursive bool, maxFiles int) ([]FileReport, error) {
	var out []FileReport
	err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // entrée illisible : ignorée, le parcours continue
		}
		if e.IsDir() {
			if p != dir && !recursive {
				return filepath.SkipDir
			}
			return nil
		}
		if maxFiles > 0 && len(out) >= maxFiles {
			return filepath.SkipAll
		}
		fi, err := e.Info()
		if err != nil || fi.Size() > 512<<20 {
			return nil //nolint:nilerr // fichier disparu ou trop gros : ignoré
		}
		b, err := os.ReadFile(p) //nolint:gosec // lecture seule d'un dossier choisi par l'utilisateur
		if err != nil {
			out = append(out, FileReport{Path: p, Kind: "autre", Error: err.Error()})
			return nil //nolint:nilerr // l'erreur est consignée dans le rapport du fichier
		}
		r := InspectBytes(p, b)
		if r.Kind != "autre" {
			out = append(out, r)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}
