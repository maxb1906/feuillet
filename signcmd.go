package feuillet

import (
	"flag"
	"fmt"

	"github.com/maxb1906/feuillet/internal/sign"
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/safety"
)

// listCerts est remplacé dans les tests.
var listCerts = sign.List

// CertsReport liste les certificats de signature disponibles.
func CertsReport(c *app.Context) (*report.Report, []*sign.Cert, error) {
	r := c.NewReport("feuillet.report.certs")
	certs, err := listCerts()
	if err != nil {
		r.Add(report.Finding{Code: "feuillet.sign.unavailable", Severity: report.SevWarning, Title: signErrText(c, err)})
		return r, nil, nil
	}
	if len(certs) == 0 {
		r.Add(report.Finding{Code: "feuillet.sign.nocert", Severity: report.SevWarning, Title: c.T("feuillet.sign.err.nocert")})
		return r, certs, nil
	}
	t := report.Table{Columns: []string{c.T("feuillet.sign.signer"), c.T("feuillet.sign.issuer"), c.T("feuillet.sign.until"), "SHA-256"}}
	for _, x := range certs {
		t.Rows = append(t.Rows, []string{x.Subject + " " + x.Serial, x.Issuer, x.NotAfter.Format("2006-01-02"), x.SHA256})
	}
	r.Sections = append(r.Sections, report.Section{ID: "certs", Title: c.T("feuillet.report.certs"), Tables: []report.Table{t}})
	r.Add(report.Finding{Code: "feuillet.sign.certs", Severity: report.SevOK, Title: c.T("feuillet.sign.certs", len(certs))})
	return r, certs, nil
}

// cmdSign : « sign <pdf> [--raison …] [--lieu …] [--cert empreinte] [-o sortie.pdf] » ou « sign --list ».
func cmdSign(c *app.Context, args []string) (*report.Report, error) {
	j := &Job{Op: "sign"}
	f := flag.NewFlagSet("sign", flag.ContinueOnError)
	f.StringVar(&j.Output, "o", "", "sortie")
	f.StringVar(&j.Output, "out", "", "sortie")
	f.StringVar(&j.Reason, "raison", "", "raison de la signature")
	f.StringVar(&j.Reason, "reason", "", "")
	f.StringVar(&j.Location, "lieu", "", "lieu de la signature")
	f.StringVar(&j.Location, "location", "", "")
	f.StringVar(&j.Cert, "cert", "", "empreinte SHA-256 (ou début) du certificat")
	list := f.Bool("list", false, "lister les certificats de signature")
	rest, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if *list {
		r, certs, err := CertsReport(c)
		if err == nil && !c.Quiet {
			for _, x := range certs {
				fmt.Fprintf(c.Out, "%.16s\t%s\t%s\n", x.SHA256, x.Subject, x.NotAfter.Format("2006-01-02"))
			}
		}
		return r, err
	}
	if len(rest) != 1 {
		return nil, app.Usagef("%s", c.T("feuillet.err.noinput"))
	}
	j.Inputs = rest
	res, err := j.Run(c)
	if res != nil {
		if err == nil && refused(res.Report) {
			err = safety.ErrRefused
		}
		return res.Report, err
	}
	return nil, err
}
