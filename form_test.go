package feuillet

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/feuillet/internal/form"
	"github.com/maxb1906/feuillet/internal/pdf"
	"github.com/maxb1906/socle/v2/report"
)

func TestFormCommands(t *testing.T) {
	dir := env(t)
	src := filepath.Join(dir, "formulaire.pdf")
	_ = os.WriteFile(src, mustRead(t, filepath.Join("internal", "testdata", "formulaire.pdf")), 0o600)
	c, r, out := cli(t, "form", "fields", src)
	if c != report.ExitOK || !code(r, "feuillet.form.fields") || !strings.Contains(out, "adresse.rue") {
		t.Fatalf("fields : %d %s", c, out)
	}
	vals := filepath.Join(dir, "v.json")
	_ = os.WriteFile(vals, []byte(`{"nom": "Émile", "accord": true, "choix": "A"}`), 0o600)
	dst := filepath.Join(dir, "rempli.pdf")
	if c, _, out := cli(t, "form", "fill", src, "--valeurs", vals, "-o", dst, "--yes"); c != report.ExitOK {
		t.Fatalf("fill : %d %s", c, out)
	}
	d, err := pdf.Open(mustRead(t, dst), "")
	if err != nil {
		t.Fatal(err)
	}
	info, _ := form.Read(d)
	for _, f := range info.Fields {
		if f.Name == "nom" && f.Value != "Émile" || f.Name == "accord" && f.Value != "Oui" {
			t.Errorf("%s = %q", f.Name, f.Value)
		}
	}
	if !strings.HasPrefix(string(mustRead(t, dst)), string(mustRead(t, src))) {
		t.Error("mise à jour non incrémentale")
	}
	_ = os.WriteFile(vals, []byte(`{"inconnu": "x"}`), 0o600)
	if c, _, _ := cli(t, "form", "fill", src, "--valeurs", vals, "--yes"); c != report.ExitUsage {
		t.Fatalf("champ inconnu : %d", c)
	}
	if c, r, _ := cli(t, "form", "fields", filepath.Join(dir, "simple.pdf")); c != report.ExitOK || !code(r, "feuillet.form.none") {
		t.Fatalf("sans formulaire : %d", c)
	}
}
