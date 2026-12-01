package feuillet_test

import (
	"strings"
	"testing"

	"github.com/maxb1906/casse/feuillet"
	"github.com/maxb1906/socle/v2/app/edgegui"
	"github.com/maxb1906/socle/v2/uikit"
)

// NavigateToString est limité à 2 Mo par WebView2.
func TestFeuilletPageSize(t *testing.T) {
	p, err := edgegui.InlinePage(uikit.Merge(feuillet.Tool().Assets), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if len(p) > 1<<20 {
		t.Fatalf("page de %d octets : trop proche de la limite de 2 Mo", len(p))
	}
	p = edgegui.MarkHost(p)
	if !strings.Contains(p, "<head><script>window.__casseHost=true;") || strings.Contains(p, `src="`) || strings.Contains(p, `rel="stylesheet" href=`) || !strings.Contains(p, "function renderAssemble") || !strings.Contains(p, ".cx-btn") {
		t.Fatal("ressources non intégrées à la page")
	}
	t.Logf("page injectée : %d octets", len(p))
}
