package redact

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

func open(t *testing.T, name string) *pdf.Document {
	b, _ := os.ReadFile("../testdata/" + name)
	d, err := pdf.Open(b, "")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestRedactRRN(t *testing.T) {
	d := open(t, "simple.pdf")
	out, st, err := Redact(d, Options{Presets: []string{"rrn"}, Terms: []string{"Liège"}}, pdf.WriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if st.Matches != 6 || !st.Verified || len(st.Residual) > 0 {
		t.Fatalf("%+v", st)
	}
	d2, err := pdf.Open(out, "")
	if err != nil {
		t.Fatal(err)
	}
	txt := d2.PageText(d2.Pages()[0])
	if strings.Contains(txt, "85.07.30") || strings.Contains(txt, "033.28") || strings.Contains(txt, "Liège") {
		t.Fatalf("texte encore présent :\n%s", txt)
	}
	if !strings.Contains(txt, "Numéro de registre national :") || !strings.Contains(txt, "Élève à") || !strings.Contains(txt, "12,50 €") {
		t.Fatalf("texte non visé supprimé :\n%s", txt)
	}
	// Aucune trace brute des chiffres dans le fichier (contenu recompressé : on décode les flux).
	for _, p := range d2.Pages() {
		if bytes.Contains(d2.Contents(p), []byte("85.07.30")) {
			t.Fatal("octets du numéro encore présents dans le contenu")
		}
	}
	if d2.Info()["Author"] != nil {
		t.Fatal("métadonnées conservées")
	}
	// Le texte après la zone garde sa position.
	g1 := d.PageGlyphs(d.Pages()[0])
	g2 := d2.PageGlyphs(d2.Pages()[0])
	last := func(gs []pdf.PlacedGlyph, s string) float64 {
		for _, g := range gs {
			if g.Text == s {
				return g.X
			}
		}
		return -1
	}
	if a, b := last(g1, "€"), last(g2, "€"); a < 0 || b < 0 || a-b > 0.01 || b-a > 0.01 {
		t.Fatalf("décalage du texte restant : %v → %v", a, b)
	}
}

func TestRedactImageAndType0(t *testing.T) {
	d := open(t, "type0.pdf")
	out, st, err := Redact(d, Options{Terms: []string{"œuvre"}}, pdf.WriteOptions{})
	if err != nil || !st.Verified || st.Matches != 1 {
		t.Fatalf("%+v %v", st, err)
	}
	d2, _ := pdf.Open(out, "")
	if txt := d2.PageText(d2.Pages()[0]); strings.Contains(txt, "œuvre") || !strings.Contains(txt, "Ærø") {
		t.Fatal(txt)
	}
	if _, _, err := Redact(d, Options{}, pdf.WriteOptions{}); err == nil {
		t.Fatal("caviardage sans terme accepté")
	}
}

func TestPresets(t *testing.T) {
	for k, s := range map[string]string{"rrn": "85.07.30-033.28", "iban": "BE68 5390 0754 7034", "email": "jean.dupont@hopital.be", "phone": "+32 4 123 45 67"} {
		res, _ := compile(Options{Presets: []string{k}})
		if !res[0].MatchString("x " + s + " y") {
			t.Errorf("%s ne reconnaît pas %q", k, s)
		}
	}
}

func TestPhoneVariants(t *testing.T) {
	res, _ := compile(Options{Presets: []string{"phone"}})
	for _, s := range []string{"04 123 45 67", "0470 12 34 56", "+32 470/12.34.56", "02-123-45-67"} {
		if !res[0].MatchString(s) {
			t.Errorf("%q", s)
		}
	}
}
