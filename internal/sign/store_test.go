package sign

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"testing"
	"time"
)

func TestSigningCertAndPick(t *testing.T) {
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	mk := func(ku x509.KeyUsage, ca bool, until time.Time) []byte {
		tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "X", SerialNumber: "85073003328"},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: until, KeyUsage: ku, IsCA: ca, BasicConstraintsValid: ca}
		der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
		if err != nil {
			t.Fatal(err)
		}
		return der
	}
	now, year := time.Now(), time.Now().AddDate(1, 0, 0)
	sig, _, ok := signingCert(mk(x509.KeyUsageContentCommitment, false, year), now)
	if !ok || sig.Serial != "85073003328" || len(sig.der) == 0 {
		t.Fatal("certificat de signature refusé")
	}
	for name, der := range map[string][]byte{
		"authentification": mk(x509.KeyUsageDigitalSignature, false, year),
		"autorité":         mk(x509.KeyUsageContentCommitment|x509.KeyUsageCertSign, true, year),
		"expiré":           mk(x509.KeyUsageContentCommitment, false, now.Add(-time.Minute)),
	} {
		if _, _, ok := signingCert(der, now); ok {
			t.Errorf("%s accepté", name)
		}
	}
	a, b := &Cert{SHA256: "ABCD01"}, &Cert{SHA256: "abef02"}
	if c, err := pick([]*Cert{a}, ""); err != nil || c != a {
		t.Error("seul certificat")
	}
	if _, err := pick([]*Cert{a, b}, ""); !errors.Is(err, ErrAmbiguous) {
		t.Error("ambiguïté")
	}
	if c, err := pick([]*Cert{a, b}, "ab:ef"); err != nil || c != b {
		t.Error("préfixe")
	}
	if _, err := pick(nil, ""); !errors.Is(err, ErrNoCert) {
		t.Error("aucun")
	}
}
