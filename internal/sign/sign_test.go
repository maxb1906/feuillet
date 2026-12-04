package sign

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/maxb1906/feuillet/internal/pdf"
	"github.com/maxb1906/feuillet/internal/pki"
	"github.com/maxb1906/feuillet/internal/sigcheck"
)

// testPKI : racine RSA et certificat de signature (non-répudiation) pour la clé donnée.
func testPKI(t *testing.T, key crypto.Signer) (*pki.PoolStore, [][]byte) {
	rk, _ := rsa.GenerateKey(rand.Reader, 2048)
	now := time.Now()
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Racine de test", Country: []string{"BE"}},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(1, 0, 0), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	rDER, err := x509.CreateCertificate(rand.Reader, root, root, &rk.PublicKey, rk)
	if err != nil {
		t.Fatal(err)
	}
	rc, _ := x509.ParseCertificate(rDER)
	leaf := &x509.Certificate{SerialNumber: big.NewInt(4242), Subject: pkix.Name{CommonName: "Émile Dupont (Signature)", SerialNumber: "85073003328"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(1, 0, 0), KeyUsage: x509.KeyUsageContentCommitment}
	lDER, err := x509.CreateCertificate(rand.Reader, leaf, rc, key.Public(), rk)
	if err != nil {
		t.Fatal(err)
	}
	pc, err := pki.ParseCertificate(rDER)
	if err != nil {
		t.Fatal(err)
	}
	return &pki.PoolStore{Certs: []*pki.Certificate{pc}, Source: "test"}, [][]byte{lDER}
}

func TestSignVerify(t *testing.T) {
	rsaKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	ecKey, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	for _, k := range []struct {
		name string
		key  crypto.Signer
		alg  string
	}{{"rsa", rsaKey, "SHA-256"}, {"p384", ecKey, "SHA-384"}} {
		ts, chain := testPKI(t, k.key)
		for _, f := range []string{"simple.pdf", "objstm.pdf", "signed.pdf"} {
			b, _ := os.ReadFile("../testdata/" + f)
			d, err := pdf.Open(b, "")
			if err != nil {
				t.Fatal(err)
			}
			out, err := Sign(d, Credential{Signer: k.key, Chain: chain}, Options{Reason: "Approuvé", Location: "Liège"})
			if err != nil {
				t.Fatalf("%s/%s : %v", k.name, f, err)
			}
			d2, err := pdf.Open(out, "")
			if err != nil {
				t.Fatal(err)
			}
			res := sigcheck.Verify(d2, ts)
			last := res[len(res)-1]
			if last.Integrity != "ok" || !last.CoversWhole || !last.ChainTrusted || last.SubFilter != "ETSI.CAdES.detached" ||
				last.Reason != "Approuvé" || last.SignerSerialNr != "85073003328" || last.DigestAlg != k.alg {
				t.Fatalf("%s/%s : %+v", k.name, f, last)
			}
			if f == "signed.pdf" && (len(res) != 2 || res[0].Integrity != "ok" || res[0].LaterRevisions != 1) {
				t.Errorf("signature existante : %+v", res[0])
			}
			// Toute modification est détectée.
			bad := append([]byte{}, out...)
			bad[100] ^= 1
			if d3, err := pdf.Open(bad, ""); err == nil {
				if r := sigcheck.Verify(d3, ts); r[len(r)-1].Integrity == "ok" {
					t.Errorf("%s/%s : altération non détectée", k.name, f)
				}
			}
		}
	}
}

func TestReserve(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	_, chain := testPKI(t, key)
	b, _ := os.ReadFile("../testdata/simple.pdf")
	d, _ := pdf.Open(b, "")
	if _, err := Sign(d, Credential{Signer: key, Chain: chain}, Options{Reserve: 100}); err == nil {
		t.Fatal("réserve insuffisante acceptée")
	}
}
