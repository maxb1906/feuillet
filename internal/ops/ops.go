// Package ops implémente les opérations de Feuillet sur les PDF : fusion,
// découpe, extraction, réordonnancement, rotation, chiffrement. Toute sortie
// est un nouveau document (l'original n'est jamais modifié).
package ops

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

// Source est un document ouvert avec son nom (pour les signets).
type Source struct {
	Name string
	Doc  *pdf.Document
}

// ParseRanges interprète « 1-3,5,8- » (« z » ou « fin » = dernière page,
// « 5-1 » = ordre inversé) en indices 0-based.
func ParseRanges(spec string, n int) ([]int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" || spec == "*" {
		out := make([]int, n)
		for i := range out {
			out[i] = i
		}
		return out, nil
	}
	num := func(s string) (int, error) {
		s = strings.TrimSpace(strings.ToLower(s))
		if s == "z" || s == "fin" || s == "end" || s == "last" {
			return n, nil
		}
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 || v > n {
			return 0, fmt.Errorf("page %q hors du document (1–%d)", s, n)
		}
		return v, nil
	}
	var out []int
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if a, b, ok := strings.Cut(part, "-"); ok {
			if strings.TrimSpace(a) == "" {
				a = "1"
			}
			if strings.TrimSpace(b) == "" {
				b = "z"
			}
			x, err := num(a)
			if err != nil {
				return nil, err
			}
			y, err := num(b)
			if err != nil {
				return nil, err
			}
			step := 1
			if y < x {
				step = -1
			}
			for i := x; ; i += step {
				out = append(out, i-1)
				if i == y {
					break
				}
			}
			continue
		}
		x, err := num(part)
		if err != nil {
			return nil, err
		}
		out = append(out, x-1)
	}
	if len(out) == 0 {
		return nil, errors.New("aucune page sélectionnée")
	}
	return out, nil
}

// Selection désigne des pages d'une source avec une rotation additionnelle.
type Selection struct {
	Src    Source
	Pages  []int
	Rotate int
}

// Build assemble des sélections en un nouveau document, avec un signet par
// source si plusieurs sources. info : métadonnées à reprendre (nil = aucune).
func Build(sel []Selection, info pdf.Dict, opt pdf.WriteOptions) ([]byte, error) {
	w := pdf.NewWriter()
	tree := pdf.NewPageTree(w)
	type mark struct {
		title string
		page  pdf.Ref
	}
	var marks []mark
	for _, s := range sel {
		pages := s.Src.Doc.Pages()
		first := pdf.Ref{}
		for _, i := range s.Pages {
			if i < 0 || i >= len(pages) {
				return nil, fmt.Errorf("%s : page %d inexistante", s.Src.Name, i+1)
			}
			r := tree.CopyPage(s.Src.Doc, pages[i], s.Rotate)
			if first.Num == 0 {
				first = r
			}
		}
		if first.Num != 0 {
			marks = append(marks, mark{strings.TrimSuffix(filepath.Base(s.Src.Name), filepath.Ext(s.Src.Name)), first})
		}
	}
	if tree.Count() == 0 {
		return nil, errors.New("document vide")
	}
	extra := pdf.Dict{}
	if len(marks) > 1 {
		root := w.Reserve()
		var refs []pdf.Ref
		for range marks {
			refs = append(refs, w.Reserve())
		}
		for i, m := range marks {
			it := pdf.Dict{"Title": pdf.EncodeTextString(m.title), "Parent": root, "Dest": pdf.Array{m.page, pdf.Name("Fit")}}
			if i > 0 {
				it["Prev"] = refs[i-1]
			}
			if i < len(refs)-1 {
				it["Next"] = refs[i+1]
			}
			w.Set(refs[i], it)
		}
		w.Set(root, pdf.Dict{"Type": pdf.Name("Outlines"), "First": refs[0], "Last": refs[len(refs)-1], "Count": int64(len(refs))})
		extra["Outlines"] = root
		extra["PageMode"] = pdf.Name("UseOutlines")
	}
	tree.Finish(extra)
	if len(info) > 0 {
		w.Info = w.Add(info)
	}
	return w.Bytes(opt)
}

// CopyInfo reprend le dictionnaire /Info d'une source (copie profonde).
func CopyInfo(w *pdf.Writer, d *pdf.Document) pdf.Dict {
	if c, ok := w.Copy(d, d.Info()).(pdf.Dict); ok {
		return c
	}
	return nil
}

// Merge fusionne des documents entiers.
func Merge(srcs []Source, opt pdf.WriteOptions) ([]byte, error) {
	var sel []Selection
	for _, s := range srcs {
		all, _ := ParseRanges("", len(s.Doc.Pages()))
		sel = append(sel, Selection{Src: s, Pages: all})
	}
	return Build(sel, producerInfo(), opt)
}

// Extract produit un document avec les pages choisies (ordre libre).
func Extract(src Source, ranges string, rotate int, keepInfo bool, opt pdf.WriteOptions) ([]byte, error) {
	idx, err := ParseRanges(ranges, len(src.Doc.Pages()))
	if err != nil {
		return nil, err
	}
	info := producerInfo()
	if keepInfo {
		info = infoCopy(src.Doc)
	}
	return Build([]Selection{{Src: src, Pages: idx, Rotate: rotate}}, info, opt)
}

// Rotate tourne les pages choisies (les autres restent inchangées).
func Rotate(src Source, ranges string, degrees int, opt pdf.WriteOptions) ([]byte, error) {
	if degrees%90 != 0 {
		return nil, errors.New("rotation par multiples de 90°")
	}
	n := len(src.Doc.Pages())
	idx, err := ParseRanges(ranges, n)
	if err != nil {
		return nil, err
	}
	rot := map[int]bool{}
	for _, i := range idx {
		rot[i] = true
	}
	var sel []Selection
	for i := 0; i < n; i++ {
		r := 0
		if rot[i] {
			r = degrees
		}
		sel = append(sel, Selection{Src: src, Pages: []int{i}, Rotate: r})
	}
	return buildSingle(sel, infoCopy(src.Doc), opt)
}

// buildSingle évite les signets quand toutes les sélections viennent de la même source.
func buildSingle(sel []Selection, info pdf.Dict, opt pdf.WriteOptions) ([]byte, error) {
	for i := range sel {
		sel[i].Src.Name = ""
	}
	return BuildNoOutline(sel, info, opt)
}

// BuildNoOutline assemble sans signets.
func BuildNoOutline(sel []Selection, info pdf.Dict, opt pdf.WriteOptions) ([]byte, error) {
	w := pdf.NewWriter()
	tree := pdf.NewPageTree(w)
	for _, s := range sel {
		pages := s.Src.Doc.Pages()
		for _, i := range s.Pages {
			tree.CopyPage(s.Src.Doc, pages[i], s.Rotate)
		}
	}
	tree.Finish(nil)
	if len(info) > 0 {
		w.Info = w.Add(info)
	}
	return w.Bytes(opt)
}

// Split découpe en documents de chunk pages (ou selon des plages « 1-3;4-9 »).
func Split(src Source, chunk int, rangesList []string, opt pdf.WriteOptions) ([][]byte, error) {
	n := len(src.Doc.Pages())
	var groups [][]int
	if len(rangesList) > 0 {
		for _, r := range rangesList {
			idx, err := ParseRanges(r, n)
			if err != nil {
				return nil, err
			}
			groups = append(groups, idx)
		}
	} else {
		if chunk < 1 {
			chunk = 1
		}
		for i := 0; i < n; i += chunk {
			var g []int
			for j := i; j < min(i+chunk, n); j++ {
				g = append(g, j)
			}
			groups = append(groups, g)
		}
	}
	var out [][]byte
	for _, g := range groups {
		b, err := BuildNoOutline([]Selection{{Src: src, Pages: g}}, infoCopy(src.Doc), opt)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// Rewrite recopie tout le document (déchiffrement, chiffrement, réparation).
func Rewrite(src Source, opt pdf.WriteOptions) ([]byte, error) {
	all, _ := ParseRanges("", len(src.Doc.Pages()))
	w := pdf.NewWriter()
	tree := pdf.NewPageTree(w)
	pages := src.Doc.Pages()
	for _, i := range all {
		tree.CopyPage(src.Doc, pages[i], 0)
	}
	extra := pdf.Dict{}
	cat := src.Doc.Catalog()
	for _, k := range []pdf.Name{"Outlines", "PageMode", "PageLayout", "ViewerPreferences", "Names", "AcroForm", "Lang", "MarkInfo", "Metadata", "OutputIntents", "Dests"} {
		if v, ok := cat[k]; ok {
			extra[k] = w.Copy(src.Doc, v)
		}
	}
	tree.Finish(extra)
	if info, ok := w.Copy(src.Doc, src.Doc.Info()).(pdf.Dict); ok && len(info) > 0 {
		w.Info = w.Add(info)
	}
	return w.Bytes(opt)
}

func infoCopy(d *pdf.Document) pdf.Dict {
	out := pdf.Dict{}
	for k, v := range d.Info() {
		if s, ok := d.Resolve(v).(pdf.String); ok {
			out[k] = s
		}
	}
	out["Producer"] = pdf.EncodeTextString("Feuillet (Casse)")
	return out
}

func producerInfo() pdf.Dict {
	return pdf.Dict{"Producer": pdf.EncodeTextString("Feuillet (Casse)")}
}
