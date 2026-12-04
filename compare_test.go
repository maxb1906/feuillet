package feuillet

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/maxb1906/socle/v2/report"
)

func TestCompare(t *testing.T) {
	dir := env(t)
	in := func(n string) string { return filepath.Join(dir, n) }
	_ = os.WriteFile(in("copie.pdf"), mustRead(t, in("simple.pdf")), 0o600)
	if c, r, out := cli(t, "compare", in("simple.pdf"), in("copie.pdf")); c != report.ExitOK || !code(r, "feuillet.compare.same") {
		t.Fatalf("identiques : %d %s", c, out)
	}
	c, r, out := cli(t, "compare", in("simple.pdf"), in("type0.pdf"))
	if c != report.ExitWarnings || !code(r, "feuillet.compare.text") {
		t.Fatalf("différents : %d %s", c, out)
	}
	if c, r, _ := cli(t, "compare", in("simple.pdf"), in("signed.pdf")); c != report.ExitWarnings || !code(r, "feuillet.compare.sigs") {
		t.Fatalf("signatures : %d %+v", c, r)
	}
	if c, _, _ := cli(t, "compare", in("simple.pdf")); c != report.ExitUsage {
		t.Fatalf("un seul fichier : %d", c)
	}
	html := filepath.Join(t.TempDir(), "diff.html")
	if c, _, _ := cli(t, "compare", in("simple.pdf"), in("type0.pdf"), "--html", html); c != report.ExitWarnings {
		t.Fatal(c)
	}
	if _, err := os.Stat(html); err != nil {
		t.Fatal("rapport HTML absent")
	}
}
