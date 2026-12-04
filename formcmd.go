package feuillet

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/maxb1906/feuillet/internal/form"
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/safety"
)

// FieldsReport liste les champs d'un formulaire (lecture seule).
func FieldsReport(c *app.Context, path, password string) (*report.Report, []*form.Field, error) {
	d, err := openPDF(c, path, password)
	if err != nil {
		return nil, nil, err
	}
	r := c.NewReport("feuillet.report.fields")
	info, err := form.Read(d)
	switch {
	case errors.Is(err, form.ErrNoForm):
		r.Add(report.Finding{Code: "feuillet.form.none", Severity: report.SevInfo, Title: c.T("feuillet.form.none")})
		return r, nil, nil
	case errors.Is(err, form.ErrXFAOnly):
		r.Add(report.Finding{Code: "feuillet.form.xfa", Severity: report.SevWarning, Title: c.T("feuillet.form.xfa")})
		return r, nil, nil
	case err != nil:
		return nil, nil, err
	}
	t := report.Table{Columns: []string{c.T("feuillet.col.field"), c.T("feuillet.col.type"), c.T("feuillet.col.value"), c.T("feuillet.col.options")}}
	for _, f := range info.Fields {
		typ := c.T("feuillet.field." + f.Type)
		if f.ReadOnly {
			typ += " · " + c.T("feuillet.field.readonly")
		}
		if f.Required {
			typ += " · " + c.T("feuillet.field.required")
		}
		t.Rows = append(t.Rows, []string{f.Name, typ, f.Value, strings.Join(f.Options, ", ")})
	}
	r.Sections = append(r.Sections, report.Section{ID: "fields", Title: path, Tables: []report.Table{t}})
	r.Add(report.Finding{Code: "feuillet.form.fields", Severity: report.SevOK, Title: c.T("feuillet.form.fields", len(info.Fields))})
	if info.XFA {
		r.Add(report.Finding{Code: "feuillet.form.xfa-ignored", Severity: report.SevInfo, Title: c.T("feuillet.form.xfa-ignored")})
	}
	return r, info.Fields, nil
}

// cmdForm : « form fields <pdf> » et « form fill <pdf> --valeurs v.json ».
func cmdForm(c *app.Context, args []string) (*report.Report, error) {
	if len(args) == 0 {
		return nil, app.Usagef("%s", c.T("feuillet.err.formsub"))
	}
	switch args[0] {
	case "fields", "champs":
		p, pw, _, err := oneFile(c, "form fields", args[1:])
		if err != nil {
			return nil, err
		}
		r, fields, err := FieldsReport(c, p, pw)
		if err == nil && !c.Quiet {
			for _, f := range fields {
				fmt.Fprintf(c.Out, "%s\t%s\t%s\n", f.Name, f.Type, f.Value)
			}
		}
		return r, err
	case "fill", "remplir":
	default:
		return nil, app.Usagef("%s", c.T("feuillet.err.formsub"))
	}
	j := &Job{Op: "fill"}
	f := flag.NewFlagSet("form fill", flag.ContinueOnError)
	f.StringVar(&j.Output, "o", "", "sortie")
	f.StringVar(&j.Output, "out", "", "sortie")
	vals := f.String("valeurs", "", "fichier JSON {\"champ\": \"valeur\"}")
	f.StringVar(vals, "values", "", "")
	pw := passwordFlag(f)
	rest, err := app.ParseFlags(f, args[1:])
	if err != nil {
		return nil, err
	}
	if len(rest) != 1 || *vals == "" {
		return nil, app.Usagef("%s", c.T("feuillet.err.formsub"))
	}
	b, err := os.ReadFile(*vals)
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, app.Usagef("%s : %v", *vals, err)
	}
	j.Values = map[string]string{}
	for k, v := range raw {
		switch x := v.(type) {
		case string:
			j.Values[k] = x
		case bool:
			j.Values[k] = fmt.Sprint(x)
		case float64:
			j.Values[k] = fmt.Sprint(x)
		default:
			return nil, app.Usagef("%s : %s", *vals, k)
		}
	}
	j.Inputs, j.Password = rest, *pw
	res, err := j.Run(c)
	if res != nil {
		if err == nil && refused(res.Report) {
			err = safety.ErrRefused
		}
		return res.Report, err
	}
	return nil, err
}
