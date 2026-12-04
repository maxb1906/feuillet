package sign

import (
	"errors"
	"strings"
	"time"

	"github.com/maxb1906/feuillet/internal/pki"
)

// Cert est un certificat de signature disponible (magasin Windows).
type Cert struct {
	Subject   string    `json:"subject"`
	Serial    string    `json:"serial_number,omitempty"` // numéro de registre national (eID)
	Issuer    string    `json:"issuer"`
	NotAfter  time.Time `json:"not_after"`
	SHA256    string    `json:"sha256"`
	Qualified bool      `json:"qualified"`
	der       []byte
}

// Erreurs de la carte (traduites par l'appelant).
var (
	ErrNoCert      = errors.New("aucun certificat de signature (carte eID insérée et lecteur branché ?)")
	ErrAmbiguous   = errors.New("plusieurs certificats de signature : préciser --cert")
	ErrPINWrong    = errors.New("code PIN incorrect")
	ErrPINBlocked  = errors.New("code PIN bloqué")
	ErrCancelled   = errors.New("signature annulée")
	ErrNoCard      = errors.New("carte absente du lecteur")
	ErrUnsupported = errors.New("signature par carte disponible sous Windows uniquement")
)

// signingCert : certificat utilisable pour signer (non-répudiation, valide).
func signingCert(der []byte, now time.Time) (*Cert, *pki.Certificate, bool) {
	c, err := pki.ParseCertificate(der)
	if err != nil || c.IsCA || c.KeyUsage&2 == 0 || now.After(c.NotAfter) || now.Before(c.NotBefore) {
		return nil, nil, false
	}
	return &Cert{Subject: c.Subject.CommonName, Serial: c.Subject.SerialNumber, Issuer: c.Issuer.CommonName, NotAfter: c.NotAfter,
		SHA256: c.SHA256, Qualified: c.QcCompliance, der: der}, c, true
}

// pick choisit le certificat (empreinte SHA-256 complète ou préfixe, insensible à la casse).
func pick(certs []*Cert, want string) (*Cert, error) {
	want = strings.ToLower(strings.ReplaceAll(want, ":", ""))
	var found []*Cert
	for _, c := range certs {
		if want == "" || strings.HasPrefix(strings.ToLower(c.SHA256), want) {
			found = append(found, c)
		}
	}
	switch {
	case len(found) == 0:
		return nil, ErrNoCert
	case len(found) > 1:
		return nil, ErrAmbiguous
	}
	return found[0], nil
}
