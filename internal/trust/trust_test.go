package trust

import (
	"testing"
	"time"
)

func TestEUStore(t *testing.T) {
	s := EU()
	if s.Services < 1000 || s.Generated == "" {
		t.Fatalf("liste de confiance vide : %d", s.Services)
	}
	// Les racines eID belges doivent y figurer (Belgium Root CA4, service CA/QC).
	found := false
	for _, es := range s.bySHA {
		for _, e := range es {
			if e.svc.Country == "BE" && e.cert.Subject.CommonName == "Belgium Root CA4" {
				a, ok := s.Anchor(e.cert, time.Now())
				if ok && a.Type == "CA/QC" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("Belgium Root CA4 absente de la liste de confiance")
	}
}

func TestStatusAt(t *testing.T) {
	sv := &service{Status: "withdrawn", Since: "2020-01-01T00:00:00Z", History: [][2]string{{"granted", "2016-07-01T00:00:00Z"}}}
	if statusAt(sv, time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC)) != "granted" || statusAt(sv, time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)) != "withdrawn" {
		t.Fatal("historique")
	}
}
