package ops

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

func src(t *testing.T, name, pw string) Source {
	b, err := os.ReadFile("../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	d, err := pdf.Open(b, pw)
	if err != nil {
		t.Fatal(err)
	}
	return Source{Name: name, Doc: d}
}

func reopen(t *testing.T, b []byte, pw string) *pdf.Document {
	d, err := pdf.Open(b, pw)
	if err != nil {
		t.Fatal(err)
	}
	if py := os.Getenv("CASSE_PDF_VERIFY"); py != "" {
		p := filepath.Join(t.TempDir(), "o.pdf")
		_ = os.WriteFile(p, b, 0o600)
		out, _ := exec.Command(py, "../../../tools/genpdfcorpus/verify.py", p, pw).Output()
		var r map[string]any
		_ = json.Unmarshal(out, &r)
		if r["fatal"] != nil || len(r["errors"].([]any)) > 0 || int(r["pages"].(float64)) != len(d.Pages()) {
			t.Fatalf("qpdf : %s", out)
		}
	}
	return d
}

func TestRanges(t *testing.T) {
	got, err := ParseRanges("1-3,5,8-", 9)
	if err != nil || len(got) != 6 || got[3] != 4 || got[5] != 8 {
		t.Fatal(got, err)
	}
	if got, _ := ParseRanges("3-1", 5); got[0] != 2 || got[2] != 0 {
		t.Fatal(got)
	}
	if got, _ := ParseRanges("z", 4); got[0] != 3 {
		t.Fatal(got)
	}
	if _, err := ParseRanges("12", 5); err == nil {
		t.Fatal("page hors document acceptée")
	}
}

func TestMergeExtractRotateSplit(t *testing.T) {
	a, b, c := src(t, "simple.pdf", ""), src(t, "type0.pdf", ""), src(t, "aes256.pdf", "utilisateur")
	out, err := Merge([]Source{a, b, c}, pdf.WriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d := reopen(t, out, "")
	if len(d.Pages()) != 7 || !strings.Contains(string(d.Contents(d.Pages()[3])), "Tf") {
		t.Fatalf("%d pages", len(d.Pages()))
	}
	if ol, ok := d.Resolve(d.Catalog()["Outlines"]).(pdf.Dict); !ok || ol["Count"] != int64(3) {
		t.Fatal("signets de fusion absents")
	}
	ex, err := Extract(a, "3,1", 0, true, pdf.WriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	e := reopen(t, ex, "")
	if len(e.Pages()) != 2 || !strings.Contains(string(e.Contents(e.Pages()[0])), "Page 3 de 3") || e.Info()["Author"].(pdf.String).Text() != "Jean Dupont" {
		t.Fatal("extraction")
	}
	rot, err := Rotate(a, "2", 90, pdf.WriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r := reopen(t, rot, "")
	if r.Pages()[0].Rotate != 0 || r.Pages()[1].Rotate != 90 {
		t.Fatal("rotation")
	}
	parts, err := Split(a, 2, nil, pdf.WriteOptions{})
	if err != nil || len(parts) != 2 || len(reopen(t, parts[1], "").Pages()) != 1 {
		t.Fatal("découpe")
	}
	enc, err := Rewrite(a, pdf.WriteOptions{Encrypt: &pdf.EncryptOptions{UserPassword: "x", Algorithm: "aes256"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(reopen(t, enc, "x").Pages()) != 3 {
		t.Fatal("chiffrement")
	}
	dec, err := Rewrite(c, pdf.WriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if dd := reopen(t, dec, ""); dd.Encrypted() {
		t.Fatal("déchiffrement")
	}
}
