//go:build linux

package ops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

// Faux tesseract : répond comme le vrai (version, langues, TSV).
const fakeTesseract = `#!/bin/sh
case "$1" in
--version) echo "tesseract 5.3.4 (factice)"; exit 0;;
--list-langs) printf 'List of available languages (2):\neng\nfra\n'; exit 0;;
esac
printf 'level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n'
printf '5\t1\t1\t1\t1\t1\t50\t50\t120\t30\t96.1\tFacture\n'
printf '5\t1\t1\t1\t1\t2\t180\t50\t60\t30\t95.0\tn°42\n'
`

func TestOCRWithFakeTesseract(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "tesseract")
	_ = os.WriteFile(exe, []byte(fakeTesseract), 0o755)
	tess, err := FindTesseract(exe)
	if err != nil || !strings.Contains(tess.Version, "5.3.4") || tess.Langs(nil) != "fra+eng" {
		t.Fatal(tess, err)
	}
	jpg, _ := os.ReadFile("../testdata/photo-gps.jpg")
	scan, _ := ImagesToPDF([]ImageInput{{"scan.jpg", jpg}}, ImageOptions{PageSize: "A4"})
	d, _ := pdf.Open(scan, "")
	mixed, _ := Merge([]Source{{Name: "a", Doc: d}, {Name: "b", Doc: open(t)}}, pdf.WriteOptions{})
	dm, _ := pdf.Open(mixed, "")
	out, st, err := OCRPDF(context.Background(), tess, Source{Doc: dm}, nil, pdf.WriteOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Recognized != 1 || st.SkippedText != 3 || st.Words != 2 {
		t.Fatalf("%+v", st)
	}
	r := reopen(t, out, "")
	if txt := r.PageText(r.Pages()[0]); !strings.Contains(txt, "Facture n°42") {
		t.Fatalf("couche texte : %q", txt)
	}
	if _, err := FindTesseract(filepath.Join(dir, "absent")); err == nil && os.Getenv("TESSERACT") == "" {
		// tesseract réel éventuellement présent dans le PATH : pas d'erreur attendue dans ce cas
		t.Log("tesseract trouvé dans le PATH")
	}
}

func open(t *testing.T) *pdf.Document {
	b, _ := os.ReadFile("../testdata/simple.pdf")
	d, err := pdf.Open(b, "")
	if err != nil {
		t.Fatal(err)
	}
	return d
}
