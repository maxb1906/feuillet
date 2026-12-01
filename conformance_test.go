package feuillet_test

import (
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/suite/conformance"
)

// Conformité au contrat suite v2 (kit du socle) : manifeste, NDJSON,
// result.json v2, codes de sortie, aucune écriture hors --out/--data.
func TestSuiteConformance(t *testing.T) {
	exe := conformance.Build(t, "./cmd/feuillet", "")
	conformance.Test(t, conformance.Options{Command: []string{exe}, Tool: "feuillet", Deadline: 2 * time.Minute})
}
