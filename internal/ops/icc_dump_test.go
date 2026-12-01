package ops

import (
	"os"
	"testing"
)

// TestDumpICC écrit le profil si CASSE_ICC_DUMP est défini (validation externe par littleCMS).
func TestDumpICC(t *testing.T) {
	if p := os.Getenv("CASSE_ICC_DUMP"); p != "" {
		_ = os.WriteFile(p, SRGBProfile(), 0o644)
	}
}
