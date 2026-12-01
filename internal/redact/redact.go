// Package redact réalise un caviardage réel : le texte visé est supprimé
// du flux de contenu (et non masqué par un rectangle), les images,
// formulaires et annotations touchés sont retirés, les métadonnées et
// l'historique de révisions disparaissent (réécriture complète). Le
// résultat est vérifié par réextraction du texte.
package redact

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

// Presets : motifs prédéfinis.
var Presets = map[string]string{
	// Numéro de registre national belge : AA.MM.JJ-XXX.CC (séparateurs facultatifs).
	"rrn": `\b\d{2}[.\s]?\d{2}[.\s]?\d{2}[-\s]?\d{3}[.\s]?\d{2}\b`,
	// IBAN (belge et européens).
	"iban":  `\b[A-Z]{2}\d{2}(?:\s?[A-Z0-9]{4}){2,7}(?:\s?[A-Z0-9]{1,4})?\b`,
	"email": `[\p{L}0-9._%+-]+@[\p{L}0-9.-]+\.[A-Za-z]{2,}`,
	// Téléphone belge (+32 / 0…).
	"phone": `(?:\+32|0032|\b0)[\s./-]?\d(?:[\s./-]?\d){7,8}\b`,
}

// Options règle le caviardage.
type Options struct {
	Terms      []string // termes exacts (insensibles à la casse)
	Patterns   []string // expressions régulières
	Presets    []string // rrn, iban, email, phone
	Pages      []int    // indices 0-based ; vide = toutes
	Margin     float64  // marge autour des zones (pt)
	KeepImages bool     // ne pas supprimer les images touchées (déconseillé)
}

// Area est une zone caviardée.
type Area struct {
	Page int      `json:"page"`
	Box  pdf.Rect `json:"box"`
	Text string   `json:"text"`
}

// Stats résume l'opération.
type Stats struct {
	Matches     int      `json:"matches"`
	Glyphs      int      `json:"glyphs_removed"`
	Images      int      `json:"images_removed"`
	Forms       int      `json:"forms_removed"`
	Annotations int      `json:"annotations_removed"`
	Areas       []Area   `json:"areas"`
	Verified    bool     `json:"verified"`
	Residual    []string `json:"residual,omitempty"`
}

type match struct {
	page   int
	glyphs []pdf.PlacedGlyph
	text   string
}

func compile(o Options) ([]*regexp.Regexp, error) {
	var res []*regexp.Regexp
	for _, t := range o.Terms {
		if strings.TrimSpace(t) == "" {
			continue
		}
		// Les blancs du terme acceptent toute suite de blancs.
		parts := strings.Fields(t)
		for i, p := range parts {
			parts[i] = regexp.QuoteMeta(p)
		}
		res = append(res, regexp.MustCompile(`(?i)`+strings.Join(parts, `\s+`)))
	}
	for _, p := range o.Patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("motif invalide %q : %w", p, err)
		}
		res = append(res, re)
	}
	for _, p := range o.Presets {
		s, ok := Presets[p]
		if !ok {
			return nil, fmt.Errorf("motif prédéfini inconnu : %s", p)
		}
		res = append(res, regexp.MustCompile(s))
	}
	if len(res) == 0 {
		return nil, errors.New("aucun terme ni motif à caviarder")
	}
	return res, nil
}

// lineIndex : texte d'une ligne + correspondance octet → glyphe (-1 pour un blanc ajouté).
func lineIndex(l pdf.Line) (string, []int) {
	var sb strings.Builder
	var owner []int
	for k, g := range l.Glyphs {
		if k > 0 {
			prev := l.Glyphs[k-1]
			gap := g.Box.X0 - prev.Box.X1
			s := sb.String()
			last := rune(0)
			if s != "" {
				r := []rune(s)
				last = r[len(r)-1]
			}
			if gap > 0.15*math.Max(g.Size, 1) && !unicode.IsSpace(last) && !strings.HasPrefix(g.Text, " ") {
				sb.WriteByte(' ')
				owner = append(owner, -1)
			}
		}
		for i := 0; i < len(g.Text); i++ {
			owner = append(owner, k)
		}
		sb.WriteString(g.Text)
	}
	return sb.String(), owner
}

func find(d *pdf.Document, res []*regexp.Regexp, pages []int) ([]match, map[int][]pdf.PlacedGlyph) {
	all := d.Pages()
	sel := map[int]bool{}
	for _, p := range pages {
		sel[p] = true
	}
	var out []match
	glyphs := map[int][]pdf.PlacedGlyph{}
	for pi, p := range all {
		if len(sel) > 0 && !sel[pi] {
			continue
		}
		gs := d.PageGlyphs(p)
		glyphs[pi] = gs
		for _, l := range pdf.Lines(gs) {
			txt, owner := lineIndex(l)
			for _, re := range res {
				for _, loc := range re.FindAllStringIndex(txt, -1) {
					m := match{page: pi, text: txt[loc[0]:loc[1]]}
					seen := map[int]bool{}
					for i := loc[0]; i < loc[1] && i < len(owner); i++ {
						if k := owner[i]; k >= 0 && !seen[k] {
							seen[k] = true
							m.glyphs = append(m.glyphs, l.Glyphs[k])
						}
					}
					if len(m.glyphs) > 0 {
						out = append(out, m)
					}
				}
			}
		}
	}
	return out, glyphs
}

func union(gs []pdf.PlacedGlyph, margin float64) pdf.Rect {
	r := pdf.Rect{X0: math.Inf(1), Y0: math.Inf(1), X1: math.Inf(-1), Y1: math.Inf(-1)}
	for _, g := range gs {
		r.X0, r.Y0 = math.Min(r.X0, g.Box.X0), math.Min(r.Y0, g.Box.Y0)
		r.X1, r.Y1 = math.Max(r.X1, g.Box.X1), math.Max(r.Y1, g.Box.Y1)
	}
	return pdf.Rect{X0: r.X0 - margin, Y0: r.Y0 - margin, X1: r.X1 + margin, Y1: r.Y1 + margin}
}

// Redact caviarde et renvoie le nouveau document.
func Redact(d *pdf.Document, o Options, wo pdf.WriteOptions) ([]byte, *Stats, error) {
	if o.Margin == 0 {
		o.Margin = 1
	}
	res, err := compile(o)
	if err != nil {
		return nil, nil, err
	}
	matches, pageGlyphs := find(d, res, o.Pages)
	st := &Stats{Matches: len(matches)}
	// Glyphes à supprimer par page : glyphe visé OU glyphe dont la boîte
	// recoupe une zone (copie cachée sous le texte, double frappe…).
	areas := map[int][]pdf.Rect{}
	for _, m := range matches {
		a := union(m.glyphs, o.Margin)
		areas[m.page] = append(areas[m.page], a)
		st.Areas = append(st.Areas, Area{Page: m.page + 1, Box: a, Text: strings.Repeat("█", len([]rune(m.text)))})
	}
	w := pdf.NewWriter()
	tree := pdf.NewPageTree(w)
	for pi, p := range d.Pages() {
		ref := tree.CopyPage(d, p, 0)
		rects := areas[pi]
		if len(rects) == 0 {
			continue
		}
		pd := w.Get(ref).(pdf.Dict)
		content := d.Contents(p)
		ops := pdf.ParseContent(content)
		remove := map[int]map[int]bool{} // op → index de glyphe
		removeOp := map[int]bool{}
		for _, g := range pageGlyphs[pi] {
			hit := false
			for _, r := range rects {
				// recouvrement significatif (> 40 % de la largeur du glyphe)
				ix := math.Min(g.Box.X1, r.X1) - math.Max(g.Box.X0, r.X0)
				iy := math.Min(g.Box.Y1, r.Y1) - math.Max(g.Box.Y0, r.Y0)
				if ix > 0.4*(g.Box.X1-g.Box.X0) && iy > 0.3*(g.Box.Y1-g.Box.Y0) {
					hit = true
				}
			}
			if !hit {
				continue
			}
			st.Glyphs++
			if g.Form != "" {
				// Texte dans un XObject de formulaire : le formulaire entier est retiré.
				for _, im := range d.PageImages(p) {
					if im.Form && im.Name == g.Form {
						removeOp[im.Op] = true
					}
				}
				continue
			}
			if remove[g.Op] == nil {
				remove[g.Op] = map[int]bool{}
			}
			remove[g.Op][g.Index] = true
		}
		for _, im := range d.PageImages(p) {
			for _, r := range rects {
				if im.Box.Intersects(r) && (!o.KeepImages || im.Form) && !removeOp[im.Op] {
					removeOp[im.Op] = true
					if im.Form {
						st.Forms++
					} else {
						st.Images++
					}
				}
			}
		}
		// Glyphes de chaque opération (ordre), pour découper les chaînes.
		byOp := map[int][]pdf.PlacedGlyph{}
		for _, g := range pageGlyphs[pi] {
			if g.Form == "" {
				byOp[g.Op] = append(byOp[g.Op], g)
			}
		}
		var out bytes.Buffer
		last := 0
		for i, op := range ops {
			repl, changed := []byte(nil), false
			switch {
			case removeOp[i]:
				repl, changed = nil, true
			case remove[i] != nil:
				repl, changed = rewriteText(op, byOp[i], remove[i]), true
			}
			if !changed {
				continue
			}
			out.Write(content[last:op.Pos])
			out.Write(repl)
			out.WriteByte(' ')
			last = op.End
		}
		out.Write(content[last:])
		// Rectangles noirs (au-dessus de tout, état graphique isolé).
		out.WriteString("\nq 0 0 0 rg 0 0 0 RG 1 0 0 1 0 0 cm\n")
		for _, r := range rects {
			fmt.Fprintf(&out, "%.2f %.2f %.2f %.2f re f\n", r.X0, r.Y0, r.X1-r.X0, r.Y1-r.Y0)
		}
		out.WriteString("Q\n")
		pd["Contents"] = w.Add(&pdf.Stream{Dict: pdf.Dict{}, Raw: out.Bytes()})
		// Annotations touchées.
		if annots, ok := w.Resolve(pd["Annots"]).(pdf.Array); ok {
			var keep pdf.Array
			for _, a := range annots {
				ad, ok := w.Resolve(a).(pdf.Dict)
				if ok {
					if rb, ok := w.Resolve(ad["Rect"]).(pdf.Array); ok && len(rb) == 4 {
						var v [4]float64
						for k := range v {
							v[k], _ = pdf.Num(w.Resolve(rb[k]))
						}
						ar := pdf.Rect{X0: math.Min(v[0], v[2]), Y0: math.Min(v[1], v[3]), X1: math.Max(v[0], v[2]), Y1: math.Max(v[1], v[3])}
						hit := false
						for _, r := range rects {
							hit = hit || ar.Intersects(r)
						}
						if hit {
							st.Annotations++
							continue
						}
					}
				}
				keep = append(keep, a)
			}
			if len(keep) > 0 {
				pd["Annots"] = keep
			} else {
				delete(pd, "Annots")
			}
		}
	}
	// Catalogue minimal : ni métadonnées, ni formulaire, ni pièces jointes
	// (ils peuvent contenir les données caviardées).
	extra := pdf.Dict{}
	if v, ok := d.Catalog()["Lang"]; ok {
		extra["Lang"] = w.Copy(d, v)
	}
	tree.Finish(extra)
	w.Info = w.Add(pdf.Dict{"Producer": pdf.EncodeTextString("Feuillet (Casse) — document caviardé")})
	b, err := w.Bytes(pdf.WriteOptions{Compress: true, Encrypt: wo.Encrypt})
	if err != nil {
		return nil, st, err
	}
	// Vérification : plus aucune occurrence dans le texte extrait.
	pw := ""
	if wo.Encrypt != nil {
		pw = wo.Encrypt.UserPassword
	}
	if d2, err := pdf.Open(b, pw); err == nil {
		again, _ := find(d2, res, o.Pages)
		for _, m := range again {
			st.Residual = append(st.Residual, fmt.Sprintf("page %d : %s", m.page+1, m.text))
		}
		st.Verified = len(again) == 0
	}
	sort.Slice(st.Areas, func(i, j int) bool { return st.Areas[i].Page < st.Areas[j].Page })
	return b, st, nil
}

// rewriteText reconstruit une opération de texte sans les glyphes visés :
// chaque glyphe retiré est remplacé par un décalage TJ égal à son avance,
// pour que le texte restant ne bouge pas.
func rewriteText(op pdf.Op, gs []pdf.PlacedGlyph, drop map[int]bool) []byte {
	var arr pdf.Array
	var prefix string
	switch op.Name {
	case "TJ":
		if len(op.Args) > 0 {
			arr, _ = op.Args[len(op.Args)-1].(pdf.Array)
		}
	case "Tj":
		if len(op.Args) > 0 {
			arr = pdf.Array{op.Args[len(op.Args)-1]}
		}
	case "'":
		prefix = "T* "
		if len(op.Args) > 0 {
			arr = pdf.Array{op.Args[len(op.Args)-1]}
		}
	case "\"":
		if len(op.Args) == 3 {
			var b bytes.Buffer
			pdf.Serialize(&b, op.Args[0])
			b.WriteString(" Tw ")
			pdf.Serialize(&b, op.Args[1])
			b.WriteString(" Tc T* ")
			prefix = b.String()
			arr = pdf.Array{op.Args[2]}
		}
	}
	gi := 0
	var outArr pdf.Array
	var cur []byte
	flush := func() {
		if len(cur) > 0 {
			outArr = append(outArr, pdf.String{Data: cur, Hex: true})
			cur = nil
		}
	}
	for _, el := range arr {
		s, ok := el.(pdf.String)
		if !ok {
			flush()
			outArr = append(outArr, el)
			continue
		}
		data := s.Data
		for len(data) > 0 {
			n := 1
			var g *pdf.PlacedGlyph
			if gi < len(gs) {
				g = &gs[gi]
				n = max(1, g.Bytes)
			}
			if n > len(data) {
				n = len(data)
			}
			if g != nil && drop[g.Index] {
				flush()
				if g.Scale != 0 {
					outArr = append(outArr, -g.Adv*1000/g.Scale)
				}
			} else {
				cur = append(cur, data[:n]...)
			}
			data = data[n:]
			gi++
		}
		flush()
	}
	var b bytes.Buffer
	b.WriteString(prefix)
	pdf.Serialize(&b, outArr)
	b.WriteString(" TJ")
	return b.Bytes()
}
