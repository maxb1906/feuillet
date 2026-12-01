// Commande pecheck vérifie les exe produits : PE32+, sous-système GUI,
// architecture attendue, aucune section de packer (UPX), manifeste présent.
package main

import (
	"debug/pe"
	"fmt"
	"os"
	"strings"
)

func main() {
	bad := 0
	for _, p := range os.Args[1:] {
		if err := check(p); err != nil {
			fmt.Fprintf(os.Stderr, "✗ %s : %v\n", p, err)
			bad++
			continue
		}
		fmt.Printf("✓ %s\n", p)
	}
	if bad > 0 {
		os.Exit(1)
	}
}

func check(p string) error {
	f, err := pe.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	oh, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok {
		return fmt.Errorf("pas un PE32+")
	}
	if oh.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
		return fmt.Errorf("sous-système %d (GUI attendu)", oh.Subsystem)
	}
	want := map[string]uint16{"amd64": pe.IMAGE_FILE_MACHINE_AMD64, "arm64": pe.IMAGE_FILE_MACHINE_ARM64}
	for arch, m := range want {
		if strings.Contains(p, "windows-"+arch) && f.Machine != m {
			return fmt.Errorf("machine 0x%x pour %s", f.Machine, arch)
		}
	}
	hasRsrc := false
	for _, s := range f.Sections {
		n := strings.ToUpper(s.Name)
		if strings.HasPrefix(n, "UPX") || strings.Contains(n, "PACK") {
			return fmt.Errorf("section de packer %q", s.Name)
		}
		if s.Name == ".rsrc" {
			hasRsrc = true
		}
	}
	if !hasRsrc {
		return fmt.Errorf("aucune ressource (manifeste/icône/version) : lancer make winres")
	}
	return nil
}
