package pdf

import (
	"strings"
	"testing"
)

func TestExtractText(t *testing.T) {
	d := open(t, "simple.pdf", "")
	txt := d.PageText(d.Pages()[1])
	for _, want := range []string{"Page 2 de 3", "Numéro de registre national : 85.07.30-033.28", "Élève à Liège — 12,50 €"} {
		if !strings.Contains(txt, want) {
			t.Errorf("manque %q dans :\n%s", want, txt)
		}
	}
	lines := strings.Split(strings.TrimSpace(txt), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "Page 2") {
		t.Errorf("ordre des lignes : %q", lines)
	}
	t0 := open(t, "type0.pdf", "")
	txt0 := t0.PageText(t0.Pages()[0])
	// « ź » : reportlab le code 0 avec un ToUnicode vers U+0000 (pypdf extrait la même chose).
	for _, want := range []string{"Unicode : œuvre, Ærø, ∑ ≤ ≥, Łód", "Deuxième ligne de texte"} {
		if !strings.Contains(txt0, want) {
			t.Errorf("Type0 : manque %q dans %q", want, txt0)
		}
	}
	enc := open(t, "aes128.pdf", "utilisateur")
	if !strings.Contains(enc.PageText(enc.Pages()[2]), "Page 3 de 3") {
		t.Error("texte d'un document chiffré")
	}
	// Boîtes : les glyphes de « Page » sont à gauche de « 2 » et sur la même ligne de base.
	gs := d.PageGlyphs(d.Pages()[1])
	if len(gs) < 10 || gs[0].Box.X0 < 70 || gs[0].Box.X0 > 74 || gs[0].Y < 758 || gs[0].Y > 762 {
		t.Fatalf("position du premier glyphe : %+v", gs[0])
	}
}

func TestToUnicodeCMap(t *testing.T) {
	cm := []byte(`/CIDInit /ProcSet findresource begin 12 dict begin begincmap
1 begincodespacerange <0000> <FFFF> endcodespacerange
2 beginbfchar <0003> <0020> <0024> <00E9> endbfchar
1 beginbfrange <0010> <0012> <0041> endbfrange
1 beginbfrange <0020> <0021> [<0066006C> <00660069>] endbfrange
endcmap`)
	m, lens := parseCMap(cm)
	if m[3] != " " || m[0x24] != "é" || m[0x11] != "B" || m[0x20] != "fl" || m[0x21] != "fi" || lens[0] != 2 {
		t.Fatalf("%v %v", m, lens)
	}
}
