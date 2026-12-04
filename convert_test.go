//go:build !windows

package feuillet

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/socle/v2/report"
)

func TestConvertCommand(t *testing.T) {
	dir := env(t)
	fake := filepath.Join(t.TempDir(), "soffice")
	pdfSrc, _ := filepath.Abs(filepath.Join("internal", "testdata", "simple.pdf"))
	_ = os.WriteFile(fake, []byte("#!/bin/sh\nprev=\"\"; for a in \"$@\"; do [ \"$prev\" = \"--outdir\" ] && out=\"$a\"; prev=\"$a\"; done\ncp '"+pdfSrc+"' \"$out/document.pdf\"\n"), 0o755) //nolint:gosec // script de test
	t.Setenv("FEUILLET_SOFFICE", fake)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	c, _, out := cli(t, "convert", filepath.Join(dir, "rapport.docx"), "--yes", "--data", t.TempDir())
	if c != report.ExitOK {
		t.Fatalf("convert : %d %s", c, out)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "rapport.pdf")); err != nil || !strings.HasPrefix(string(b), "%PDF") {
		t.Fatalf("rapport.pdf : %v", err)
	}
	if c, _, _ := cli(t, "convert", filepath.Join(dir, "simple.pdf"), "--yes"); c == report.ExitOK {
		t.Error("PDF accepté comme document Office")
	}
	t.Setenv("FEUILLET_SOFFICE", filepath.Join(t.TempDir(), "absent"))
	t.Setenv("PATH", t.TempDir())
	if c, _, out := cli(t, "convert", filepath.Join(dir, "rapport.docx"), "--yes"); c == report.ExitOK || !strings.Contains(out, "libreoffice") {
		t.Errorf("module absent : %d %s", c, out)
	}
}
