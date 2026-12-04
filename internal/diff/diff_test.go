package diff

import (
	"strings"
	"testing"
)

func render(d []Line) string {
	var b strings.Builder
	for _, l := range d {
		b.WriteString([]string{" ", "-", "+"}[l.Kind] + l.Text + "\n")
	}
	return b.String()
}

func TestLines(t *testing.T) {
	a := strings.Split("a b c d e f", " ")
	b := strings.Split("a c d x e f g", " ")
	got := render(Lines(a, b))
	want := " a\n-b\n c\n d\n+x\n e\n f\n+g\n"
	if got != want {
		t.Fatalf("%q", got)
	}
	if d, ad := Changed(Lines(a, b)); d != 1 || ad != 2 {
		t.Fatal(d, ad)
	}
	if d, ad := Changed(Lines(a, a)); d+ad != 0 {
		t.Fatal("identiques")
	}
	if len(Lines(nil, []string{"x"})) != 1 {
		t.Fatal("vide")
	}
}
