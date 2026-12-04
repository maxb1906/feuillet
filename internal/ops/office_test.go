//go:build !windows

package ops

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSoffice : script qui imite soffice (copie un PDF dans --outdir).
func fakeSoffice(t *testing.T, body string) string {
	p := filepath.Join(t.TempDir(), "soffice")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil { //nolint:gosec // script de test
		t.Fatal(err)
	}
	return p
}

func TestConvertToPDF(t *testing.T) {
	src := filepath.Join(t.TempDir(), "Rapport annuel.docx")
	_ = os.WriteFile(src, []byte("docx"), 0o600)
	tmp := t.TempDir()
	ok := fakeSoffice(t, `out=""; prev=""; for a in "$@"; do [ "$prev" = "--outdir" ] && out="$a"; prev="$a"; last="$a"; done
case "$1" in -env:UserInstallation=file:///*) ;; *) echo "profil absent"; exit 9;; esac
[ -f "${1#-env:UserInstallation=file://}/user/registrymodifications.xcu" ] || { echo "xcu absent"; exit 8; }
printf '%%PDF-1.7 converti' > "$out/document.pdf"`)
	b, err := ConvertToPDF(context.Background(), ok, src, tmp)
	if err != nil || !strings.HasPrefix(string(b), "%PDF-1.7") {
		t.Fatalf("%q %v", b, err)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("dossier temporaire laissé : %v", left)
	}
	if _, err := ConvertToPDF(context.Background(), fakeSoffice(t, "echo 'Error: source file could not be loaded'"), src, tmp); err == nil || !strings.Contains(err.Error(), "could not be loaded") {
		t.Errorf("échec : %v", err)
	}
	old := ConvertTimeout
	ConvertTimeout = 200 * time.Millisecond
	defer func() { ConvertTimeout = old }()
	if _, err := ConvertToPDF(context.Background(), fakeSoffice(t, "sleep 5"), src, tmp); err == nil || !strings.Contains(err.Error(), "interrompue") {
		t.Errorf("délai : %v", err)
	}
	t.Setenv("FEUILLET_SOFFICE", "")
	t.Setenv("PATH", t.TempDir())
	if _, err := FindOffice(""); !errors.Is(err, ErrNoOffice) {
		t.Errorf("absent : %v", err)
	}
	if p, err := FindOffice(ok); err != nil || p != ok {
		t.Errorf("configuré : %s %v", p, err)
	}
	if fileURL("/a b/é") != "file:///a%20b/%C3%A9" {
		t.Error(fileURL("/a b/é"))
	}
}
