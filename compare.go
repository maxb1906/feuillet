package feuillet

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/maxb1906/feuillet/internal/diff"
	"github.com/maxb1906/feuillet/internal/meta"
	"github.com/maxb1906/feuillet/internal/pdf"
	"github.com/maxb1906/feuillet/internal/sigcheck"
	"github.com/maxb1906/feuillet/internal/trust"
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/report"
)

// PageDiff est la différence de texte d'une page.
type PageDiff struct {
	Page    int         `json:"page"` // numéro (1…) ; 0 : page seulement dans l'un des fichiers
	Deleted int         `json:"deleted"`
	Added   int         `json:"added"`
	Lines   []diff.Line `json:"-"`
}

// Comparison est le résultat de « compare ».
type Comparison struct {
	PagesA, PagesB int
	Meta           [][3]string // clé, A, B (différences seulement)
	Pages          []PageDiff  // pages dont le texte diffère
	ImagesRemoved  int
	ImagesAdded    int
	SigsA, SigsB   []string
	Identical      bool // contenu octet pour octet
}

// Different indique une différence visible (texte, pages, images, métadonnées, signatures).
func (c *Comparison) Different() bool {
	return !c.Identical && (c.PagesA != c.PagesB || len(c.Meta) > 0 || len(c.Pages) > 0 || c.ImagesAdded+c.ImagesRemoved > 0 ||
		strings.Join(c.SigsA, "\n") != strings.Join(c.SigsB, "\n"))
}

func imageHashes(d *pdf.Document) map[string]int {
	m := map[string]int{}
	for _, p := range d.Pages() {
		xo, _ := d.Resolve(p.Resources.Get("XObject")).(pdf.Dict)
		for _, k := range xo.Keys() {
			st, ok := d.Resolve(xo[k]).(*pdf.Stream)
			if !ok || st.Dict.Name("Subtype") != "Image" {
				continue
			}
			h := sha256.Sum256(st.Raw)
			m[hex.EncodeToString(h[:])]++
		}
	}
	return m
}

func signers(d *pdf.Document) []string {
	var out []string
	for _, r := range sigcheck.Verify(d, trust.EU()) {
		out = append(out, r.Signer+" ("+r.Integrity+")")
	}
	return out
}

func splitLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimRight(l, " \t\r"); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// Compare compare deux documents ouverts.
func Compare(a, b *pdf.Document) *Comparison {
	c := &Comparison{Identical: string(a.Data()) == string(b.Data())}
	ta, tb := PageTexts(a), PageTexts(b)
	c.PagesA, c.PagesB = len(ta), len(tb)
	for i := 0; i < max(len(ta), len(tb)); i++ {
		var x, y []string
		if i < len(ta) {
			x = splitLines(ta[i])
		}
		if i < len(tb) {
			y = splitLines(tb[i])
		}
		d := diff.Lines(x, y)
		if del, add := diff.Changed(d); del+add > 0 {
			c.Pages = append(c.Pages, PageDiff{Page: i + 1, Deleted: del, Added: add, Lines: d})
		}
	}
	ia, ib := meta.InspectPDF(a).Info, meta.InspectPDF(b).Info
	keys := map[string]bool{}
	for k := range ia {
		keys[k] = true
	}
	for k := range ib {
		keys[k] = true
	}
	var ks []string
	for k := range keys {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		if ia[k] != ib[k] {
			c.Meta = append(c.Meta, [3]string{k, ia[k], ib[k]})
		}
	}
	ha, hb := imageHashes(a), imageHashes(b)
	for h, n := range ha {
		c.ImagesRemoved += max(0, n-hb[h])
	}
	for h, n := range hb {
		c.ImagesAdded += max(0, n-ha[h])
	}
	c.SigsA, c.SigsB = signers(a), signers(b)
	return c
}

// maxDiffLines borne le détail affiché par page.
const maxDiffLines = 200

// CompareReport compare deux PDF (lecture seule) : sévérité « avertissement »
// (code 1) s'ils diffèrent, « OK » (code 0) sinon.
func CompareReport(c *app.Context, pa, pb, password string) (*report.Report, *Comparison, error) {
	a, err := openPDF(c, pa, password)
	if err != nil {
		return nil, nil, err
	}
	b, err := openPDF(c, pb, password)
	if err != nil {
		return nil, nil, err
	}
	cmp := Compare(a, b)
	r := c.NewReport("feuillet.report.compare")
	na, nb := filepath.Base(pa), filepath.Base(pb)
	r.Sections = append(r.Sections, report.Section{ID: "files", Title: c.T("feuillet.s.operation"),
		KV: [][2]string{{"A", pa}, {"B", pb}, {c.T("feuillet.s.pages"), fmt.Sprintf("%d / %d", cmp.PagesA, cmp.PagesB)}}})
	if !cmp.Different() {
		key := "feuillet.compare.same"
		if cmp.Identical {
			key = "feuillet.compare.identical"
		}
		r.Add(report.Finding{Code: "feuillet.compare.same", Severity: report.SevOK, Title: c.T(key)})
		return r, cmp, nil
	}
	warn := func(code, title, detail string) {
		r.Add(report.Finding{Code: code, Severity: report.SevWarning, Title: title, Detail: detail})
	}
	if cmp.PagesA != cmp.PagesB {
		warn("feuillet.compare.pages", c.T("feuillet.compare.pages", cmp.PagesA, cmp.PagesB), "")
	}
	for _, p := range cmp.Pages {
		warn("feuillet.compare.text", c.T("feuillet.compare.text", p.Page, p.Deleted, p.Added), "")
		var b strings.Builder
		for i, l := range p.Lines {
			if i >= maxDiffLines {
				b.WriteString("…\n")
				break
			}
			if l.Kind != diff.Same {
				b.WriteString([]string{"  ", "- ", "+ "}[l.Kind] + l.Text + "\n")
			}
		}
		r.Sections = append(r.Sections, report.Section{ID: fmt.Sprintf("page-%d", p.Page), Title: c.T("feuillet.pages.n", p.Page), Text: b.String()})
	}
	if cmp.ImagesAdded+cmp.ImagesRemoved > 0 {
		warn("feuillet.compare.images", c.T("feuillet.compare.images", cmp.ImagesRemoved, cmp.ImagesAdded), "")
	}
	if len(cmp.Meta) > 0 {
		t := report.Table{Columns: []string{c.T("feuillet.col.detail"), na, nb}}
		for _, m := range cmp.Meta {
			t.Rows = append(t.Rows, []string{m[0], m[1], m[2]})
		}
		r.Sections = append(r.Sections, report.Section{ID: "meta", Title: c.T("feuillet.compare.meta", len(cmp.Meta)), Tables: []report.Table{t}})
		warn("feuillet.compare.meta", c.T("feuillet.compare.meta", len(cmp.Meta)), "")
	}
	if strings.Join(cmp.SigsA, "\n") != strings.Join(cmp.SigsB, "\n") {
		warn("feuillet.compare.sigs", c.T("feuillet.compare.sigs", len(cmp.SigsA), len(cmp.SigsB)),
			strings.Join(cmp.SigsA, "; ")+" → "+strings.Join(cmp.SigsB, "; "))
	}
	r.Limits = append(r.Limits, c.T("feuillet.limit.compare"))
	return r, cmp, nil
}

func cmdCompare(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("compare", flag.ContinueOnError)
	pw := passwordFlag(f)
	rest, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if len(rest) != 2 {
		return nil, app.Usagef("%s", c.T("feuillet.err.two"))
	}
	r, _, err := CompareReport(c, rest[0], rest[1], *pw)
	return r, err
}
