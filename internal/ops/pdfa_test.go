package ops

import (
	"bytes"
	"strings"
	"testing"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

func TestICC(t *testing.T) {
	p := SRGBProfile()
	if len(p) < 2000 || string(p[36:40]) != "acsp" || int(p[0])<<24|int(p[1])<<16|int(p[2])<<8|int(p[3]) != len(p) {
		t.Fatal("profil ICC invalide")
	}
}

func TestPDFA(t *testing.T) {
	b, rep, err := ToPDFA2B(src(t, "type0.pdf", ""))
	if err != nil {
		t.Fatal(err)
	}
	d := reopen(t, b, "")
	cat := d.Catalog()
	if _, ok := d.Resolve(cat["OutputIntents"]).(pdf.Array); !ok {
		t.Fatal("OutputIntent absent")
	}
	m := d.Resolve(cat["Metadata"]).(*pdf.Stream)
	if !bytes.Contains(m.Raw, []byte("<pdfaid:part>2</pdfaid:part>")) {
		t.Fatal("XMP PDF/A absent")
	}
	// type0.pdf : Vera incorporée, mais Helvetica (police /F1 de reportlab) ne l'est pas.
	if rep.Conformant || !strings.Contains(strings.Join(rep.Remaining, ","), "font-not-embedded:Helvetica") {
		t.Fatalf("%+v", rep)
	}
	// Chiffré + JavaScript : corrigés.
	_, rep2, err := ToPDFA2B(src(t, "aes128.pdf", "utilisateur"))
	if err != nil || !contains(rep2.Fixed, "encryption") {
		t.Fatalf("%+v %v", rep2, err)
	}
	_, rep3, _ := ToPDFA2B(src(t, "js-attach.pdf", ""))
	if !contains(rep3.Fixed, "actions") || !contains(rep3.Fixed, "javascript-embedded") {
		t.Fatalf("%+v", rep3)
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
