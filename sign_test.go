package feuillet

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/maxb1906/feuillet/internal/pdf"
	"github.com/maxb1906/feuillet/internal/sigcheck"
	"github.com/maxb1906/feuillet/internal/sign"
	"github.com/maxb1906/feuillet/internal/trust"
	"github.com/maxb1906/socle/v2/report"
)

// softCredential : clé logicielle et certificat auto-émis (non-répudiation).
func softCredential(t *testing.T) (*sign.Credential, *sign.Cert) {
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "Émile Dupont (Signature)", SerialNumber: "85073003328"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageContentCommitment}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	return &sign.Credential{Signer: k, Chain: [][]byte{der}}, &sign.Cert{Subject: "Émile Dupont (Signature)", Serial: "85073003328", Issuer: "test", SHA256: "ab"}
}

func TestSignCommand(t *testing.T) {
	dir := env(t)
	cred, cert := softCredential(t)
	closed := 0
	openCredential = func(string) (*sign.Credential, *sign.Cert, func(), error) {
		return cred, cert, func() { closed++ }, nil
	}
	listCerts = func() ([]*sign.Cert, error) { return []*sign.Cert{cert}, nil }
	defer func() { openCredential, listCerts = sign.Open, sign.List }()
	src := filepath.Join(dir, "simple.pdf")
	before := mustRead(t, src)
	// Refus à la confirmation : rien n'est signé (le « PIN » n'est jamais demandé).
	if c, _, _ := cli(t, "sign", src); c != report.ExitRefused || closed != 0 {
		t.Fatalf("refus : %d, fermetures %d", c, closed)
	}
	c, r, out := cli(t, "sign", src, "--raison", "Approuvé", "--yes")
	if c > report.ExitWarnings || !code(r, "feuillet.sign.done") || closed != 1 {
		t.Fatalf("sign : %d %s", c, out)
	}
	if string(mustRead(t, src)) != string(before) {
		t.Fatal("source modifiée")
	}
	signed := filepath.Join(dir, "simple - signé.pdf")
	d, err := pdf.Open(mustRead(t, signed), "")
	if err != nil {
		t.Fatal(err)
	}
	res := sigcheck.Verify(d, trust.EU())
	if len(res) != 1 || res[0].Integrity != "ok" || res[0].Reason != "Approuvé" {
		t.Fatalf("%+v", res)
	}
	if c, r, _ := cli(t, "sign", "--list"); c != report.ExitOK || !code(r, "feuillet.sign.certs") {
		t.Fatalf("list : %d", c)
	}
	openCredential = func(string) (*sign.Credential, *sign.Cert, func(), error) { return nil, nil, nil, sign.ErrNoCert }
	if c, _, out := cli(t, "sign", src, "--yes"); c == report.ExitOK || c == report.ExitWarnings {
		t.Fatalf("sans carte : %d %s", c, out)
	}
	_ = os.Remove(signed)
}
