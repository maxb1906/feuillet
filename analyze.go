package feuillet

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/casse/feuillet/internal/meta"
	"github.com/maxb1906/casse/feuillet/internal/pdf"
	"github.com/maxb1906/casse/feuillet/internal/sigcheck"
	"github.com/maxb1906/casse/feuillet/internal/trust"
	"github.com/maxb1906/casse/pkg/app"
	"github.com/maxb1906/casse/pkg/report"
)

// tr traduit une clé, avec repli si elle n'existe pas.
func tr(c *app.Context, key, fallback string, args ...any) string {
	if c.T(key) == key {
		return fallback
	}
	return c.T(key, args...)
}

// issueText traduit un point d'attention de l'analyse avant envoi. Les
// codes « info.X », « exif.X », « office.X », « xmp.X » désignent un champ
// de métadonnées.
func issueText(c *app.Context, is meta.Issue) string {
	t := tr(c, "feuillet.issue."+is.Code, "")
	if t == "" {
		if i := strings.IndexByte(is.Code, '.'); i > 0 {
			field := is.Code[i+1:]
			t = c.T("feuillet.issue.field", tr(c, "feuillet.field."+field, field))
		} else {
			t = is.Code
		}
	}
	if is.Value != "" {
		sep := ": "
		if c.L.Lang == "fr" {
			sep = " : "
		}
		t += sep + is.Value
	}
	return t
}

// chainProblem traduit « type:objet » (pki.Chain.Problems).
func chainProblem(c *app.Context, p string) string {
	kind, arg, _ := strings.Cut(p, ":")
	return tr(c, "feuillet.chain."+kind, p, arg)
}

func riskSeverity(risk int) report.Severity {
	switch risk {
	case 3:
		return report.SevProblem
	case 2:
		return report.SevWarning
	}
	return report.SevInfo
}

// CheckReport : contrôle « avant envoi » de fichiers ou de dossiers
// (métadonnées, GPS, commentaires, révisions, macros, pièces jointes…).
func CheckReport(c *app.Context, paths []string, recursive bool) (*report.Report, []meta.FileReport, error) {
	r := c.NewReport("feuillet.report.check")
	var all []meta.FileReport
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			return nil, nil, err
		}
		if fi.IsDir() {
			frs, err := meta.InspectFolder(p, recursive, 5000)
			if err != nil {
				return nil, nil, err
			}
			all = append(all, frs...)
			continue
		}
		if fi.Size() > maxInput {
			return nil, nil, fmt.Errorf("%s : %s", p, c.T("feuillet.err.toobig"))
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, nil, err
		}
		all = append(all, meta.InspectBytes(p, b))
	}
	tbl := report.Table{Columns: []string{c.T("feuillet.col.file"), c.T("feuillet.col.kind"), c.T("feuillet.col.issues")}}
	clean := 0
	for _, fr := range all {
		var txt []string
		for _, is := range fr.Issues {
			txt = append(txt, issueText(c, is))
			r.Add(report.Finding{Code: "feuillet.issue." + is.Code, Severity: riskSeverity(is.Risk), Subject: fr.Path, Title: issueText(c, is),
				Remediation: c.T("feuillet.issue.fix")})
		}
		if fr.Error != "" {
			txt = append(txt, fr.Error)
		}
		if len(fr.Issues) == 0 && fr.Error == "" {
			clean++
			txt = append(txt, "✓")
		}
		tbl.Rows = append(tbl.Rows, []string{fr.Path, fr.Kind, strings.Join(txt, " · ")})
	}
	r.Add(report.Finding{Code: "feuillet.check.summary", Severity: report.SevOK, Title: c.T("feuillet.check.summary", len(all), clean)})
	sort.SliceStable(r.Findings, func(i, j int) bool { return sevRank(r.Findings[i].Severity) > sevRank(r.Findings[j].Severity) })
	r.Sections = append(r.Sections, report.Section{ID: "files", Title: c.T("feuillet.s.files"), Tables: []report.Table{tbl}})
	return r, all, nil
}

func sevRank(s report.Severity) int {
	return map[report.Severity]int{report.SevOK: 0, report.SevInfo: 1, report.SevWarning: 2, report.SevProblem: 3, report.SevCritical: 4}[s]
}

func openPDF(c *app.Context, path, password string) (*pdf.Document, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.Size() > maxInput {
		return nil, fmt.Errorf("%s : %s", path, c.T("feuillet.err.toobig"))
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	d, err := pdf.Open(b, password)
	if errors.Is(err, pdf.ErrPassword) {
		return nil, fmt.Errorf("%s : %s", filepath.Base(path), c.T("feuillet.err.password"))
	}
	if err != nil {
		return nil, fmt.Errorf("%s : %w", filepath.Base(path), err)
	}
	return d, nil
}

// InfoReport décrit un PDF : pages, version, chiffrement, métadonnées.
func InfoReport(c *app.Context, path, password string) (*report.Report, error) {
	d, err := openPDF(c, path, password)
	if err != nil {
		return nil, err
	}
	r := c.NewReport("feuillet.report.info")
	pr := meta.InspectPDF(d)
	kv := [][2]string{{c.T("feuillet.col.file"), path}, {c.T("feuillet.col.size"), human(c, len(d.Data()))},
		{c.T("feuillet.s.pages"), fmt.Sprint(pr.Pages)}, {c.T("feuillet.s.revisions"), fmt.Sprint(pr.Revisions)}}
	if d.Encrypted() {
		algo, perms, owner := d.EncryptionInfo()
		kv = append(kv, [2]string{c.T("feuillet.s.encryption"), fmt.Sprintf("%s (P=%d%s)", algo, perms, map[bool]string{true: ", " + c.T("feuillet.s.owner"), false: ""}[owner])})
	}
	if ps := d.Pages(); len(ps) > 0 {
		mb := ps[0].MediaBox
		kv = append(kv, [2]string{c.T("feuillet.s.format"), fmt.Sprintf("%.0f × %.0f mm", math.Abs(mb[2]-mb[0])*25.4/72, math.Abs(mb[3]-mb[1])*25.4/72)})
	}
	keys := make([]string, 0, len(pr.Info))
	for k := range pr.Info {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		kv = append(kv, [2]string{k, pr.Info[k]})
	}
	r.Sections = append(r.Sections, report.Section{ID: "info", Title: filepath.Base(path), KV: kv})
	fr := meta.InspectBytes(path, d.Data())
	if password != "" { // analyse du document déchiffré
		fr = meta.FileReport{Path: path, Kind: "pdf", PDF: pr}
	}
	for _, is := range fr.Issues {
		r.Add(report.Finding{Code: "feuillet.issue." + is.Code, Severity: riskSeverity(is.Risk), Title: issueText(c, is)})
	}
	if len(r.Findings) == 0 {
		r.Add(report.Finding{Code: "feuillet.info.ok", Severity: report.SevOK, Title: c.T("feuillet.info.ok", pr.Pages)})
	}
	return r, nil
}

// VerifyReport vérifie les signatures électroniques d'un PDF.
func VerifyReport(c *app.Context, path, password string) (*report.Report, []sigcheck.Result, error) {
	d, err := openPDF(c, path, password)
	if err != nil {
		return nil, nil, err
	}
	r := c.NewReport("feuillet.report.verify")
	store := trust.EU()
	res := sigcheck.Verify(d, store)
	r.Databases = append(r.Databases, report.Database{Name: c.T("feuillet.db.eutl"), Version: store.Generated, License: "EU / CC-BY 4.0"})
	if len(res) == 0 {
		r.Add(report.Finding{Code: "feuillet.sig.none", Severity: report.SevInfo, Title: c.T("feuillet.sig.none")})
		return r, res, nil
	}
	for i, s := range res {
		subject := s.Signer
		if s.Kind == "doc-timestamp" {
			subject = c.T("feuillet.sig.doctimestamp")
		}
		sum := s.Summary()
		sev := map[string]report.Severity{"invalid": report.SevCritical, "intact-untrusted": report.SevWarning,
			"intact-trusted-modified-after": report.SevWarning, "intact-trusted-revocation-unchecked": report.SevOK}[sum]
		f := report.Finding{Code: "feuillet.sig." + sum, Severity: sev, Subject: subject, Title: c.T("feuillet.sig." + sum),
			Detail: c.T("feuillet.sig.level."+s.Level) + " — " + c.T("feuillet.sig.revocation"), Source: s.Field,
			Evidence: map[string]string{"subfilter": s.SubFilter, "digest": s.DigestAlg, "key": s.KeyAlg}}
		if s.IntegrityError != "" {
			f.Detail += "\n" + s.IntegrityError
		}
		for _, p := range s.ChainProblems {
			f.Detail += "\n" + chainProblem(c, p)
		}
		if s.LaterRevisions > 0 {
			f.Remediation = c.T("feuillet.sig.later", s.LaterRevisions)
		}
		r.Add(f)
		kv := [][2]string{{c.T("feuillet.sig.signer"), s.Signer}}
		if s.SignerSerialNr != "" {
			kv = append(kv, [2]string{c.T("feuillet.sig.serial"), s.SignerSerialNr})
		}
		when := c.T("feuillet.sig.time." + s.TimeSource)
		if !s.SigningTime.IsZero() {
			when = s.SigningTime.Local().Format(time.DateTime) + " (" + when + ")"
		}
		kv = append(kv, [2]string{c.T("feuillet.sig.when"), when},
			[2]string{c.T("feuillet.sig.integrity"), c.T("feuillet.sig.integrity." + s.Integrity)},
			[2]string{c.T("feuillet.sig.whole"), yn(c, s.CoversWhole)},
			[2]string{c.T("feuillet.sig.trusted"), yn(c, s.ChainTrusted)},
			[2]string{c.T("feuillet.sig.validat"), yn(c, s.CertValidAtTime)},
			[2]string{c.T("feuillet.sig.levelk"), c.T("feuillet.sig.level." + s.Level)},
			[2]string{c.T("feuillet.sig.revk"), c.T("feuillet.sig.revocation")})
		if s.Anchor != nil {
			kv = append(kv, [2]string{c.T("feuillet.sig.anchor"), strings.TrimSpace(fmt.Sprintf("%s — %s %s (%s, %s)", s.Anchor.Service, s.Anchor.TSP, s.Anchor.Country, s.Anchor.Type, s.Anchor.Status))})
		}
		if s.TimeStamp != nil {
			kv = append(kv, [2]string{c.T("feuillet.sig.tsa"), fmt.Sprintf("%s — %s — %s", s.TimeStamp.TSA, s.TimeStamp.Time.Local().Format(time.DateTime), yn(c, s.TimeStamp.Valid))})
		}
		for _, w := range s.Weak {
			kv = append(kv, [2]string{c.T("feuillet.sig.weak"), tr(c, "feuillet.weak."+w, w)})
		}
		tbl := report.Table{Columns: []string{c.T("feuillet.sig.subject"), c.T("feuillet.sig.issuer"), c.T("feuillet.sig.validity")}}
		for _, ci := range s.Chain {
			tbl.Rows = append(tbl.Rows, []string{ci.Subject, ci.Issuer, ci.NotBefore.Format(time.DateOnly) + " → " + ci.NotAfter.Format(time.DateOnly)})
		}
		r.Sections = append(r.Sections, report.Section{ID: fmt.Sprintf("sig-%d", i+1), Title: fmt.Sprintf("%s %d — %s", c.T("feuillet.sig.n"), i+1, subject), KV: kv, Tables: []report.Table{tbl}})
	}
	r.Limits = append(r.Limits, c.T("feuillet.limit.revocation"), c.T("feuillet.limit.trust", store.Generated))
	return r, res, nil
}

func yn(c *app.Context, b bool) string {
	if b {
		return c.T("app.yes")
	}
	return c.T("app.no")
}

// PageTexts renvoie le texte de chaque page.
func PageTexts(d *pdf.Document) []string {
	var out []string
	for _, p := range d.Pages() {
		out = append(out, d.PageText(p))
	}
	return out
}

// TextReport extrait le texte (lecture seule).
func TextReport(c *app.Context, path, password string) (*report.Report, []string, error) {
	d, err := openPDF(c, path, password)
	if err != nil {
		return nil, nil, err
	}
	r := c.NewReport("feuillet.report.text")
	pages := PageTexts(d)
	empty := 0
	for i, t := range pages {
		if strings.TrimSpace(t) == "" {
			empty++
		}
		r.Sections = append(r.Sections, report.Section{ID: fmt.Sprintf("p%d", i+1), Title: c.T("feuillet.pages.n", i+1), Text: t})
	}
	sev := report.SevOK
	if empty > 0 {
		sev = report.SevInfo
	}
	r.Add(report.Finding{Code: "feuillet.text", Severity: sev, Title: c.T("feuillet.text.result", len(pages), empty)})
	if empty > 0 {
		r.Findings[0].Remediation = c.T("feuillet.text.scan")
	}
	return r, pages, nil
}

// Hit est une occurrence trouvée.
type Hit struct {
	File    string `json:"file"`
	Page    int    `json:"page"`
	Context string `json:"context"`
}

// SearchReport cherche un terme (insensible à la casse et aux accents) dans des PDF.
func SearchReport(c *app.Context, paths []string, password, term string) (*report.Report, []Hit, error) {
	if strings.TrimSpace(term) == "" {
		return nil, nil, app.Usagef("%s", c.T("feuillet.err.noterm"))
	}
	r := c.NewReport("feuillet.report.search")
	want := fold(term)
	var hits []Hit
	for _, p := range paths {
		d, err := openPDF(c, p, password)
		if err != nil {
			r.Add(report.Finding{Code: "feuillet.search.error", Severity: report.SevWarning, Subject: p, Title: err.Error()})
			continue
		}
		for i, t := range PageTexts(d) {
			for _, line := range strings.Split(t, "\n") {
				if strings.Contains(fold(line), want) {
					hits = append(hits, Hit{File: p, Page: i + 1, Context: strings.TrimSpace(line)})
				}
			}
		}
	}
	tbl := report.Table{Columns: []string{c.T("feuillet.col.file"), c.T("feuillet.col.page"), c.T("feuillet.col.context")}}
	for _, h := range hits {
		tbl.Rows = append(tbl.Rows, []string{h.File, fmt.Sprint(h.Page), h.Context})
	}
	sev := report.SevOK
	if len(hits) == 0 {
		sev = report.SevInfo
	}
	r.Add(report.Finding{Code: "feuillet.search", Severity: sev, Title: c.T("feuillet.search.result", len(hits), term)})
	r.Sections = append(r.Sections, report.Section{ID: "hits", Title: c.T("feuillet.s.hits"), Tables: []report.Table{tbl}})
	return r, hits, nil
}

// fold met en minuscules et retire les accents courants (recherche tolérante).
func fold(s string) string {
	s = strings.ToLower(s)
	return strings.NewReplacer("à", "a", "â", "a", "ä", "a", "á", "a", "é", "e", "è", "e", "ê", "e", "ë", "e", "î", "i", "ï", "i", "í", "i",
		"ô", "o", "ö", "o", "ó", "o", "ù", "u", "û", "u", "ü", "u", "ú", "u", "ç", "c", "ñ", "n", "œ", "oe", "æ", "ae", "ÿ", "y").Replace(s)
}
