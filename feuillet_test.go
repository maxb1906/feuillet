package feuillet

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/feuillet/internal/pdf"
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
)

func env(t *testing.T) string {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("FEUILLET_PASSWORD", "")
	dir := t.TempDir()
	for _, n := range []string{"simple.pdf", "type0.pdf", "aes256.pdf", "signed.pdf", "signed-tampered.pdf", "js-attach.pdf", "photo-gps.jpg", "alpha.png", "rapport.docx", "incremental.pdf"} {
		b, err := os.ReadFile(filepath.Join("internal", "testdata", n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func cli(t *testing.T, args ...string) (int, *report.Report, string) {
	t.Helper()
	var out, errb bytes.Buffer
	jp := filepath.Join(t.TempDir(), "r.json")
	code := app.RunCLI(Tool(), append(args, "--json", jp, "--lang", "fr"), strings.NewReader(""), &out, &errb)
	var r *report.Report
	if f, err := os.Open(jp); err == nil {
		r, _ = report.Parse(f)
		f.Close()
	}
	return code, r, out.String() + errb.String()
}

func hashes(t *testing.T, dir string) map[string][32]byte {
	m := map[string][32]byte{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		m[e.Name()] = sha256.Sum256(b)
	}
	return m
}

func pages(t *testing.T, p, pw string) int {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	d, err := pdf.Open(b, pw)
	if err != nil {
		t.Fatalf("%s : %v", p, err)
	}
	return len(d.Pages())
}

func code(r *report.Report, c string) bool {
	if r == nil {
		return false
	}
	for _, f := range r.Findings {
		if f.Code == c {
			return true
		}
	}
	return false
}

// Toutes les opérations, puis vérification qu'aucune source n'a changé.
func TestOpsNeverTouchSources(t *testing.T) {
	dir := env(t)
	before := hashes(t, dir)
	in := func(n string) string { return filepath.Join(dir, n) }
	runs := [][]string{
		{"merge", in("simple.pdf"), in("type0.pdf")},
		{"split", in("simple.pdf"), "--every", "1"},
		{"extract", in("simple.pdf"), "--pages", "3-2"},
		{"rotate", in("simple.pdf"), "--angle", "90"},
		{"images", in("photo-gps.jpg"), in("alpha.png")},
		{"encrypt", in("simple.pdf"), "--user-password", "secret"},
		{"decrypt", in("aes256.pdf"), "--password", "utilisateur"},
		{"watermark", in("simple.pdf"), "--text", "COPIE"},
		{"clean", in("js-attach.pdf"), in("photo-gps.jpg"), in("rapport.docx")},
		{"compress", in("type0.pdf"), in("photo-gps.jpg")},
		{"redact", in("simple.pdf"), "--preset", "rrn"},
		{"pdfa", in("simple.pdf")},
	}
	for _, a := range runs {
		c, r, out := cli(t, append(a, "--yes")...)
		if c > report.ExitWarnings || !code(r, "feuillet.done") {
			t.Fatalf("%v : code %d\n%s\n%+v", a, c, out, r)
		}
	}
	after := hashes(t, dir)
	for n, h := range before {
		if after[n] != h {
			t.Errorf("source modifiée : %s", n)
		}
	}
	// Sorties attendues, avec des noms libres.
	for _, n := range []string{"simple - fusion.pdf", "simple - partie 1.pdf", "simple - partie 3.pdf", "simple - extrait.pdf", "simple - pivoté.pdf",
		"photo-gps - images.pdf", "simple - protégé.pdf", "aes256 - non protégé.pdf", "simple - filigrane.pdf", "js-attach - nettoyé.pdf",
		"photo-gps - nettoyé.jpg", "rapport - nettoyé.docx", "type0 - compressé.pdf", "photo-gps - compressé.jpg", "simple - caviardé.pdf", "simple - PDF-A.pdf"} {
		if _, ok := after[n]; !ok {
			t.Errorf("sortie absente : %s", n)
		}
	}
	if pages(t, in("simple - fusion.pdf"), "") != pages(t, in("simple.pdf"), "")+pages(t, in("type0.pdf"), "") {
		t.Error("fusion : nombre de pages")
	}
	if pages(t, in("simple - protégé.pdf"), "secret") == 0 {
		t.Error("chiffrement")
	}
	if _, err := pdf.Open(mustRead(t, in("simple - protégé.pdf")), ""); err == nil {
		t.Error("PDF protégé ouvert sans mot de passe")
	}
	// Deuxième fusion : nom suivant, rien n'est écrasé.
	cli(t, "merge", in("simple.pdf"), in("type0.pdf"), "--yes")
	if _, err := os.Stat(in("simple - fusion (2).pdf")); err != nil {
		t.Error("nom libre non choisi :", err)
	}
	if hashes(t, dir)["simple - fusion.pdf"] != after["simple - fusion.pdf"] {
		t.Error("sortie précédente écrasée")
	}
}

func mustRead(t *testing.T, p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRefusals(t *testing.T) {
	dir := env(t)
	in := filepath.Join(dir, "simple.pdf")
	h := sha256.Sum256(mustRead(t, in))
	// Sortie = source : refus (usage).
	if c, _, _ := cli(t, "rotate", in, "--angle", "90", "-o", in, "--yes"); c != report.ExitUsage {
		t.Fatalf("sortie = source acceptée (%d)", c)
	}
	// Sortie existante : refus.
	exist := filepath.Join(dir, "type0.pdf")
	he := sha256.Sum256(mustRead(t, exist))
	if c, _, _ := cli(t, "rotate", in, "--angle", "90", "-o", exist, "--yes"); c != report.ExitUsage {
		t.Fatalf("écrasement accepté (%d)", c)
	}
	if sha256.Sum256(mustRead(t, in)) != h || sha256.Sum256(mustRead(t, exist)) != he {
		t.Fatal("fichier modifié")
	}
	// Simulation : rien n'est créé.
	n := len(hashes(t, dir))
	c, r, _ := cli(t, "watermark", in, "--text", "X", "--dry-run")
	if c != report.ExitRefused || !code(r, "feuillet.refused") || len(hashes(t, dir)) != n {
		t.Fatalf("dry-run : %d %+v", c, r) // contrat v2 : simulation sans exécution = 6, comme le socle
	}
	// Sans --yes ni terminal : refus, rien n'est créé.
	if c, r, _ := cli(t, "watermark", in, "--text", "X"); c != report.ExitRefused || !code(r, "feuillet.refused") || len(hashes(t, dir)) != n {
		t.Fatal("écriture sans confirmation")
	}
	// Mauvais mot de passe.
	if c, _, out := cli(t, "decrypt", filepath.Join(dir, "aes256.pdf"), "--password", "faux", "--yes"); c != report.ExitError || !strings.Contains(out, "mot de passe") {
		t.Fatalf("%d %s", c, out)
	}
	// Opération sans terme.
	if c, _, _ := cli(t, "redact", in, "--yes"); c == report.ExitOK {
		t.Fatal("caviardage sans terme accepté")
	}
}

func TestReadOnlyCommands(t *testing.T) {
	dir := env(t)
	in := func(n string) string { return filepath.Join(dir, n) }
	before := hashes(t, dir)
	if c, r, _ := cli(t, "verify", in("signed.pdf")); c > report.ExitWarnings || r == nil || len(r.Sections) == 0 {
		t.Fatalf("verify : %d %+v", c, r)
	}
	if c, r, _ := cli(t, "verify", in("signed-tampered.pdf")); c != report.ExitProblems || !code(r, "feuillet.sig.invalid") {
		t.Fatalf("verify altéré : %d %+v", c, r)
	}
	if _, r, _ := cli(t, "verify", in("simple.pdf")); !code(r, "feuillet.sig.none") {
		t.Fatal("verify sans signature")
	}
	c, r, _ := cli(t, "check", dir)
	if c != report.ExitWarnings && c != report.ExitProblems || !code(r, "feuillet.issue.gps") || !code(r, "feuillet.issue.javascript") {
		t.Fatalf("check : %d %+v", c, r)
	}
	if _, _, out := cli(t, "search", "registre", in("simple.pdf"), in("type0.pdf")); !strings.Contains(out, "simple.pdf:1:") {
		t.Fatalf("search : %s", out)
	}
	if _, _, out := cli(t, "text", in("simple.pdf")); !strings.Contains(out, "85.07.30-033.28") {
		t.Fatalf("text : %s", out)
	}
	if c, r, _ := cli(t, "info", in("aes256.pdf"), "--password", "utilisateur"); c > report.ExitWarnings || r.Sections[0].KV[2][1] == "" {
		t.Fatalf("info : %d %+v", c, r)
	}
	for n, h := range hashes(t, dir) {
		if before[n] != h {
			t.Errorf("fichier modifié par une commande en lecture seule : %s", n)
		}
	}
}

// Une copie d'un PDF protégé reste protégée.
func TestProtectionKept(t *testing.T) {
	dir := env(t)
	c, r, out := cli(t, "rotate", filepath.Join(dir, "aes256.pdf"), "--angle", "180", "--password", "utilisateur", "--yes")
	if c > report.ExitWarnings || !code(r, "feuillet.protection.kept") {
		t.Fatalf("%d %s", c, out)
	}
	p := filepath.Join(dir, "aes256 - pivoté.pdf")
	if _, err := pdf.Open(mustRead(t, p), ""); err == nil {
		t.Fatal("copie non protégée")
	}
	if pages(t, p, "utilisateur") == 0 {
		t.Fatal("copie illisible")
	}
}

func TestGUIMethods(t *testing.T) {
	dir := env(t)
	tool := Tool()
	b := app.NewBridge(tool, nil, func(string, any) {})
	t.Cleanup(func() { _ = b.Close() })
	res, err := b.CallJSON(t.Context(), "files.inspect", `{"paths":["`+filepath.ToSlash(filepath.Join(dir, "aes256.pdf"))+`","`+filepath.ToSlash(filepath.Join(dir, "type0.pdf"))+`"]}`)
	if err != nil || !strings.Contains(res, `"locked":true`) || !strings.Contains(res, `"pages":1`) {
		t.Fatal(res, err)
	}
	if res, err := b.CallJSON(t.Context(), "ocr.status", `{}`); err != nil || !strings.Contains(res, `"found"`) {
		t.Fatal(res, err)
	}
}

func TestDynamicKeys(t *testing.T) {
	l := i18n.For("nl")
	var keys []string
	for _, o := range Ops {
		keys = append(keys, "feuillet.op."+o, "feuillet.suffix."+o, "feuillet.report."+o, "feuillet.cmd."+o)
	}
	for _, k := range []string{"check", "info", "verify", "text", "search"} {
		keys = append(keys, "feuillet.report."+k, "feuillet.cmd."+k)
	}
	for _, k := range []string{"attachment", "author", "comments", "custom_properties", "embedded", "encrypted", "gps", "hidden_layers", "hidden_sheet", "hidden_slides", "javascript", "macros", "revisions", "signed"} {
		keys = append(keys, "feuillet.issue."+k)
	}
	for _, k := range []string{"invalid", "intact-untrusted", "intact-trusted-modified-after", "intact-trusted-revocation-unchecked",
		"level.qes", "level.qualified-cert", "level.advanced", "level.unknown", "time.timestamp", "time.claimed", "time.none",
		"integrity.ok", "integrity.modified", "integrity.error"} {
		keys = append(keys, "feuillet.sig."+k)
	}
	for _, k := range []string{"actions", "annotation-flags", "annotations", "encryption", "javascript-embedded", "lzw", "output-intent", "xmp"} {
		keys = append(keys, "feuillet.pdfa.fix."+k)
	}
	for _, k := range []string{"font-not-embedded", "cmyk"} {
		keys = append(keys, "feuillet.pdfa.remain."+k, "feuillet.pdfa.remain."+k+".fix")
	}
	for _, k := range keys {
		if l.T(k) == k {
			t.Errorf("clé absente : %s", k)
		}
	}
}

func TestLocales(t *testing.T) {
	if m := i18n.Default.Missing(); len(m) > 0 {
		t.Fatal(m)
	}
	if m := i18n.Default.FormatMismatch(); len(m) > 0 {
		t.Fatal(m)
	}
}

// TestGerman : l'allemand est annoncé et utilisé (catalogue complet).
func TestGerman(t *testing.T) {
	var out, errb bytes.Buffer
	c := app.RunCLI(Tool(), []string{"--lang", "de", "--help"}, nil, &out, &errb)
	if c != report.ExitOK || !strings.Contains(out.String(), "Seiten drehen") {
		t.Fatalf("%d %s %s", c, out.String(), errb.String())
	}
	if l := i18n.Default.Languages(); len(l) != 4 || l[3] != "de" {
		t.Fatalf("langues annoncées : %v", l)
	}
}
