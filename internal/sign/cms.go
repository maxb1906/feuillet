package sign

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/asn1"
	"errors"
	"fmt"
	"math/big"
)

var (
	oidData              = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidSignedData        = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidAttrContentType   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidAttrMessageDigest = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
	oidAttrSigningCertV2 = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 2, 47}
	oidSHA256            = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidSHA384            = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 2}
	oidRSA               = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
	oidECDSASHA256       = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}
	oidECDSASHA384       = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 3}
)

type algID struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

var asn1Null = asn1.RawValue{Tag: asn1.TagNull}

// certIDs : émetteur (DER brut) et numéro de série d'un certificat.
type certIDs struct {
	issuer asn1.RawValue
	serial *big.Int
}

func parseCertIDs(der []byte) (*certIDs, error) {
	var c struct {
		TBS    asn1.RawValue
		SigAlg asn1.RawValue
		Sig    asn1.BitString
	}
	if _, err := asn1.Unmarshal(der, &c); err != nil {
		return nil, fmt.Errorf("certificat : %w", err)
	}
	// Les champs suivants du TBSCertificate sont ignorés par encoding/asn1.
	var tbs struct {
		Version int `asn1:"optional,explicit,default:0,tag:0"`
		Serial  *big.Int
		SigAlg  asn1.RawValue
		Issuer  asn1.RawValue
	}
	if _, err := asn1.Unmarshal(c.TBS.FullBytes, &tbs); err != nil {
		return nil, fmt.Errorf("certificat : %w", err)
	}
	return &certIDs{issuer: tbs.Issuer, serial: tbs.Serial}, nil
}

// digestFor choisit le condensé selon la clé : SHA-384 pour P-384, SHA-256 sinon.
func digestFor(pub crypto.PublicKey) (crypto.Hash, asn1.ObjectIdentifier, algID, error) {
	switch k := pub.(type) {
	case *rsa.PublicKey:
		return crypto.SHA256, oidSHA256, algID{Algorithm: oidRSA, Parameters: asn1Null}, nil
	case *ecdsa.PublicKey:
		if k.Curve.Params().BitSize >= 384 {
			return crypto.SHA384, oidSHA384, algID{Algorithm: oidECDSASHA384}, nil
		}
		return crypto.SHA256, oidSHA256, algID{Algorithm: oidECDSASHA256}, nil
	}
	return 0, nil, algID{}, errors.New("type de clé non pris en charge (RSA ou ECDSA attendu)")
}

type attribute struct {
	Type   asn1.ObjectIdentifier
	Values []asn1.RawValue `asn1:"set"`
}

type issuerSerial struct {
	Issuer []asn1.RawValue // GeneralNames : [4] directoryName
	Serial *big.Int
}

type essCertIDv2 struct {
	HashAlgorithm algID `asn1:"optional"` // SHA-256 : omis (valeur par défaut)
	CertHash      []byte
	IssuerSerial  issuerSerial
}

type signingCertificateV2 struct {
	Certs []essCertIDv2
}

type issuerAndSerial struct {
	Issuer asn1.RawValue
	Serial *big.Int
}

type signerInfo struct {
	Version            int
	SID                issuerAndSerial
	DigestAlgorithm    algID
	SignedAttrs        asn1.RawValue `asn1:"tag:0"`
	SignatureAlgorithm algID
	Signature          []byte
}

type encapContent struct {
	EContentType asn1.ObjectIdentifier
}

type signedData struct {
	Version          int
	DigestAlgorithms []algID `asn1:"set"`
	EncapContentInfo encapContent
	Certificates     asn1.RawValue `asn1:"tag:0"`
	SignerInfos      []signerInfo  `asn1:"set"`
}

type contentInfo struct {
	ContentType asn1.ObjectIdentifier
	Content     asn1.RawValue // [0] EXPLICIT, construit à la main (FullBytes ignore les étiquettes)
}

func mustRaw(v any) asn1.RawValue {
	b, err := asn1.Marshal(v)
	if err != nil {
		panic(err)
	}
	return asn1.RawValue{FullBytes: b}
}

// buildCMS construit un CMS SignedData détaché (PAdES B-B / CAdES-BES) :
// attributs signés contentType, messageDigest et signingCertificateV2.
func buildCMS(s crypto.Signer, chain [][]byte, content []byte) ([]byte, error) {
	if len(chain) == 0 {
		return nil, errors.New("certificat du signataire absent")
	}
	hash, hashOID, sigAlg, err := digestFor(s.Public())
	if err != nil {
		return nil, err
	}
	ids, err := parseCertIDs(chain[0])
	if err != nil {
		return nil, err
	}
	h := hash.New()
	h.Write(content)
	msgDigest := h.Sum(nil)
	certHash := sha256.Sum256(chain[0])
	dirName := asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 4, IsCompound: true, Bytes: ids.issuer.FullBytes}
	scv2 := signingCertificateV2{Certs: []essCertIDv2{{CertHash: certHash[:], IssuerSerial: issuerSerial{Issuer: []asn1.RawValue{dirName}, Serial: ids.serial}}}}
	attrs := []attribute{
		{Type: oidAttrContentType, Values: []asn1.RawValue{mustRaw(oidData)}},
		{Type: oidAttrMessageDigest, Values: []asn1.RawValue{mustRaw(msgDigest)}},
		{Type: oidAttrSigningCertV2, Values: []asn1.RawValue{mustRaw(scv2)}},
	}
	// SET OF Attribute en DER (ce qui est signé) ; tri DER des éléments.
	setDER, err := asn1.MarshalWithParams(attrs, "set")
	if err != nil {
		return nil, err
	}
	setDER, err = sortSet(setDER)
	if err != nil {
		return nil, err
	}
	ah := hash.New()
	ah.Write(setDER)
	sig, err := s.Sign(nil, ah.Sum(nil), hash)
	if err != nil {
		return nil, err
	}
	// Dans SignerInfo, le même SET avec l'étiquette implicite [0].
	var inner asn1.RawValue
	if _, err := asn1.Unmarshal(setDER, &inner); err != nil {
		return nil, err
	}
	var certs []byte
	for _, c := range chain {
		certs = append(certs, c...)
	}
	sd := signedData{Version: 1, DigestAlgorithms: []algID{{Algorithm: hashOID}}, EncapContentInfo: encapContent{EContentType: oidData},
		Certificates: asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: certs},
		SignerInfos: []signerInfo{{Version: 1, SID: issuerAndSerial{Issuer: ids.issuer, Serial: ids.serial}, DigestAlgorithm: algID{Algorithm: hashOID},
			SignedAttrs:        asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: inner.Bytes},
			SignatureAlgorithm: sigAlg, Signature: sig}}}
	sdDER, err := asn1.Marshal(sd)
	if err != nil {
		return nil, err
	}
	return asn1.Marshal(contentInfo{ContentType: oidSignedData, Content: asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: sdDER}})
}

// sortSet trie les éléments d'un SET OF selon leur encodage DER (X.690 11.6).
func sortSet(der []byte) ([]byte, error) {
	var set asn1.RawValue
	if _, err := asn1.Unmarshal(der, &set); err != nil {
		return nil, err
	}
	var elems [][]byte
	rest := set.Bytes
	for len(rest) > 0 {
		var e asn1.RawValue
		var err error
		if rest, err = asn1.Unmarshal(rest, &e); err != nil {
			return nil, err
		}
		elems = append(elems, e.FullBytes)
	}
	for i := 1; i < len(elems); i++ {
		for j := i; j > 0 && lessDER(elems[j], elems[j-1]); j-- {
			elems[j], elems[j-1] = elems[j-1], elems[j]
		}
	}
	var body []byte
	for _, e := range elems {
		body = append(body, e...)
	}
	return asn1.Marshal(asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSet, IsCompound: true, Bytes: body})
}

func lessDER(a, b []byte) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}
