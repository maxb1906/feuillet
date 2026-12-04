// Package feuillet est l'outil PDF et bureautique hors ligne de la suite
// Casse (cadrage §5.4). Garanties : aucune pile réseau dans l'arbre de
// dépendances (contrôlé par tools/zeronet), aucun fichier source modifié
// ni écrasé (toute sortie est un nouveau fichier, écrit via pkg/safety).
package feuillet

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/maxb1906/feuillet/internal/form"
	_ "github.com/maxb1906/feuillet/internal/loc" // catalogues
	"github.com/maxb1906/feuillet/internal/meta"
	"github.com/maxb1906/feuillet/internal/ops"
	"github.com/maxb1906/feuillet/internal/pdf"
	"github.com/maxb1906/feuillet/internal/sign"
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/safety"
)

//go:embed frontend
var frontend embed.FS

// Tool renvoie la définition de Feuillet.
func Tool() *app.Tool {
	fe, _ := fs.Sub(frontend, "frontend")
	cmds := []app.Command{
		{Name: "info", Summary: "feuillet.cmd.info", Usage: "<fichier.pdf> [--password MDP]", Run: cmdInfo},
		{Name: "check", Summary: "feuillet.cmd.check", Usage: "<fichiers|dossiers…> [--recursive]", Run: cmdCheck},
		{Name: "verify", Summary: "feuillet.cmd.verify", Usage: "<fichier.pdf>", Run: cmdVerify},
		{Name: "text", Summary: "feuillet.cmd.text", Usage: "<fichier.pdf>", Run: cmdText},
		{Name: "compare", Summary: "feuillet.cmd.compare", Usage: "<a.pdf> <b.pdf> [--html rapport.html] [--json rapport.json]", Run: cmdCompare},
		{Name: "search", Summary: "feuillet.cmd.search", Usage: "<terme> <fichiers.pdf…>", Run: cmdSearch},
		{Name: "merge", Summary: "feuillet.cmd.merge", Usage: "<a.pdf> <b.pdf>… [-o sortie.pdf]", Run: jobCmd("merge")},
		{Name: "split", Summary: "feuillet.cmd.split", Usage: "<fichier.pdf> [--every N | --ranges \"1-3;4-9\"] [-o dossier]", Run: jobCmd("split")},
		{Name: "extract", Summary: "feuillet.cmd.extract", Usage: "<fichier.pdf> --pages 1-3,7 [-o sortie.pdf]", Run: jobCmd("extract")},
		{Name: "rotate", Summary: "feuillet.cmd.rotate", Usage: "<fichier.pdf> --angle 90|180|270 [--pages …]", Run: jobCmd("rotate")},
		{Name: "images", Summary: "feuillet.cmd.images", Usage: "<images…> [--page-size auto|A4|Letter] [-o sortie.pdf]", Run: jobCmd("images")},
		{Name: "encrypt", Summary: "feuillet.cmd.encrypt", Usage: "<fichier.pdf> --user-password MDP [--owner-password MDP] [--no-print] [--no-copy] [--no-modify]", Run: jobCmd("encrypt")},
		{Name: "decrypt", Summary: "feuillet.cmd.decrypt", Usage: "<fichier.pdf> --password MDP", Run: jobCmd("decrypt")},
		{Name: "watermark", Summary: "feuillet.cmd.watermark", Usage: "<fichier.pdf> --text \"COPIE\" [--under] [--opacity 0.25]", Run: jobCmd("watermark")},
		{Name: "clean", Summary: "feuillet.cmd.clean", Usage: "<fichiers…> [--keep-comments] [--keep-attachments] [--keep-forms]", Run: jobCmd("clean")},
		{Name: "compress", Summary: "feuillet.cmd.compress", Usage: "<fichiers…> [--dpi 150] [--quality 75] [--max-dim 2000]", Run: jobCmd("compress")},
		{Name: "redact", Summary: "feuillet.cmd.redact", Usage: "<fichier.pdf> [--term T]… [--regex R]… [--preset rrn,iban,email,phone]", Run: jobCmd("redact")},
		{Name: "convert", Summary: "feuillet.cmd.convert", Usage: "<documents Office…> [-o sortie.pdf|dossier] [--soffice chemin]", Run: jobCmd("convert")},
		{Name: "sign", Summary: "feuillet.cmd.sign", Usage: "<fichier.pdf> [--raison …] [--lieu …] [--cert empreinte] [-o sortie.pdf] | --list", Run: cmdSign},
		{Name: "form", Summary: "feuillet.cmd.form", Usage: "fields <fichier.pdf> | fill <fichier.pdf> --valeurs valeurs.json [-o sortie.pdf]", Run: cmdForm},
		{Name: "pdfa", Summary: "feuillet.cmd.pdfa", Usage: "<fichier.pdf>", Run: jobCmd("pdfa")},
		{Name: "ocr", Summary: "feuillet.cmd.ocr", Usage: "<fichier.pdf> [--tesseract chemin] [--lang-ocr fra,nld]", Run: jobCmd("ocr")},
	}
	return &app.Tool{ID: "feuillet", Suite: "feuillet", Contract: contract(), TitleKey: "feuillet.title", Assets: fe, Width: 1200, Height: 800, Offline: true,
		Commands: cmds, Methods: methods(),
		FileDrop: func(c *app.Context, paths []string) { c.Emit("feuillet:drop", paths) }}
}

// multi accumule un drapeau répétable (valeurs séparées par des virgules acceptées).
type multi []string

func (m *multi) String() string { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func splitList(m []string) []string {
	var out []string
	for _, v := range m {
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, x)
			}
		}
	}
	return out
}

func passwordFlag(f *flag.FlagSet) *string {
	return f.String("password", os.Getenv("FEUILLET_PASSWORD"), "mot de passe d'ouverture (ou variable FEUILLET_PASSWORD)")
}

func jobCmd(op string) func(c *app.Context, args []string) (*report.Report, error) {
	return func(c *app.Context, args []string) (*report.Report, error) {
		j := &Job{Op: op}
		f := flag.NewFlagSet(op, flag.ContinueOnError)
		f.StringVar(&j.Output, "o", "", "sortie")
		f.StringVar(&j.Output, "out", "", "sortie")
		pw := passwordFlag(f)
		f.StringVar(&j.Pages, "pages", "", "plages de pages")
		f.IntVar(&j.Angle, "angle", 0, "rotation")
		f.IntVar(&j.Every, "every", 0, "pages par fichier")
		var ranges, terms, regex, presets, langs multi
		f.Var(&ranges, "ranges", "plages séparées par ;")
		f.StringVar(&j.PageSize, "page-size", "A4", "format de page")
		f.Float64Var(&j.Margin, "margin", 0, "marge (pt)")
		f.StringVar(&j.UserPassword, "user-password", "", "mot de passe d'ouverture")
		f.StringVar(&j.OwnerPassword, "owner-password", "", "mot de passe propriétaire")
		f.StringVar(&j.Algorithm, "algo", "aes256", "aes256|aes128")
		f.BoolVar(&j.NoPrint, "no-print", false, "")
		f.BoolVar(&j.NoCopy, "no-copy", false, "")
		f.BoolVar(&j.NoModify, "no-modify", false, "")
		f.StringVar(&j.Text, "text", "", "texte du filigrane")
		f.Float64Var(&j.Opacity, "opacity", 0, "opacité")
		f.BoolVar(&j.Under, "under", false, "sous le contenu")
		f.BoolVar(&j.KeepComments, "keep-comments", false, "")
		f.BoolVar(&j.KeepAttachments, "keep-attachments", false, "")
		f.BoolVar(&j.KeepForms, "keep-forms", false, "")
		f.Float64Var(&j.DPI, "dpi", 0, "résolution cible")
		f.IntVar(&j.Quality, "quality", 0, "qualité JPEG")
		f.IntVar(&j.MaxDim, "max-dim", 0, "plus grand côté (images)")
		f.Var(&terms, "term", "terme à caviarder")
		f.Var(&regex, "regex", "expression régulière à caviarder")
		f.Var(&presets, "preset", "rrn,iban,email,phone")
		f.StringVar(&j.Tesseract, "tesseract", "", "chemin de tesseract.exe")
		f.Var(&langs, "lang-ocr", "langues OCR (fra,nld,deu,eng)")
		f.StringVar(&j.Soffice, "soffice", "", "chemin de soffice (LibreOffice)")
		rest, err := app.ParseFlags(f, args)
		if err != nil {
			return nil, err
		}
		j.Inputs, j.Password = rest, *pw
		for _, r := range ranges {
			j.Ranges = append(j.Ranges, strings.Split(r, ";")...)
		}
		j.Terms, j.Patterns, j.Presets, j.Langs = terms, regex, splitList(presets), splitList(langs)
		res, err := j.Run(c)
		if res != nil {
			if err == nil && refused(res.Report) {
				// Contrat v2 : confirmation refusée → code 6 (rapport conservé).
				err = safety.ErrRefused
			}
			return res.Report, err
		}
		return nil, err
	}
}

// refused indique si l'opération a été refusée à la confirmation.
func refused(r *report.Report) bool {
	if r == nil {
		return false
	}
	for _, f := range r.Findings {
		if f.Code == "feuillet.refused" {
			return true
		}
	}
	return false
}

func oneFile(c *app.Context, name string, args []string) (string, string, []string, error) {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	pw := passwordFlag(f)
	rest, err := app.ParseFlags(f, args)
	if err != nil {
		return "", "", nil, err
	}
	if len(rest) < 1 {
		return "", "", nil, app.Usagef("%s", c.T("feuillet.err.noinput"))
	}
	return rest[0], *pw, rest, nil
}

func cmdInfo(c *app.Context, args []string) (*report.Report, error) {
	p, pw, _, err := oneFile(c, "info", args)
	if err != nil {
		return nil, err
	}
	return InfoReport(c, p, pw)
}

func cmdVerify(c *app.Context, args []string) (*report.Report, error) {
	p, pw, _, err := oneFile(c, "verify", args)
	if err != nil {
		return nil, err
	}
	r, _, err := VerifyReport(c, p, pw)
	return r, err
}

func cmdText(c *app.Context, args []string) (*report.Report, error) {
	p, pw, _, err := oneFile(c, "text", args)
	if err != nil {
		return nil, err
	}
	r, pages, err := TextReport(c, p, pw)
	if err == nil && !c.Quiet {
		for i, t := range pages {
			fmt.Fprintf(c.Out, "--- %s ---\n%s", c.T("feuillet.pages.n", i+1), t)
		}
	}
	return r, err
}

func cmdSearch(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("search", flag.ContinueOnError)
	pw := passwordFlag(f)
	rest, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if len(rest) < 2 {
		return nil, app.Usagef("%s", c.T("feuillet.err.search.usage"))
	}
	r, hits, err := SearchReport(c, rest[1:], *pw, rest[0])
	if err == nil && !c.Quiet {
		for _, h := range hits {
			fmt.Fprintf(c.Out, "%s:%d: %s\n", h.File, h.Page, h.Context)
		}
	}
	return r, err
}

func cmdCheck(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("check", flag.ContinueOnError)
	rec := f.Bool("recursive", false, "sous-dossiers")
	rest, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if len(rest) == 0 {
		return nil, app.Usagef("%s", c.T("feuillet.err.noinput"))
	}
	r, _, err := CheckReport(c, rest, *rec)
	return r, err
}

// FileInfo résume un fichier déposé dans la GUI.
type FileInfo struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Size      int64  `json:"size"`
	Pages     int    `json:"pages"`
	Encrypted bool   `json:"encrypted"`
	Locked    bool   `json:"locked"` // mot de passe requis
	Error     string `json:"error,omitempty"`
}

func inspectFile(p, password string) FileInfo {
	fi := FileInfo{Path: p, Name: p[strings.LastIndexAny(p, `/\`)+1:]}
	st, err := os.Stat(p)
	if err != nil {
		fi.Error = err.Error()
		return fi
	}
	if st.IsDir() {
		fi.Kind = "folder"
		return fi
	}
	fi.Size = st.Size()
	if st.Size() > maxInput {
		fi.Kind, fi.Error = "autre", "> 1 Go"
		return fi
	}
	b, err := os.ReadFile(p)
	if err != nil {
		fi.Error = err.Error()
		return fi
	}
	fi.Kind = meta.Kind(b, p)
	if fi.Kind == "pdf" {
		d, err := pdf.Open(b, password)
		switch {
		case err == pdf.ErrPassword: //nolint:errorlint // sentinelle renvoyée telle quelle
			fi.Encrypted, fi.Locked = true, true
		case err != nil:
			fi.Error = err.Error()
		default:
			fi.Pages = len(d.Pages())
			fi.Encrypted = d.Encrypted()
		}
	}
	return fi
}

func methods() map[string]app.Method {
	type pathArgs struct {
		Path      string   `json:"path"`
		Paths     []string `json:"paths"`
		Password  string   `json:"password"`
		Term      string   `json:"term"`
		Recursive bool     `json:"recursive"`
	}
	decode := func(a json.RawMessage) (pathArgs, error) {
		var x pathArgs
		err := app.Decode(a, &x)
		return x, err
	}
	finish := func(c *app.Context, r *report.Report, extra map[string]any, err error) (any, error) {
		if err != nil {
			return nil, err
		}
		c.FinishReport(r)
		if extra == nil {
			extra = map[string]any{}
		}
		extra["report"] = r
		return extra, nil
	}
	return map[string]app.Method{
		"files.inspect": func(c *app.Context, a json.RawMessage) (any, error) {
			x, err := decode(a)
			if err != nil {
				return nil, err
			}
			out := []FileInfo{}
			for _, p := range x.Paths {
				out = append(out, inspectFile(p, x.Password))
			}
			return out, nil
		},
		"job.run": func(c *app.Context, a json.RawMessage) (any, error) {
			var j Job
			if err := app.Decode(a, &j); err != nil {
				return nil, err
			}
			res, err := j.Run(c)
			if err != nil {
				return nil, err
			}
			c.FinishReport(res.Report)
			return res, nil
		},
		"info": func(c *app.Context, a json.RawMessage) (any, error) {
			x, err := decode(a)
			if err != nil {
				return nil, err
			}
			r, err := InfoReport(c, x.Path, x.Password)
			return finish(c, r, nil, err)
		},
		"check": func(c *app.Context, a json.RawMessage) (any, error) {
			x, err := decode(a)
			if err != nil {
				return nil, err
			}
			r, files, err := CheckReport(c, x.Paths, x.Recursive)
			return finish(c, r, map[string]any{"files": files}, err)
		},
		"verify": func(c *app.Context, a json.RawMessage) (any, error) {
			x, err := decode(a)
			if err != nil {
				return nil, err
			}
			r, sigs, err := VerifyReport(c, x.Path, x.Password)
			return finish(c, r, map[string]any{"signatures": sigs}, err)
		},
		"text": func(c *app.Context, a json.RawMessage) (any, error) {
			x, err := decode(a)
			if err != nil {
				return nil, err
			}
			r, pages, err := TextReport(c, x.Path, x.Password)
			return finish(c, r, map[string]any{"pages": pages}, err)
		},
		"compare": func(c *app.Context, a json.RawMessage) (any, error) {
			x, err := decode(a)
			if err != nil {
				return nil, err
			}
			if len(x.Paths) != 2 {
				return nil, app.Usagef("%s", c.T("feuillet.err.two"))
			}
			r, _, err := CompareReport(c, x.Paths[0], x.Paths[1], x.Password)
			return finish(c, r, nil, err)
		},
		"form.fields": func(c *app.Context, a json.RawMessage) (any, error) {
			x, err := decode(a)
			if err != nil {
				return nil, err
			}
			r, fields, err := FieldsReport(c, x.Path, x.Password)
			if fields == nil {
				fields = []*form.Field{}
			}
			return finish(c, r, map[string]any{"fields": fields}, err)
		},
		"search": func(c *app.Context, a json.RawMessage) (any, error) {
			x, err := decode(a)
			if err != nil {
				return nil, err
			}
			r, hits, err := SearchReport(c, x.Paths, x.Password, x.Term)
			return finish(c, r, map[string]any{"hits": hits}, err)
		},
		"sign.list": func(c *app.Context, _ json.RawMessage) (any, error) {
			r, certs, err := CertsReport(c)
			if certs == nil {
				certs = []*sign.Cert{}
			}
			return finish(c, r, map[string]any{"certs": certs}, err)
		},
		"convert.status": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Path string `json:"path"`
			}
			_ = app.Decode(a, &x)
			p, err := ops.FindOffice(x.Path)
			if err != nil {
				return map[string]any{"found": false, "message": c.T("feuillet.convert.missing")}, nil //nolint:nilerr // absence du module : état, pas une erreur
			}
			return map[string]any{"found": true, "path": p}, nil
		},
		"ocr.status": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Path string `json:"path"`
			}
			_ = app.Decode(a, &x)
			t, err := ops.FindTesseract(x.Path)
			if err != nil {
				return map[string]any{"found": false, "message": c.T("feuillet.ocr.missing")}, nil //nolint:nilerr // absence du module : état, pas une erreur
			}
			return map[string]any{"found": true, "path": t.Path, "version": t.Version, "languages": t.Languages}, nil
		},
	}
}
