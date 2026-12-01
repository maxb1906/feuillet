package pki

import (
	"bytes"
	"crypto"
	"crypto/subtle"
	"encoding/asn1"
	"errors"
	"fmt"
	"math/big"
	"time"
)

var (
	oidSignedData        = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidTSTInfo           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 1, 4}
	oidAttrContentType   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidAttrMessageDigest = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
	oidAttrSigningTime   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 5}
	oidAttrTimeStamp     = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 2, 14}
	oidAttrSigningCertV2 = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 2, 47}
	oidAttrAdbeRevInfo   = asn1.ObjectIdentifier{1, 2, 840, 113583, 1, 1, 8}
)

// Signer est un SignerInfo analysé.
type Signer struct {
	IssuerRaw      []byte
	Serial         *big.Int
	SKI            []byte
	DigestAlg      crypto.Hash
	SigAlg         asn1.ObjectIdentifier
	SigParams      asn1.RawValue
	Signature      []byte
	SignedAttrs    []byte // DER avec l'étiquette SET (ce qui est signé)
	MessageDigest  []byte
	SigningTime    time.Time
	ContentType    asn1.ObjectIdentifier
	SigningCertV2  bool
	TimeStampToken []byte
	RevocationInfo bool
}

// SignedData est un CMS SignedData analysé.
type SignedData struct {
	Certs        []*Certificate
	Signers      []Signer
	EContentType asn1.ObjectIdentifier
	EContent     []byte
	HasCRLs      bool
}

type contentInfo struct {
	Type    asn1.ObjectIdentifier
	Content asn1.RawValue `asn1:"explicit,tag:0"`
}

type issuerAndSerial struct {
	Issuer asn1.RawValue
	Serial *big.Int
}

type attribute struct {
	Type   asn1.ObjectIdentifier
	Values asn1.RawValue `asn1:"set"`
}

// ParseSignedData analyse un ContentInfo CMS (octets de remplissage tolérés).
func ParseSignedData(der []byte) (*SignedData, error) {
	var ci contentInfo
	if _, err := asn1.Unmarshal(der, &ci); err != nil {
		return nil, fmt.Errorf("CMS : %w", err)
	}
	if !ci.Type.Equal(oidSignedData) {
		return nil, errors.New("CMS : SignedData attendu")
	}
	var sd struct {
		Version    int
		Digests    asn1.RawValue
		Encap      asn1.RawValue
		Certs      asn1.RawValue `asn1:"optional,tag:0"`
		CRLs       asn1.RawValue `asn1:"optional,tag:1"`
		SignerInfo asn1.RawValue
	}
	if _, err := asn1.Unmarshal(ci.Content.Bytes, &sd); err != nil {
		return nil, fmt.Errorf("SignedData : %w", err)
	}
	out := &SignedData{HasCRLs: len(sd.CRLs.Bytes) > 0}
	var encap struct {
		Type    asn1.ObjectIdentifier
		Content asn1.RawValue `asn1:"optional,explicit,tag:0"`
	}
	if _, err := asn1.Unmarshal(sd.Encap.FullBytes, &encap); err == nil {
		out.EContentType = encap.Type
		if len(encap.Content.Bytes) > 0 {
			var oct []byte
			if _, err := asn1.Unmarshal(encap.Content.Bytes, &oct); err == nil {
				out.EContent = oct
			} else {
				out.EContent = encap.Content.Bytes
			}
		}
	}
	rest := sd.Certs.Bytes
	for len(rest) > 0 {
		var raw asn1.RawValue
		var err error
		rest, err = asn1.Unmarshal(rest, &raw)
		if err != nil {
			break
		}
		if raw.Class == asn1.ClassUniversal && raw.Tag == asn1.TagSequence {
			if c, err := ParseCertificate(raw.FullBytes); err == nil {
				out.Certs = append(out.Certs, c)
			}
		}
	}
	rest = sd.SignerInfo.Bytes
	for len(rest) > 0 {
		var raw asn1.RawValue
		var err error
		rest, err = asn1.Unmarshal(rest, &raw)
		if err != nil {
			break
		}
		s, err := parseSigner(raw.Bytes)
		if err != nil {
			return nil, err
		}
		out.Signers = append(out.Signers, s)
	}
	if len(out.Signers) == 0 {
		return nil, errors.New("CMS : aucun signataire")
	}
	return out, nil
}

func parseSigner(b []byte) (Signer, error) {
	var s Signer
	var version int
	rest, err := asn1.Unmarshal(b, &version)
	if err != nil {
		return s, err
	}
	var sid asn1.RawValue
	if rest, err = asn1.Unmarshal(rest, &sid); err != nil {
		return s, err
	}
	if sid.Class == asn1.ClassContextSpecific && sid.Tag == 0 {
		s.SKI = sid.Bytes
	} else {
		var ias issuerAndSerial
		if _, err := asn1.Unmarshal(sid.FullBytes, &ias); err != nil {
			return s, err
		}
		s.IssuerRaw, s.Serial = ias.Issuer.FullBytes, ias.Serial
	}
	var dig algID
	if rest, err = asn1.Unmarshal(rest, &dig); err != nil {
		return s, err
	}
	s.DigestAlg, _ = HashFor(dig.Algorithm)
	var next asn1.RawValue
	if rest, err = asn1.Unmarshal(rest, &next); err != nil {
		return s, err
	}
	if next.Class == asn1.ClassContextSpecific && next.Tag == 0 {
		// Attributs signés : signés sous forme SET (0x31), pas [0].
		s.SignedAttrs = append([]byte{0x31}, next.FullBytes[1:]...)
		parseAttrs(next.Bytes, func(t asn1.ObjectIdentifier, v []byte) {
			switch {
			case t.Equal(oidAttrMessageDigest):
				_, _ = asn1.Unmarshal(v, &s.MessageDigest)
			case t.Equal(oidAttrSigningTime):
				var tm time.Time
				if _, err := asn1.Unmarshal(v, &tm); err == nil {
					s.SigningTime = tm
				}
			case t.Equal(oidAttrContentType):
				_, _ = asn1.Unmarshal(v, &s.ContentType)
			case t.Equal(oidAttrSigningCertV2):
				s.SigningCertV2 = true
			case t.Equal(oidAttrAdbeRevInfo):
				s.RevocationInfo = true
			}
		})
		if rest, err = asn1.Unmarshal(rest, &next); err != nil {
			return s, err
		}
	}
	var sigAlg algID
	if _, err := asn1.Unmarshal(next.FullBytes, &sigAlg); err != nil {
		return s, err
	}
	s.SigAlg, s.SigParams = sigAlg.Algorithm, sigAlg.Parameters
	if rest, err = asn1.Unmarshal(rest, &s.Signature); err != nil {
		return s, err
	}
	if len(rest) > 0 {
		var un asn1.RawValue
		if _, err := asn1.Unmarshal(rest, &un); err == nil && un.Tag == 1 {
			parseAttrs(un.Bytes, func(t asn1.ObjectIdentifier, v []byte) {
				if t.Equal(oidAttrTimeStamp) {
					s.TimeStampToken = v
				}
			})
		}
	}
	return s, nil
}

func parseAttrs(b []byte, fn func(asn1.ObjectIdentifier, []byte)) {
	for len(b) > 0 {
		var a attribute
		var err error
		b, err = asn1.Unmarshal(b, &a)
		if err != nil {
			return
		}
		// Première valeur du SET.
		var v asn1.RawValue
		if _, err := asn1.Unmarshal(a.Values.Bytes, &v); err == nil {
			fn(a.Type, v.FullBytes)
		}
	}
}

// FindCert retrouve le certificat d'un signataire.
func (sd *SignedData) FindCert(s Signer) *Certificate {
	for _, c := range sd.Certs {
		if s.SKI != nil && bytes.Equal(c.SKI, s.SKI) {
			return c
		}
		if s.Serial != nil && c.Serial != nil && c.Serial.Cmp(s.Serial) == 0 && bytes.Equal(c.Issuer.Raw, s.IssuerRaw) {
			return c
		}
	}
	return nil
}

// ErrDigest signale un condensé du document qui ne correspond pas.
var ErrDigest = errors.New("le contenu signé a été modifié (condensé différent)")

// Verify vérifie un signataire : condensé du contenu puis signature.
// contentDigest est le condensé (selon s.DigestAlg) du contenu détaché.
func (s Signer) Verify(cert *Certificate, contentDigest []byte) error {
	if s.SignedAttrs == nil {
		// Signature directe du condensé (rare) : pas d'attributs.
		return VerifySignatureOfDigest(cert, s, contentDigest)
	}
	if subtle.ConstantTimeCompare(s.MessageDigest, contentDigest) != 1 {
		return ErrDigest
	}
	return VerifySignature(cert.PublicKey, s.SigAlg, s.SigParams, s.DigestAlg, s.SignedAttrs, s.Signature)
}

// VerifySignatureOfDigest : signature sans attributs (le contenu lui-même est signé).
func VerifySignatureOfDigest(cert *Certificate, s Signer, digest []byte) error {
	return errors.New("signature CMS sans attributs signés : non prise en charge")
}

// TSTInfo est le contenu d'un jeton d'horodatage RFC 3161.
type TSTInfo struct {
	Policy     asn1.ObjectIdentifier
	HashAlg    crypto.Hash
	Imprint    []byte
	Serial     *big.Int
	GenTime    time.Time
	SignedData *SignedData
}

// ParseTimeStamp analyse un jeton d'horodatage (ContentInfo SignedData/TSTInfo).
func ParseTimeStamp(der []byte) (*TSTInfo, error) {
	sd, err := ParseSignedData(der)
	if err != nil {
		return nil, err
	}
	if !sd.EContentType.Equal(oidTSTInfo) {
		return nil, errors.New("jeton d'horodatage sans TSTInfo")
	}
	var t struct {
		Version int
		Policy  asn1.ObjectIdentifier
		Imprint struct {
			Alg  algID
			Hash []byte
		}
		Serial   *big.Int
		GenTime  time.Time     `asn1:"generalized"`
		Accuracy asn1.RawValue `asn1:"optional"`
		Ordering bool          `asn1:"optional,default:false"`
		Nonce    *big.Int      `asn1:"optional"`
		TSA      asn1.RawValue `asn1:"optional,explicit,tag:0"`
		Ext      asn1.RawValue `asn1:"optional,tag:1"`
	}
	if _, err := asn1.Unmarshal(sd.EContent, &t); err != nil {
		return nil, fmt.Errorf("TSTInfo : %w", err)
	}
	h, _ := HashFor(t.Imprint.Alg.Algorithm)
	return &TSTInfo{Policy: t.Policy, HashAlg: h, Imprint: t.Imprint.Hash, Serial: t.Serial, GenTime: t.GenTime, SignedData: sd}, nil
}

// Digest calcule un condensé.
func Digest(h crypto.Hash, parts ...[]byte) []byte {
	d := NewHash(h)
	for _, p := range parts {
		d.Write(p)
	}
	return d.Sum(nil)
}
