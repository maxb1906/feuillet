// Package pki analyse les certificats X.509 et les signatures CMS/PKCS#7
// sans crypto/x509 (qui importe la pile réseau, interdite dans Feuillet) :
// ASN.1 via encoding/asn1, vérifications via crypto/rsa et crypto/ecdsa.
package pki

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // vérification de certificats anciens (SHA-1) signalée comme faible
	"crypto/sha256"
	"crypto/sha512"
	"encoding/asn1"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"math/big"
	"strings"
	"time"
)

// OID utiles.
var (
	oidRSA          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
	oidRSAPSS       = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 10}
	oidSHA1RSA      = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 5}
	oidSHA256RSA    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 11}
	oidSHA384RSA    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 12}
	oidSHA512RSA    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 13}
	oidEC           = asn1.ObjectIdentifier{1, 2, 840, 10045, 2, 1}
	oidECDSASHA1    = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 1}
	oidECDSASHA256  = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}
	oidECDSASHA384  = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 3}
	oidECDSASHA512  = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 4}
	oidP256         = asn1.ObjectIdentifier{1, 2, 840, 10045, 3, 1, 7}
	oidP384         = asn1.ObjectIdentifier{1, 3, 132, 0, 34}
	oidP521         = asn1.ObjectIdentifier{1, 3, 132, 0, 35}
	oidSHA1         = asn1.ObjectIdentifier{1, 3, 14, 3, 2, 26}
	oidSHA256       = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidSHA384       = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 2}
	oidSHA512       = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 3}
	oidCN           = asn1.ObjectIdentifier{2, 5, 4, 3}
	oidSerialNumber = asn1.ObjectIdentifier{2, 5, 4, 5}
	oidCountry      = asn1.ObjectIdentifier{2, 5, 4, 6}
	oidOrg          = asn1.ObjectIdentifier{2, 5, 4, 10}
	oidGivenName    = asn1.ObjectIdentifier{2, 5, 4, 42}
	oidSurname      = asn1.ObjectIdentifier{2, 5, 4, 4}
	oidBasicConstr  = asn1.ObjectIdentifier{2, 5, 29, 19}
	oidKeyUsage     = asn1.ObjectIdentifier{2, 5, 29, 15}
	oidExtKeyUsage  = asn1.ObjectIdentifier{2, 5, 29, 37}
	oidSKI          = asn1.ObjectIdentifier{2, 5, 29, 14}
	oidAKI          = asn1.ObjectIdentifier{2, 5, 29, 35}
	oidPolicies     = asn1.ObjectIdentifier{2, 5, 29, 32}
	oidQCStatements = asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 1, 3}
	oidQcCompliance = asn1.ObjectIdentifier{0, 4, 0, 1862, 1, 1}
	oidQcSSCD       = asn1.ObjectIdentifier{0, 4, 0, 1862, 1, 4}
	oidEKUTimeStamp = asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 3, 8}
)

// Name est un nom distinctif.
type Name struct {
	Raw          []byte `json:"-"`
	CommonName   string `json:"cn,omitempty"`
	Organization string `json:"o,omitempty"`
	Country      string `json:"c,omitempty"`
	SerialNumber string `json:"serial,omitempty"`
	GivenName    string `json:"given_name,omitempty"`
	Surname      string `json:"surname,omitempty"`
}

func (n Name) String() string {
	var p []string
	if n.CommonName != "" {
		p = append(p, "CN="+n.CommonName)
	}
	if n.Organization != "" {
		p = append(p, "O="+n.Organization)
	}
	if n.Country != "" {
		p = append(p, "C="+n.Country)
	}
	return strings.Join(p, ", ")
}

// Certificate est un certificat analysé.
type Certificate struct {
	Raw, RawTBS  []byte                `json:"-"`
	Serial       *big.Int              `json:"-"`
	SerialHex    string                `json:"serial"`
	Issuer       Name                  `json:"issuer"`
	Subject      Name                  `json:"subject"`
	NotBefore    time.Time             `json:"not_before"`
	NotAfter     time.Time             `json:"not_after"`
	PublicKey    crypto.PublicKey      `json:"-"`
	KeyAlgo      string                `json:"key_algo"`
	SigAlgo      asn1.ObjectIdentifier `json:"-"`
	SigParams    asn1.RawValue         `json:"-"`
	Signature    []byte                `json:"-"`
	IsCA         bool                  `json:"is_ca"`
	KeyUsage     int                   `json:"key_usage"`
	TimeStamping bool                  `json:"time_stamping"`
	SKI, AKI     []byte                `json:"-"`
	QcCompliance bool                  `json:"qc_compliance"`
	QcSSCD       bool                  `json:"qc_sscd"`
	Policies     []string              `json:"policies,omitempty"`
	SHA256       string                `json:"sha256"`
}

type algID struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

type tbsCert struct {
	Raw       asn1.RawContent
	Version   int `asn1:"optional,explicit,default:0,tag:0"`
	Serial    *big.Int
	SigAlg    algID
	Issuer    asn1.RawValue
	Validity  struct{ NotBefore, NotAfter time.Time }
	Subject   asn1.RawValue
	PublicKey struct {
		Algorithm algID
		Key       asn1.BitString
	}
	IssuerUID  asn1.BitString `asn1:"optional,tag:1"`
	SubjectUID asn1.BitString `asn1:"optional,tag:2"`
	Extensions []extension    `asn1:"optional,explicit,tag:3"`
}

type extension struct {
	ID       asn1.ObjectIdentifier
	Critical bool `asn1:"optional"`
	Value    []byte
}

type certificate struct {
	TBS    tbsCert
	SigAlg algID
	Sig    asn1.BitString
}

type atv struct {
	Type  asn1.ObjectIdentifier
	Value asn1.RawValue
}

func parseName(raw []byte) Name {
	n := Name{Raw: raw}
	var rdns []asn1.RawValue
	if _, err := asn1.Unmarshal(raw, &rdns); err != nil {
		// Une séquence de SET : Unmarshal attend un SEQUENCE OF.
		var seq asn1.RawValue
		if _, err := asn1.Unmarshal(raw, &seq); err != nil {
			return n
		}
		rest := seq.Bytes
		for len(rest) > 0 {
			var r asn1.RawValue
			rest, err = asn1.Unmarshal(rest, &r)
			if err != nil {
				break
			}
			rdns = append(rdns, r)
		}
	}
	for _, rdn := range rdns {
		rest := rdn.Bytes
		for len(rest) > 0 {
			var a atv
			var err error
			rest, err = asn1.Unmarshal(rest, &a)
			if err != nil {
				break
			}
			v := string(a.Value.Bytes)
			if a.Value.Tag == asn1.TagBMPString {
				r := make([]rune, 0, len(a.Value.Bytes)/2)
				for i := 0; i+1 < len(a.Value.Bytes); i += 2 {
					r = append(r, rune(a.Value.Bytes[i])<<8|rune(a.Value.Bytes[i+1]))
				}
				v = string(r)
			}
			switch {
			case a.Type.Equal(oidCN):
				n.CommonName = v
			case a.Type.Equal(oidOrg):
				n.Organization = v
			case a.Type.Equal(oidCountry):
				n.Country = v
			case a.Type.Equal(oidSerialNumber):
				n.SerialNumber = v
			case a.Type.Equal(oidGivenName):
				n.GivenName = v
			case a.Type.Equal(oidSurname):
				n.Surname = v
			}
		}
	}
	return n
}

// ParseCertificate analyse un certificat DER.
func ParseCertificate(der []byte) (*Certificate, error) {
	var c certificate
	rest, err := asn1.Unmarshal(der, &c)
	if err != nil {
		return nil, fmt.Errorf("certificat : %w", err)
	}
	if len(rest) > 0 {
		der = der[:len(der)-len(rest)]
	}
	cert := &Certificate{Raw: der, RawTBS: c.TBS.Raw, Serial: c.TBS.Serial, Issuer: parseName(c.TBS.Issuer.FullBytes),
		Subject: parseName(c.TBS.Subject.FullBytes), NotBefore: c.TBS.Validity.NotBefore, NotAfter: c.TBS.Validity.NotAfter,
		SigAlgo: c.SigAlg.Algorithm, SigParams: c.SigAlg.Parameters, Signature: c.Sig.RightAlign()}
	if c.TBS.Serial != nil {
		cert.SerialHex = strings.ToUpper(hex.EncodeToString(c.TBS.Serial.Bytes()))
	}
	sum := sha256.Sum256(der)
	cert.SHA256 = hex.EncodeToString(sum[:])
	pk := c.TBS.PublicKey
	switch {
	case pk.Algorithm.Algorithm.Equal(oidRSA), pk.Algorithm.Algorithm.Equal(oidRSAPSS):
		var k struct {
			N *big.Int
			E int
		}
		if _, err := asn1.Unmarshal(pk.Key.RightAlign(), &k); err != nil {
			return nil, err
		}
		cert.PublicKey = &rsa.PublicKey{N: k.N, E: k.E}
		cert.KeyAlgo = fmt.Sprintf("RSA %d", k.N.BitLen())
	case pk.Algorithm.Algorithm.Equal(oidEC):
		var curveOID asn1.ObjectIdentifier
		if _, err := asn1.Unmarshal(pk.Algorithm.Parameters.FullBytes, &curveOID); err != nil {
			return nil, err
		}
		var curve elliptic.Curve
		switch {
		case curveOID.Equal(oidP256):
			curve = elliptic.P256()
		case curveOID.Equal(oidP384):
			curve = elliptic.P384()
		case curveOID.Equal(oidP521):
			curve = elliptic.P521()
		default:
			return nil, errors.New("courbe elliptique non prise en charge")
		}
		k, err := ecdsa.ParseUncompressedPublicKey(curve, pk.Key.RightAlign())
		if err != nil {
			return nil, err
		}
		cert.PublicKey = k
		cert.KeyAlgo = "ECDSA " + curve.Params().Name
	default:
		cert.KeyAlgo = pk.Algorithm.Algorithm.String()
	}
	for _, e := range c.TBS.Extensions {
		switch {
		case e.ID.Equal(oidBasicConstr):
			var bc struct {
				CA  bool `asn1:"optional"`
				Len int  `asn1:"optional,default:-1"`
			}
			if _, err := asn1.Unmarshal(e.Value, &bc); err == nil {
				cert.IsCA = bc.CA
			}
		case e.ID.Equal(oidKeyUsage):
			var bs asn1.BitString
			if _, err := asn1.Unmarshal(e.Value, &bs); err == nil {
				for i := 0; i < bs.BitLength && i < 9; i++ {
					if bs.At(i) == 1 {
						cert.KeyUsage |= 1 << uint(i)
					}
				}
			}
		case e.ID.Equal(oidExtKeyUsage):
			var ekus []asn1.ObjectIdentifier
			if _, err := asn1.Unmarshal(e.Value, &ekus); err == nil {
				for _, x := range ekus {
					if x.Equal(oidEKUTimeStamp) {
						cert.TimeStamping = true
					}
				}
			}
		case e.ID.Equal(oidSKI):
			_, _ = asn1.Unmarshal(e.Value, &cert.SKI)
		case e.ID.Equal(oidAKI):
			var aki struct {
				ID []byte `asn1:"optional,tag:0"`
			}
			if _, err := asn1.Unmarshal(e.Value, &aki); err == nil {
				cert.AKI = aki.ID
			}
		case e.ID.Equal(oidPolicies):
			var ps []struct {
				ID   asn1.ObjectIdentifier
				Rest asn1.RawValue `asn1:"optional"`
			}
			if _, err := asn1.Unmarshal(e.Value, &ps); err == nil {
				for _, p := range ps {
					cert.Policies = append(cert.Policies, p.ID.String())
				}
			}
		case e.ID.Equal(oidQCStatements):
			var qcs []struct {
				ID   asn1.ObjectIdentifier
				Info asn1.RawValue `asn1:"optional"`
			}
			if _, err := asn1.Unmarshal(e.Value, &qcs); err == nil {
				for _, q := range qcs {
					if q.ID.Equal(oidQcCompliance) {
						cert.QcCompliance = true
					}
					if q.ID.Equal(oidQcSSCD) {
						cert.QcSSCD = true
					}
				}
			}
		}
	}
	return cert, nil
}

// SelfSigned indique un certificat auto-émis.
func (c *Certificate) SelfSigned() bool { return bytes.Equal(c.Issuer.Raw, c.Subject.Raw) }

// HashFor renvoie la fonction de hachage d'un OID de condensé ou de signature.
func HashFor(oid asn1.ObjectIdentifier) (crypto.Hash, bool) {
	switch {
	case oid.Equal(oidSHA1), oid.Equal(oidSHA1RSA), oid.Equal(oidECDSASHA1):
		return crypto.SHA1, true
	case oid.Equal(oidSHA256), oid.Equal(oidSHA256RSA), oid.Equal(oidECDSASHA256):
		return crypto.SHA256, true
	case oid.Equal(oidSHA384), oid.Equal(oidSHA384RSA), oid.Equal(oidECDSASHA384):
		return crypto.SHA384, true
	case oid.Equal(oidSHA512), oid.Equal(oidSHA512RSA), oid.Equal(oidECDSASHA512):
		return crypto.SHA512, true
	}
	return 0, false
}

// NewHash instancie un algorithme de condensé.
func NewHash(h crypto.Hash) hash.Hash {
	switch h {
	case crypto.SHA1:
		return sha1.New() //nolint:gosec
	case crypto.SHA384:
		return sha512.New384()
	case crypto.SHA512:
		return sha512.New()
	}
	return sha256.New()
}

// HashName renvoie le nom lisible.
func HashName(h crypto.Hash) string {
	return map[crypto.Hash]string{crypto.SHA1: "SHA-1", crypto.SHA256: "SHA-256", crypto.SHA384: "SHA-384", crypto.SHA512: "SHA-512"}[h]
}

// ErrSignature signale une signature invalide.
var ErrSignature = errors.New("signature cryptographique invalide")

type pssParams struct {
	Hash       algID `asn1:"explicit,optional,tag:0"`
	MGF        algID `asn1:"explicit,optional,tag:1"`
	SaltLength int   `asn1:"explicit,optional,tag:2,default:20"`
}

// VerifySignature vérifie une signature (algorithme de signature ou de clé
// + algorithme de condensé séparé, comme dans CMS).
func VerifySignature(pub crypto.PublicKey, sigAlg asn1.ObjectIdentifier, params asn1.RawValue, digestAlg crypto.Hash, signed, sig []byte) error {
	h := digestAlg
	if hh, ok := HashFor(sigAlg); ok {
		h = hh
	}
	if sigAlg.Equal(oidRSAPSS) {
		var p pssParams
		if len(params.FullBytes) > 0 {
			_, _ = asn1.Unmarshal(params.FullBytes, &p)
		}
		if hh, ok := HashFor(p.Hash.Algorithm); ok {
			h = hh
		} else if len(p.Hash.Algorithm) == 0 {
			h = crypto.SHA1
		}
		if p.SaltLength == 0 {
			p.SaltLength = 20
		}
		k, ok := pub.(*rsa.PublicKey)
		if !ok {
			return ErrSignature
		}
		d := NewHash(h)
		d.Write(signed)
		if err := rsa.VerifyPSS(k, h, d.Sum(nil), sig, &rsa.PSSOptions{SaltLength: p.SaltLength, Hash: h}); err != nil {
			return ErrSignature
		}
		return nil
	}
	if h == 0 {
		return fmt.Errorf("algorithme non pris en charge : %s", sigAlg)
	}
	d := NewHash(h)
	d.Write(signed)
	sum := d.Sum(nil)
	switch k := pub.(type) {
	case *rsa.PublicKey:
		if rsa.VerifyPKCS1v15(k, h, sum, sig) != nil {
			return ErrSignature
		}
	case *ecdsa.PublicKey:
		if !ecdsa.VerifyASN1(k, sum, sig) {
			return ErrSignature
		}
	default:
		return errors.New("type de clé non pris en charge")
	}
	return nil
}

// CheckSignatureFrom vérifie que c a été signé par issuer.
func (c *Certificate) CheckSignatureFrom(issuer *Certificate) error {
	return VerifySignature(issuer.PublicKey, c.SigAlgo, c.SigParams, 0, c.RawTBS, c.Signature)
}
