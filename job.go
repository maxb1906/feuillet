package feuillet

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/maxb1906/feuillet/internal/form"
	"github.com/maxb1906/feuillet/internal/meta"
	"github.com/maxb1906/feuillet/internal/ops"
	"github.com/maxb1906/feuillet/internal/pdf"
	"github.com/maxb1906/feuillet/internal/redact"
	"github.com/maxb1906/feuillet/internal/sigcheck"
	"github.com/maxb1906/feuillet/internal/sign"
	"github.com/maxb1906/feuillet/internal/trust"
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/datadir"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/safety"
)

// Job décrit une transformation : mêmes paramètres en CLI et en GUI.
// Une tâche ne modifie jamais ses fichiers d'entrée : elle produit de
// nouveaux fichiers, écrits après simulation et confirmation.
type Job struct {
	Op       string   `json:"op"`
	Inputs   []string `json:"inputs"`
	Password string   `json:"password,omitempty"` // ouverture des PDF protégés
	Output   string   `json:"output,omitempty"`   // fichier (dossier pour split) ; vide = à côté de la source

	Pages  string   `json:"pages,omitempty"`  // plages « 1-3,5 »
	Angle  int      `json:"angle,omitempty"`  // rotate
	Every  int      `json:"every,omitempty"`  // split : N pages par fichier
	Ranges []string `json:"ranges,omitempty"` // split : une plage par fichier

	PageSize string  `json:"page_size,omitempty"` // images : auto, A4, Letter, A3, A5
	Margin   float64 `json:"margin,omitempty"`

	UserPassword  string `json:"user_password,omitempty"` // encrypt
	OwnerPassword string `json:"owner_password,omitempty"`
	Algorithm     string `json:"algorithm,omitempty"`
	NoPrint       bool   `json:"no_print,omitempty"`
	NoCopy        bool   `json:"no_copy,omitempty"`
	NoModify      bool   `json:"no_modify,omitempty"`

	Text    string  `json:"text,omitempty"` // watermark
	Opacity float64 `json:"opacity,omitempty"`
	Under   bool    `json:"under,omitempty"`

	KeepComments    bool `json:"keep_comments,omitempty"` // clean
	KeepAttachments bool `json:"keep_attachments,omitempty"`
	KeepForms       bool `json:"keep_forms,omitempty"`

	DPI     float64 `json:"dpi,omitempty"` // compress
	Quality int     `json:"quality,omitempty"`
	MaxDim  int     `json:"max_dim,omitempty"`

	Terms    []string `json:"terms,omitempty"` // redact
	Patterns []string `json:"patterns,omitempty"`
	Presets  []string `json:"presets,omitempty"`

	Tesseract string   `json:"tesseract,omitempty"` // ocr
	Langs     []string `json:"langs,omitempty"`

	Values map[string]string `json:"values,omitempty"` // fill : nom complet du champ → valeur

	Soffice string `json:"soffice,omitempty"` // convert : chemin de soffice (facultatif)

	Reason   string `json:"reason,omitempty"` // sign
	Location string `json:"location,omitempty"`
	Cert     string `json:"cert,omitempty"` // empreinte SHA-256 (ou préfixe) du certificat
}

// Ops : opérations en écriture disponibles.
var Ops = []string{"merge", "split", "extract", "rotate", "images", "encrypt", "decrypt", "watermark", "clean", "compress", "redact", "pdfa", "ocr", "fill", "convert", "sign"}

// Result est le bilan d'une tâche (GUI).
type Result struct {
	Report  *report.Report `json:"report"`
	Outputs []string       `json:"outputs"`
	Done    bool           `json:"done"`
}

type outFile struct {
	Path string
	Data []byte
	Note string // pages, compression…
	// make produit les données au moment de l'écriture, après la
	// confirmation (signature : le PIN n'est demandé qu'à ce moment).
	make func() ([]byte, error)
}

type input struct {
	Path string
	Data []byte
	Doc  *pdf.Document // nil si ce n'est pas un PDF
}

// maxInput limite la taille d'un fichier chargé en mémoire.
const maxInput = 1 << 30

var errExists = errors.New("existe déjà")

func samePath(a, b string) bool {
	a, _ = filepath.Abs(a)
	b, _ = filepath.Abs(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func (j *Job) load(c *app.Context, needPDF bool) ([]input, error) {
	if len(j.Inputs) == 0 {
		return nil, app.Usagef("%s", c.T("feuillet.err.noinput"))
	}
	var out []input
	for _, p := range j.Inputs {
		fi, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if fi.IsDir() {
			return nil, fmt.Errorf("%s : %s", p, c.T("feuillet.err.isdir"))
		}
		if fi.Size() > maxInput {
			return nil, fmt.Errorf("%s : %s", p, c.T("feuillet.err.toobig"))
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		in := input{Path: p, Data: b}
		if meta.Kind(b, p) == "pdf" {
			d, err := pdf.Open(b, j.Password)
			if errors.Is(err, pdf.ErrPassword) {
				return nil, fmt.Errorf("%s : %s", filepath.Base(p), c.T("feuillet.err.password"))
			}
			if err != nil {
				return nil, fmt.Errorf("%s : %w", filepath.Base(p), err)
			}
			in.Doc = d
		} else if needPDF {
			return nil, fmt.Errorf("%s : %s", filepath.Base(p), c.T("feuillet.err.notpdf"))
		}
		out = append(out, in)
	}
	return out, nil
}

// protect : une copie d'un PDF protégé reste protégée (même mot de passe),
// sauf pour « decrypt » et « encrypt » qui le décident explicitement.
func (j *Job) protect(ins []input) (pdf.WriteOptions, bool) {
	wo := pdf.WriteOptions{Compress: true}
	if j.Op == "decrypt" || j.Op == "encrypt" {
		return wo, false
	}
	for _, in := range ins {
		if in.Doc != nil && in.Doc.Encrypted() && j.Password != "" {
			wo.Encrypt = &pdf.EncryptOptions{UserPassword: j.Password, OwnerPassword: j.Password, Print: true, Modify: true, Copy: true, Annotate: true}
			return wo, true
		}
	}
	return wo, false
}

func base(p string) string { return strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)) }

// freeName renvoie un nom libre « nom.ext », « nom (2).ext »…
func freeName(dir, name, ext string, taken map[string]bool) string {
	for i := 1; ; i++ {
		n := name
		if i > 1 {
			n = fmt.Sprintf("%s (%d)", name, i)
		}
		p := filepath.Join(dir, n+ext)
		if _, err := os.Lstat(p); err != nil && !taken[strings.ToLower(p)] {
			taken[strings.ToLower(p)] = true
			return p
		}
	}
}

// destinations calcule les chemins de sortie : jamais une entrée, jamais un fichier existant.
func (j *Job) destinations(c *app.Context, ins []input, outs []outFile, ext string) error {
	taken := map[string]bool{}
	suffix := c.T("feuillet.suffix." + j.Op)
	dir := filepath.Dir(ins[0].Path)
	switch {
	case len(outs) > 1 && j.Output != "" || len(ins) > 1 && len(outs) == len(ins) && j.Output != "":
		// Plusieurs sorties : Output est un dossier (créé si besoin).
		if fi, err := os.Stat(j.Output); err == nil && !fi.IsDir() {
			return app.Usagef("%s : %s", j.Output, c.T("feuillet.err.notdir"))
		}
		dir = j.Output
	case len(outs) == 1 && j.Output != "":
		p := j.Output
		if filepath.Ext(p) == "" {
			p += ext
		}
		for _, in := range ins {
			if samePath(p, in.Path) {
				return app.Usagef("%s", c.T("feuillet.err.overwrite.input"))
			}
		}
		if _, err := os.Lstat(p); err == nil {
			return app.Usagef("%s : %s", p, c.T("feuillet.err.overwrite"))
		}
		outs[0].Path = p
		return nil
	}
	perInput := len(ins) > 1 && len(outs) == len(ins) && j.Op != "merge" && j.Op != "images"
	for i := range outs {
		d := dir
		name := base(ins[0].Path) + " - " + suffix
		if j.Op == "convert" { // rapport.docx → rapport.pdf
			name = base(ins[i].Path)
		}
		switch {
		case perInput:
			name = base(ins[i].Path) + " - " + suffix
			if j.Op == "convert" {
				name = base(ins[i].Path)
			}
			if j.Output == "" {
				d = filepath.Dir(ins[i].Path)
			}
		case len(outs) > 1:
			name = fmt.Sprintf("%s - %s %0*d", base(ins[0].Path), suffix, len(fmt.Sprint(len(outs))), i+1)
		}
		e := ext
		if outs[i].Path != "" { // extension imposée par le type (clean/compress d'image…)
			e = filepath.Ext(outs[i].Path)
		}
		outs[i].Path = freeName(d, name, e, taken)
	}
	return nil
}

// writeNew crée un fichier qui ne doit pas exister (O_EXCL) : Feuillet
// n'écrase jamais rien, même en cas de course avec un autre programme.
func writeNew(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s : %w", path, errExists)
		}
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(path) // fichier partiel créé par nous-mêmes
		return err
	}
	return f.Close()
}

// human formate une taille (Ko/Mo en français, KB/MB sinon).
func human(c *app.Context, n int) string {
	k, m, b := "KB", "MB", "B"
	if c != nil && c.L.Lang == "fr" {
		k, m, b = "Ko", "Mo", "o"
	}
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f %s", float64(n)/(1<<20), m)
	case n >= 1<<10:
		return fmt.Sprintf("%.0f %s", float64(n)/(1<<10), k)
	}
	return fmt.Sprintf("%d %s", n, b)
}

func pageCount(b []byte, pw string) int {
	d, err := pdf.Open(b, pw)
	if err != nil {
		return 0
	}
	return len(d.Pages())
}

// Run exécute la tâche : calcul en mémoire, puis plan d'écriture soumis à
// confirmation.
func (j *Job) Run(c *app.Context) (*Result, error) {
	known := false
	for _, o := range Ops {
		known = known || o == j.Op
	}
	if !known {
		return nil, app.Usagef("%s : %s", c.T("feuillet.err.op"), j.Op)
	}
	needPDF := j.Op != "images" && j.Op != "clean" && j.Op != "compress" && j.Op != "convert"
	ins, err := j.load(c, needPDF)
	if err != nil {
		return nil, err
	}
	wo, kept := j.protect(ins)
	r := c.NewReport("feuillet.report." + j.Op)
	outs, err := j.compute(c, ins, wo, r)
	if err != nil {
		return nil, err
	}
	if kept {
		r.Add(report.Finding{Code: "feuillet.protection.kept", Severity: report.SevInfo, Title: c.T("feuillet.protection.kept")})
	}
	ext := ".pdf"
	if err := j.destinations(c, ins, outs, ext); err != nil {
		return nil, err
	}
	pw := j.Password
	if j.Op == "encrypt" {
		pw = j.UserPassword
	}
	if j.Op == "decrypt" {
		pw = ""
	}
	for i := range outs {
		if filepath.Ext(outs[i].Path) == ".pdf" {
			if n := pageCount(outs[i].Data, pw); n > 0 {
				pg := c.T("feuillet.pages", n)
				if outs[i].Note == "" {
					outs[i].Note = pg
				} else {
					outs[i].Note = pg + " · " + outs[i].Note
				}
			}
		}
	}
	p := safety.New("feuillet", c.T("feuillet.plan", c.T("feuillet.op."+j.Op)))
	for i := range outs {
		o := &outs[i]
		p.Add(safety.Action{ID: "feuillet.write", Description: c.T("feuillet.write.new"), Target: o.Path,
			Simulate: func(context.Context) ([]string, error) {
				if o.make != nil {
					return []string{o.Note}, nil
				}
				if o.Note == "" {
					return []string{human(c, len(o.Data))}, nil
				}
				return []string{human(c, len(o.Data)) + " · " + o.Note}, nil
			},
			Run: func(context.Context) error {
				if o.make != nil {
					b, err := o.make()
					if err != nil {
						return err
					}
					o.Data = b
				}
				return writeNew(o.Path, o.Data)
			}})
	}
	res, err := safety.Execute(c, p, c.Confirm, c.Journal)
	out := &Result{Report: r}
	tbl := report.Table{Columns: []string{c.T("feuillet.col.file"), c.T("feuillet.col.size"), c.T("feuillet.col.detail")}}
	for _, o := range outs {
		tbl.Rows = append(tbl.Rows, []string{o.Path, human(c, len(o.Data)), o.Note})
	}
	var kv [][2]string
	for i, in := range ins {
		k := ""
		if i == 0 {
			k = c.T("feuillet.s.sources")
		}
		kv = append(kv, [2]string{k, in.Path})
	}
	r.Sections = append(r.Sections, report.Section{ID: "outputs", Title: c.T("feuillet.s.operation"), KV: kv, Tables: []report.Table{tbl}})
	switch {
	case errors.Is(err, safety.ErrRefused):
		r.Add(report.Finding{Code: "feuillet.refused", Severity: report.SevInfo, Title: c.T("safety.refused")})
		return out, nil
	case err != nil:
		r.Add(report.Finding{Code: "feuillet.write.failed", Severity: report.SevProblem, Title: c.T("feuillet.write.failed"), Detail: err.Error()})
		return out, err
	}
	out.Done = res.Accepted && res.Failed == 0
	for _, o := range outs {
		out.Outputs = append(out.Outputs, o.Path)
	}
	r.Add(report.Finding{Code: "feuillet.done", Severity: report.SevOK, Title: c.T("feuillet.done", len(outs)), Subject: strings.Join(out.Outputs, ", ")})
	return out, nil
}

func (j *Job) compute(c *app.Context, ins []input, wo pdf.WriteOptions, r *report.Report) ([]outFile, error) {
	src := func(in input) ops.Source { return ops.Source{Name: base(in.Path), Doc: in.Doc} }
	one := func(b []byte, err error) ([]outFile, error) {
		if err != nil {
			return nil, err
		}
		return []outFile{{Data: b}}, nil
	}
	switch j.Op {
	case "merge":
		var srcs []ops.Source
		for _, in := range ins {
			srcs = append(srcs, src(in))
		}
		return one(ops.Merge(srcs, wo))
	case "extract":
		return one(ops.Extract(src(ins[0]), j.Pages, 0, true, wo))
	case "rotate":
		if j.Angle%90 != 0 || j.Angle == 0 {
			return nil, app.Usagef("%s", c.T("feuillet.err.angle"))
		}
		return one(ops.Rotate(src(ins[0]), j.Pages, j.Angle, wo))
	case "split":
		if j.Every <= 0 && len(j.Ranges) == 0 {
			j.Every = 1
		}
		parts, err := ops.Split(src(ins[0]), j.Every, j.Ranges, wo)
		if err != nil {
			return nil, err
		}
		var outs []outFile
		for _, b := range parts {
			outs = append(outs, outFile{Data: b})
		}
		return outs, nil
	case "images":
		var imgs []ops.ImageInput
		for _, in := range ins {
			k := meta.Kind(in.Data, in.Path)
			if k != "jpeg" && k != "png" {
				return nil, fmt.Errorf("%s : %s", filepath.Base(in.Path), c.T("feuillet.err.notimage"))
			}
			imgs = append(imgs, ops.ImageInput{Name: filepath.Base(in.Path), Data: in.Data})
		}
		return one(ops.ImagesToPDF(imgs, ops.ImageOptions{PageSize: j.PageSize, Margin: j.Margin}))
	case "encrypt":
		if j.UserPassword == "" && j.OwnerPassword == "" {
			return nil, app.Usagef("%s", c.T("feuillet.err.nopassword"))
		}
		owner := j.OwnerPassword
		if owner == "" {
			owner = j.UserPassword
		}
		wo.Encrypt = &pdf.EncryptOptions{UserPassword: j.UserPassword, OwnerPassword: owner, Algorithm: j.Algorithm,
			Print: !j.NoPrint, Copy: !j.NoCopy, Modify: !j.NoModify, Annotate: !j.NoModify}
		if j.UserPassword == "" {
			r.Add(report.Finding{Code: "feuillet.encrypt.nouser", Severity: report.SevWarning, Title: c.T("feuillet.encrypt.nouser")})
		}
		return one(ops.Rewrite(src(ins[0]), wo))
	case "decrypt":
		if !ins[0].Doc.Encrypted() {
			r.Add(report.Finding{Code: "feuillet.decrypt.none", Severity: report.SevInfo, Title: c.T("feuillet.decrypt.none")})
		}
		return one(ops.Rewrite(src(ins[0]), wo))
	case "watermark":
		if strings.TrimSpace(j.Text) == "" {
			return nil, app.Usagef("%s", c.T("feuillet.err.notext"))
		}
		return one(ops.Watermark(src(ins[0]), ops.WatermarkOptions{Text: j.Text, Opacity: j.Opacity, Angle: -1, Color: [3]float64{0.8, 0, 0}, Under: j.Under, Pages: j.Pages}, wo))
	case "clean":
		return j.clean(c, ins, wo, r)
	case "compress":
		return j.compress(c, ins, wo, r)
	case "redact":
		b, st, err := redact.Redact(ins[0].Doc, redact.Options{Terms: j.Terms, Patterns: j.Patterns, Presets: j.Presets}, wo)
		if err != nil {
			return nil, err
		}
		redactFindings(c, r, st)
		if st.Matches == 0 {
			return nil, errors.New(c.T("feuillet.redact.nomatch"))
		}
		return []outFile{{Data: b, Note: c.T("feuillet.redact.note", st.Matches)}}, nil
	case "fill":
		return j.fill(c, ins[0], r)
	case "convert":
		return j.convert(c, ins, r)
	case "sign":
		return j.sign(c, ins[0], r)
	case "pdfa":
		b, rep, err := ops.ToPDFA2B(src(ins[0]))
		if err != nil {
			return nil, err
		}
		pdfaFindings(c, r, rep)
		return []outFile{{Data: b, Note: "PDF/A-2b"}}, nil
	case "ocr":
		t, err := ops.FindTesseract(j.Tesseract)
		if err != nil {
			return nil, errors.New(c.T("feuillet.ocr.missing"))
		}
		b, st, err := ops.OCRPDF(c, t, src(ins[0]), j.Langs, wo, func(done, total int) {
			c.Emit("feuillet:progress", map[string]int{"done": done, "total": total})
		})
		if err != nil {
			return nil, err
		}
		sev := report.SevOK
		if st.Recognized == 0 {
			sev = report.SevWarning
		}
		r.Add(report.Finding{Code: "feuillet.ocr", Severity: sev, Title: c.T("feuillet.ocr.result", st.Recognized, st.Pages, st.Words),
			Detail: c.T("feuillet.ocr.detail", st.SkippedText, st.SkippedImg, t.Version)})
		r.Limits = append(r.Limits, c.T("feuillet.limit.ocr"))
		return []outFile{{Data: b, Note: c.T("feuillet.ocr.note", st.Words)}}, nil
	}
	return nil, app.Usagef("%s : %s", c.T("feuillet.err.op"), j.Op)
}

func (j *Job) clean(c *app.Context, ins []input, wo pdf.WriteOptions, r *report.Report) ([]outFile, error) {
	var outs []outFile
	for _, in := range ins {
		var b []byte
		var err error
		var removed []string
		ext := filepath.Ext(in.Path)
		switch meta.Kind(in.Data, in.Path) {
		case "pdf":
			b, err = meta.CleanPDF(in.Doc, meta.CleanOptions{RemoveComments: !j.KeepComments, RemoveAttachments: !j.KeepAttachments, RemoveJavaScript: true, RemoveForms: !j.KeepForms}, wo)
			ext = ".pdf"
		case "jpeg":
			b, err = meta.CleanJPEG(in.Data)
		case "png":
			b, err = meta.CleanPNG(in.Data)
		case "docx", "xlsx", "pptx":
			b, removed, err = meta.CleanOffice(in.Data)
		default:
			err = errors.New(c.T("feuillet.err.unsupported"))
		}
		if err != nil {
			return nil, fmt.Errorf("%s : %w", filepath.Base(in.Path), err)
		}
		before := meta.InspectBytes(in.Path, in.Data)
		after := meta.InspectBytes(in.Path, b)
		note := c.T("feuillet.clean.note", len(before.Issues), len(after.Issues))
		if len(removed) > 0 {
			note += " (" + strings.Join(removed, ", ") + ")"
		}
		for _, is := range after.Issues {
			r.Add(report.Finding{Code: "feuillet.clean.remaining", Severity: report.SevWarning, Subject: filepath.Base(in.Path),
				Title: c.T("feuillet.clean.remaining", issueText(c, is))})
		}
		outs = append(outs, outFile{Path: "x" + ext, Data: b, Note: note})
	}
	return outs, nil
}

func (j *Job) compress(c *app.Context, ins []input, wo pdf.WriteOptions, r *report.Report) ([]outFile, error) {
	var outs []outFile
	for _, in := range ins {
		switch meta.Kind(in.Data, in.Path) {
		case "pdf":
			b, st, err := ops.CompressPDF(ops.Source{Name: base(in.Path), Doc: in.Doc}, ops.PDFCompressOptions{TargetDPI: j.DPI, Quality: j.Quality}, wo)
			if err != nil {
				return nil, err
			}
			if len(b) >= len(in.Data) {
				r.Add(report.Finding{Code: "feuillet.compress.nogain", Severity: report.SevInfo, Subject: filepath.Base(in.Path), Title: c.T("feuillet.compress.nogain")})
			}
			outs = append(outs, outFile{Path: "x.pdf", Data: b, Note: c.T("feuillet.compress.note", human(c, len(in.Data)), human(c, len(b)), st.Resampled, st.Images)})
		case "jpeg", "png":
			format := "jpeg"
			ext := ".jpg"
			if meta.Kind(in.Data, in.Path) == "png" && j.Quality == 0 {
				format, ext = "png", ".png"
			}
			md := j.MaxDim
			if md == 0 {
				md = 2000
			}
			b, err := ops.CompressImage(in.Data, ops.ImageCompressOptions{MaxDim: md, Quality: j.Quality, Format: format})
			if err != nil {
				return nil, fmt.Errorf("%s : %w", filepath.Base(in.Path), err)
			}
			outs = append(outs, outFile{Path: "x" + ext, Data: b, Note: c.T("feuillet.compress.note.img", human(c, len(in.Data)), human(c, len(b)))})
		default:
			return nil, fmt.Errorf("%s : %s", filepath.Base(in.Path), c.T("feuillet.err.unsupported"))
		}
	}
	return outs, nil
}

func redactFindings(c *app.Context, r *report.Report, st *redact.Stats) {
	sev := report.SevOK
	if !st.Verified {
		sev = report.SevCritical
	}
	r.Add(report.Finding{Code: "feuillet.redact", Severity: sev, Title: c.T("feuillet.redact.result", st.Matches, st.Glyphs),
		Detail: c.T("feuillet.redact.detail", st.Images, st.Forms, st.Annotations)})
	if !st.Verified {
		r.Add(report.Finding{Code: "feuillet.redact.residual", Severity: report.SevCritical, Title: c.T("feuillet.redact.residual"), Detail: strings.Join(st.Residual, "\n")})
	} else {
		r.Add(report.Finding{Code: "feuillet.redact.verified", Severity: report.SevOK, Title: c.T("feuillet.redact.verified")})
	}
	tbl := report.Table{Columns: []string{c.T("feuillet.col.page"), c.T("feuillet.col.zone")}}
	for _, a := range st.Areas {
		tbl.Rows = append(tbl.Rows, []string{fmt.Sprint(a.Page), fmt.Sprintf("%.0f,%.0f – %.0f,%.0f  %s", a.Box.X0, a.Box.Y0, a.Box.X1, a.Box.Y1, a.Text)})
	}
	r.Sections = append(r.Sections, report.Section{ID: "redact", Title: c.T("feuillet.s.redact"), Tables: []report.Table{tbl}})
	r.Limits = append(r.Limits, c.T("feuillet.limit.redact"))
}

func pdfaFindings(c *app.Context, r *report.Report, rep *ops.PDFAReport) {
	var fixed []string
	for _, f := range rep.Fixed {
		fixed = append(fixed, c.T("feuillet.pdfa.fix."+f))
	}
	r.Add(report.Finding{Code: "feuillet.pdfa.fixed", Severity: report.SevInfo, Title: c.T("feuillet.pdfa.fixed"), Detail: strings.Join(fixed, " · ")})
	for _, x := range rep.Remaining {
		key, arg := x, ""
		if i := strings.IndexByte(x, ':'); i > 0 {
			key, arg = x[:i], x[i+1:]
		}
		title := c.T("feuillet.pdfa.remain." + key)
		if arg != "" {
			title = c.T("feuillet.pdfa.remain."+key, arg)
		}
		r.Add(report.Finding{Code: "feuillet.pdfa." + key, Severity: report.SevWarning, Title: title,
			Remediation: c.T("feuillet.pdfa.remain." + key + ".fix")})
	}
	if rep.Conformant {
		r.Add(report.Finding{Code: "feuillet.pdfa.ok", Severity: report.SevOK, Title: c.T("feuillet.pdfa.ok")})
	}
	r.Limits = append(r.Limits, c.T("feuillet.limit.pdfa"))
}

// fill remplit le formulaire (mise à jour incrémentale : signatures
// existantes conservées, mais signalées comme suivies d'une modification).
func (j *Job) fill(c *app.Context, in input, r *report.Report) ([]outFile, error) {
	if len(j.Values) == 0 {
		return nil, app.Usagef("%s", c.T("feuillet.err.novalues"))
	}
	if in.Doc.Encrypted() {
		return nil, errors.New(c.T("feuillet.err.encrypted.update"))
	}
	b, n, err := form.Fill(in.Doc, j.Values)
	var fe *form.FillError
	switch {
	case errors.As(err, &fe):
		for _, p := range fe.Problems {
			r.Add(report.Finding{Code: "feuillet.fill.rejected", Severity: report.SevProblem, Title: c.T("feuillet.fill.rejected"), Detail: p})
		}
		return nil, app.Usagef("%s", fe.Error())
	case errors.Is(err, form.ErrNoForm):
		return nil, errors.New(c.T("feuillet.form.none"))
	case errors.Is(err, form.ErrXFAOnly):
		return nil, errors.New(c.T("feuillet.form.xfa"))
	case err != nil:
		return nil, err
	}
	if len(sigcheck.Verify(in.Doc, trust.EU())) > 0 {
		r.Add(report.Finding{Code: "feuillet.fill.signed", Severity: report.SevWarning, Title: c.T("feuillet.fill.signed")})
	}
	r.Limits = append(r.Limits, c.T("feuillet.limit.fill"))
	return []outFile{{Data: b, Note: c.T("feuillet.fill.note", n)}}, nil
}

// convert : documents Office → PDF par LibreOffice (module facultatif, processus séparé).
func (j *Job) convert(c *app.Context, ins []input, r *report.Report) ([]outFile, error) {
	for _, in := range ins {
		if !ops.IsOffice(in.Path) {
			return nil, fmt.Errorf("%s : %s", filepath.Base(in.Path), c.T("feuillet.err.notoffice"))
		}
	}
	soffice, err := ops.FindOffice(j.Soffice)
	if err != nil {
		return nil, errors.New(c.T("feuillet.convert.missing"))
	}
	tmp := filepath.Join(datadir.Resolve("feuillet", app.DataDir), "tmp")
	var outs []outFile
	for i, in := range ins {
		c.Emit("feuillet:progress", map[string]int{"done": i, "total": len(ins)})
		b, err := ops.ConvertToPDF(c, soffice, in.Path, tmp)
		if err != nil {
			return nil, fmt.Errorf("%s : %w", filepath.Base(in.Path), err)
		}
		outs = append(outs, outFile{Data: b, Note: filepath.Base(in.Path)})
	}
	r.Limits = append(r.Limits, c.T("feuillet.limit.convert"))
	r.Databases = append(r.Databases, report.Database{Name: "LibreOffice", Version: soffice, License: "MPL-2.0"})
	return outs, nil
}

// openCredential ouvre le certificat de signature (remplacé dans les tests).
var openCredential = sign.Open

// sign : signature PAdES par la carte eID. Le certificat est choisi avant la
// confirmation ; le PIN est demandé par Windows au moment de l'écriture ; la
// signature produite est revérifiée avant d'écrire le fichier.
func (j *Job) sign(c *app.Context, in input, r *report.Report) ([]outFile, error) {
	if in.Doc.Encrypted() {
		return nil, errors.New(c.T("feuillet.err.encrypted.update"))
	}
	cred, cert, closeCred, err := openCredential(j.Cert)
	if err != nil {
		return nil, errors.New(signErrText(c, err))
	}
	subject := cert.Subject
	if cert.Serial != "" {
		subject += " · " + cert.Serial
	}
	r.Sections = append(r.Sections, report.Section{ID: "cert", Title: c.T("feuillet.sign.cert"),
		KV: [][2]string{{c.T("feuillet.sign.signer"), subject}, {c.T("feuillet.sign.issuer"), cert.Issuer}, {"SHA-256", cert.SHA256}}})
	r.Limits = append(r.Limits, c.T("feuillet.limit.sign"))
	doc := in.Doc
	return []outFile{{Note: c.T("feuillet.sign.note", subject), make: func() ([]byte, error) {
		defer closeCred()
		b, err := sign.Sign(doc, *cred, sign.Options{Reason: j.Reason, Location: j.Location, Name: cert.Subject})
		if err != nil {
			return nil, errors.New(signErrText(c, err))
		}
		d, err := pdf.Open(b, "")
		if err != nil {
			return nil, err
		}
		res := sigcheck.Verify(d, trust.EU())
		if len(res) == 0 || res[len(res)-1].Integrity != "ok" {
			return nil, errors.New(c.T("feuillet.sign.selfcheck"))
		}
		last := res[len(res)-1]
		sev := report.SevOK
		if !last.ChainTrusted {
			sev = report.SevInfo
		}
		r.Add(report.Finding{Code: "feuillet.sign.done", Severity: sev, Title: c.T("feuillet.sign.done", last.Signer), Detail: c.T("feuillet.sig.level." + last.Level)})
		return b, nil
	}}}, nil
}

func signErrText(c *app.Context, err error) string {
	for k, e := range map[string]error{"nocert": sign.ErrNoCert, "ambiguous": sign.ErrAmbiguous, "pin": sign.ErrPINWrong, "blocked": sign.ErrPINBlocked,
		"cancelled": sign.ErrCancelled, "nocard": sign.ErrNoCard, "unsupported": sign.ErrUnsupported, "toolarge": sign.ErrTooLarge} {
		if errors.Is(err, e) {
			return c.T("feuillet.sign.err." + k)
		}
	}
	return err.Error()
}
