package sigcheck

import (
	"encoding/pem"
	"os"
	"testing"
	"time"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
	"github.com/maxb1906/casse/feuillet/internal/pki"
)

func store(t *testing.T) pki.TrustStore {
	b, _ := os.ReadFile("../testdata/pki-root.pem")
	blk, _ := pem.Decode(b)
	c, err := pki.ParseCertificate(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return &pki.PoolStore{Certs: []*pki.Certificate{c}, Source: "test"}
}

func check(t *testing.T, name string, ts pki.TrustStore) []Result {
	b, err := os.ReadFile("../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	d, err := pdf.Open(b, "")
	if err != nil {
		t.Fatal(err)
	}
	return Verify(d, ts)
}

func TestSigned(t *testing.T) {
	ts := store(t)
	r := check(t, "signed.pdf", ts)
	if len(r) != 1 || r[0].Integrity != "ok" || !r[0].ChainTrusted || !r[0].CoversWhole || r[0].Signer != "Jean Dupont (Signature)" || r[0].Revocation != "not-checked" {
		t.Fatalf("%+v", r)
	}
	if len(r[0].Chain) != 3 || r[0].Level != "advanced" { // ancre locale non qualifiée
		t.Fatalf("chaîne %d niveau %s", len(r[0].Chain), r[0].Level)
	}
	if r[0].Summary() != "intact-trusted-revocation-unchecked" {
		t.Fatal(r[0].Summary())
	}
	// Sans magasin de confiance : intègre mais non approuvée.
	r = check(t, "signed.pdf", nil)
	if r[0].Integrity != "ok" || r[0].ChainTrusted {
		t.Fatal("chaîne approuvée sans ancre")
	}
	if e := check(t, "signed-ecdsa.pdf", ts); e[0].Integrity != "ok" || e[0].KeyAlg != "ECDSA P-256" || !e[0].ChainTrusted {
		t.Fatalf("%+v", e[0])
	}
}

func TestTamperedAndModified(t *testing.T) {
	ts := store(t)
	if r := check(t, "signed-tampered.pdf", ts); r[0].Integrity != "modified" {
		t.Fatalf("altération non détectée : %+v", r[0])
	}
	r := check(t, "signed-modified.pdf", ts)
	if r[0].Integrity != "ok" || r[0].CoversWhole || r[0].LaterRevisions < 1 || r[0].Summary() != "intact-trusted-modified-after" {
		t.Fatalf("%+v", r[0])
	}
	r2 := check(t, "signed-twice.pdf", ts)
	if len(r2) != 2 || r2[0].Integrity != "ok" || r2[1].Integrity != "ok" {
		t.Fatalf("%+v", r2)
	}
	whole := 0
	for _, x := range r2 {
		if x.CoversWhole {
			whole++
		}
	}
	if whole != 1 {
		t.Fatal("seule la dernière signature couvre tout le fichier")
	}
}

func TestTimeStamp(t *testing.T) {
	r := check(t, "signed-ts.pdf", store(t))
	if r[0].TimeStamp == nil || !r[0].TimeStamp.Valid || r[0].TimeSource != "timestamp" || r[0].TimeStamp.TSA != "Casse Test TSA" || !r[0].TimeStamp.Chain {
		t.Fatalf("%+v %+v", r[0], r[0].TimeStamp)
	}
}

type qualStore struct{ pki.TrustStore }

func (q qualStore) Anchor(c *pki.Certificate, at time.Time) (*pki.Anchor, bool) {
	a, ok := q.TrustStore.Anchor(c, at)
	if ok {
		a.Qualified, a.Type, a.Status = true, "CA/QC", "granted"
	}
	return a, ok
}

func TestQualifiedLevel(t *testing.T) {
	r := check(t, "signed.pdf", qualStore{store(t)})
	if r[0].Level != "qes" {
		t.Fatalf("niveau %s (certificat QcCompliance+QcSSCD sous ancre qualifiée)", r[0].Level)
	}
	if e := check(t, "signed-ecdsa.pdf", qualStore{store(t)}); e[0].Level != "advanced" {
		t.Fatalf("certificat sans déclaration QC : %s", e[0].Level)
	}
}
