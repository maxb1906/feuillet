package ops

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ErrNoOffice : le module de conversion (LibreOffice) n'est pas présent.
var ErrNoOffice = errors.New("module de conversion absent : placer LibreOffice portable à côté de Feuillet (dossier « libreoffice »)")

// OfficeExts : formats convertibles en PDF.
var OfficeExts = []string{".docx", ".doc", ".odt", ".rtf", ".txt", ".xlsx", ".xls", ".ods", ".pptx", ".ppt", ".odp"}

// IsOffice indique un document convertible (selon l'extension).
func IsOffice(path string) bool {
	e := strings.ToLower(filepath.Ext(path))
	for _, x := range OfficeExts {
		if x == e {
			return true
		}
	}
	return false
}

// ConvertTimeout borne une conversion.
var ConvertTimeout = 120 * time.Second

// FindOffice cherche soffice : chemin configuré, variable FEUILLET_SOFFICE,
// dossier « libreoffice » à côté de l'exécutable (installation simple ou
// format PortableApps), LibreOffice installé, PATH. Rien n'est téléchargé.
func FindOffice(configured string) (string, error) {
	var cands []string
	if configured != "" {
		cands = append(cands, configured)
	}
	if e := os.Getenv("FEUILLET_SOFFICE"); e != "" {
		cands = append(cands, e)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Join(filepath.Dir(exe), "libreoffice")
		for _, sub := range []string{"program", filepath.Join("App", "libreoffice", "program")} {
			cands = append(cands, filepath.Join(dir, sub, "soffice.com"), filepath.Join(dir, sub, "soffice.exe"), filepath.Join(dir, sub, "soffice"))
		}
	}
	for _, pf := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if pf != "" {
			cands = append(cands, filepath.Join(pf, "LibreOffice", "program", "soffice.com"))
		}
	}
	if p, err := exec.LookPath("soffice"); err == nil {
		cands = append(cands, p)
	}
	for _, c := range cands {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() { //nolint:gosec // chemins candidats connus
			return c, nil
		}
	}
	return "", ErrNoOffice
}

// fileURL convertit un chemin absolu en URL file:/// (sans net/url : Feuillet
// n'importe aucun paquet réseau).
func fileURL(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	var b strings.Builder
	b.WriteString("file://")
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("/-._~:", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// profileXCU désactive dans le profil temporaire la recherche de mises à
// jour, le rapport de plantage et l'aide en ligne.
const profileXCU = `<?xml version="1.0" encoding="UTF-8"?>
<oor:items xmlns:oor="http://openoffice.org/2001/registry" xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
<item oor:path="/org.openoffice.Office.Jobs/Jobs/org.openoffice.Office.Jobs:Job['UpdateCheck']/Arguments"><prop oor:name="AutoCheckEnabled" oor:op="fuse"><value>false</value></prop></item>
<item oor:path="/org.openoffice.Office.Common/Misc"><prop oor:name="CrashReport" oor:op="fuse"><value>false</value></prop></item>
<item oor:path="/org.openoffice.Office.Common/Help"><prop oor:name="HelpRootURL" oor:op="fuse"><value></value></prop></item>
<item oor:path="/org.openoffice.Office.Common/Security/Scripting"><prop oor:name="MacroSecurityLevel" oor:op="fuse"><value>3</value></prop></item>
</oor:items>
`

// ConvertToPDF convertit un document Office en PDF avec soffice, dans un
// dossier temporaire de tmpRoot (profil LibreOffice jetable : rien dans
// %APPDATA%), supprimé à la fin. Macros désactivées (niveau très élevé).
func ConvertToPDF(ctx context.Context, soffice, input, tmpRoot string) ([]byte, error) {
	rnd := make([]byte, 6)
	_, _ = rand.Read(rnd)
	work := filepath.Join(tmpRoot, "convert-"+hex.EncodeToString(rnd))
	profile, in, out := filepath.Join(work, "profil"), filepath.Join(work, "in"), filepath.Join(work, "out")
	for _, d := range []string{filepath.Join(profile, "user"), in, out} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	defer func() { _ = os.RemoveAll(work) }()
	if err := os.WriteFile(filepath.Join(profile, "user", "registrymodifications.xcu"), []byte(profileXCU), 0o600); err != nil {
		return nil, err
	}
	// Copie de la source : aucun fichier verrou ni temporaire à côté de l'original.
	data, err := os.ReadFile(input) //nolint:gosec // fichier choisi par l'utilisateur
	if err != nil {
		return nil, err
	}
	name := "document" + strings.ToLower(filepath.Ext(input))
	if err := os.WriteFile(filepath.Join(in, name), data, 0o600); err != nil { //nolint:gosec // G703 : dossier temporaire créé par Feuillet
		return nil, err
	}
	abs, err := filepath.Abs(profile)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, ConvertTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, soffice, "-env:UserInstallation="+fileURL(abs), "--headless", "--invisible", "--norestore",
		"--nolockcheck", "--nodefault", "--nologo", "--convert-to", "pdf", "--outdir", out, filepath.Join(in, name))
	hideWindow(cmd)
	cmd.Dir = work
	cmd.WaitDelay = 2 * time.Second // un processus enfant qui garde la sortie ouverte ne bloque pas
	var outb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &outb, &outb
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("conversion interrompue après %s", ConvertTimeout)
	}
	pdfData, rerr := os.ReadFile(filepath.Join(out, "document.pdf"))
	if rerr != nil {
		msg := strings.TrimSpace(outb.String())
		if err != nil {
			return nil, fmt.Errorf("soffice : %w : %s", err, msg)
		}
		return nil, fmt.Errorf("soffice n'a produit aucun PDF : %s", msg)
	}
	if !bytes.HasPrefix(pdfData, []byte("%PDF-")) {
		return nil, errors.New("soffice : sortie qui n'est pas un PDF")
	}
	return pdfData, nil
}
