// Package sigcheck vérifie les signatures des PDF (PAdES, PKCS#7 détaché,
// horodatages de document) hors ligne. La révocation (OCSP/CRL) ne peut pas
// être contrôlée sans réseau : elle est toujours déclarée « non vérifiée »,
// et une signature n'est jamais présentée comme « valide » tout court.
package sigcheck

import (
	"bytes"
	"crypto"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
	"github.com/maxb1906/casse/feuillet/internal/pki"
)

// CertInfo résume un certificat de la chaîne.
type CertInfo struct {
	Subject   string    `json:"subject"`
	Issuer    string    `json:"issuer"`
	NotBefore time.Time `json:"not_before"`
	NotAfter  time.Time `json:"not_after"`
	Key       string    `json:"key"`
	SHA256    string    `json:"sha256"`
}

// TimeStamp est le résultat de la vérification d'un horodatage.
type TimeStamp struct {
	Time   time.Time   `json:"time"`
	TSA    string      `json:"tsa"`
	Valid  bool        `json:"valid"` // imprint + signature de l'autorité
	Error  string      `json:"error,omitempty"`
	Anchor *pki.Anchor `json:"anchor,omitempty"`
	Chain  bool        `json:"chain_trusted"`
}

// Result est le résultat d'une signature.
type Result struct {
	Kind            string      `json:"kind"` // signature, doc-timestamp
	Field           string      `json:"field"`
	SubFilter       string      `json:"subfilter"`
	Name            string      `json:"name,omitempty"`
	Reason          string      `json:"reason,omitempty"`
	Location        string      `json:"location,omitempty"`
	ClaimedTime     time.Time   `json:"claimed_time"`
	Signer          string      `json:"signer"`
	SignerSerialNr  string      `json:"signer_serial_number,omitempty"` // numéro de registre national (eID)
	Integrity       string      `json:"integrity"`                      // ok, modified, error
	IntegrityError  string      `json:"integrity_error,omitempty"`
	CoversWhole     bool        `json:"covers_whole_file"`
	LaterRevisions  int         `json:"later_revisions"`
	DigestAlg       string      `json:"digest_alg"`
	KeyAlg          string      `json:"key_alg"`
	Chain           []CertInfo  `json:"chain"`
	ChainTrusted    bool        `json:"chain_trusted"`
	ChainProblems   []string    `json:"chain_problems,omitempty"`
	Anchor          *pki.Anchor `json:"anchor,omitempty"`
	TimeStamp       *TimeStamp  `json:"timestamp,omitempty"`
	SigningTime     time.Time   `json:"signing_time"`
	TimeSource      string      `json:"time_source"` // timestamp, claimed, none
	CertValidAtTime bool        `json:"cert_valid_at_signing"`
	Level           string      `json:"level"` // qes, qualified-cert, advanced, unknown
	Revocation      string      `json:"revocation"`
	EmbeddedRevInfo bool        `json:"embedded_revocation_info"`
	Weak            []string    `json:"weak,omitempty"`
}

func info(c *pki.Certificate) CertInfo {
	return CertInfo{Subject: c.Subject.String(), Issuer: c.Issuer.String(), NotBefore: c.NotBefore, NotAfter: c.NotAfter, Key: c.KeyAlgo, SHA256: c.SHA256}
}

func pdfDate(s string) time.Time {
	s = strings.TrimPrefix(s, "D:")
	s = strings.ReplaceAll(s, "'", "")
	for _, f := range []string{"20060102150405-0700", "20060102150405Z0700", "20060102150405Z", "20060102150405", "200601021504", "20060102"} {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// sigFields liste les champs de signature remplis (nom, dictionnaire V).
func sigFields(d *pdf.Document) [][2]any {
	var out [][2]any
	af, ok := d.Resolve(d.Catalog()["AcroForm"]).(pdf.Dict)
	if !ok {
		return out
	}
	var walk func(o pdf.Object, prefix string, depth int)
	walk = func(o pdf.Object, prefix string, depth int) {
		f, ok := d.Resolve(o).(pdf.Dict)
		if !ok || depth > 16 {
			return
		}
		name := prefix
		if t, ok := d.Resolve(f["T"]).(pdf.String); ok {
			if name != "" {
				name += "."
			}
			name += t.Text()
		}
		if v, ok := d.Resolve(f["V"]).(pdf.Dict); ok && (f.Name("FT") == "Sig" || v.Name("Type") == "Sig" || v.Name("Type") == "DocTimeStamp") {
			out = append(out, [2]any{name, v})
		}
		if kids, ok := d.Resolve(f["Kids"]).(pdf.Array); ok {
			for _, k := range kids {
				walk(k, name, depth+1)
			}
		}
	}
	if fields, ok := d.Resolve(af["Fields"]).(pdf.Array); ok {
		for _, f := range fields {
			walk(f, "", 0)
		}
	}
	return out
}

// Verify vérifie toutes les signatures d'un document.
func Verify(d *pdf.Document, ts pki.TrustStore) []Result {
	var out []Result
	data := d.Data()
	for _, fv := range sigFields(d) {
		out = append(out, verifyOne(data, fv[0].(string), fv[1].(pdf.Dict), d, ts))
	}
	return out
}

func str(d *pdf.Document, o pdf.Object) string {
	if s, ok := d.Resolve(o).(pdf.String); ok {
		return s.Text()
	}
	return ""
}

func verifyOne(data []byte, field string, v pdf.Dict, d *pdf.Document, ts pki.TrustStore) Result {
	r := Result{Kind: "signature", Field: field, SubFilter: string(v.Name("SubFilter")), Name: str(d, v["Name"]), Reason: str(d, v["Reason"]),
		Location: str(d, v["Location"]), ClaimedTime: pdfDate(str(d, v["M"])), Revocation: "not-checked", Level: "unknown", TimeSource: "none"}
	if v.Name("Type") == "DocTimeStamp" || r.SubFilter == "ETSI.RFC3161" {
		r.Kind = "doc-timestamp"
	}
	fail := func(err error) Result {
		r.Integrity, r.IntegrityError = "error", err.Error()
		return r
	}
	br, _ := d.Resolve(v["ByteRange"]).(pdf.Array)
	contents, ok := d.Resolve(v["Contents"]).(pdf.String)
	if len(br) != 4 || !ok {
		return fail(errors.New("ByteRange ou Contents absent"))
	}
	var n [4]int
	for i := range n {
		x, _ := pdf.Num(d.Resolve(br[i]))
		n[i] = int(x)
	}
	if n[0] != 0 || n[1] < 0 || n[2] < n[0]+n[1] || n[3] < 0 || n[2]+n[3] > len(data) {
		return fail(errors.New("ByteRange incohérent"))
	}
	// Le trou doit contenir exactement la chaîne hexadécimale /Contents.
	hole := bytes.TrimSpace(data[n[1]:n[2]])
	if len(hole) < 2 || hole[0] != '<' || hole[len(hole)-1] != '>' {
		return fail(errors.New("la zone non signée ne correspond pas à /Contents"))
	}
	end := n[2] + n[3]
	r.CoversWhole = end == len(data) || len(bytes.TrimSpace(data[end:])) == 0
	if !r.CoversWhole {
		r.LaterRevisions = bytes.Count(data[end:], []byte("%%EOF"))
	}
	signed := append(append([]byte{}, data[n[0]:n[0]+n[1]]...), data[n[2]:end]...)
	if r.Kind == "doc-timestamp" {
		tst, err := pki.ParseTimeStamp(contents.Data)
		if err != nil {
			return fail(err)
		}
		r.TimeStamp = verifyTST(tst, pki.Digest(tst.HashAlg, signed), ts)
		r.DigestAlg = pki.HashName(tst.HashAlg)
		if r.TimeStamp.Valid {
			r.Integrity = "ok"
		} else {
			r.Integrity, r.IntegrityError = "modified", r.TimeStamp.Error
		}
		r.SigningTime, r.TimeSource = tst.GenTime, "timestamp"
		r.Signer = r.TimeStamp.TSA
		return r
	}
	sd, err := pki.ParseSignedData(contents.Data)
	if err != nil {
		return fail(err)
	}
	s := sd.Signers[0]
	cert := sd.FindCert(s)
	if cert == nil {
		return fail(errors.New("certificat du signataire absent de la signature"))
	}
	r.Signer = cert.Subject.CommonName
	r.SignerSerialNr = cert.Subject.SerialNumber
	r.KeyAlg = cert.KeyAlgo
	r.DigestAlg = pki.HashName(s.DigestAlg)
	r.EmbeddedRevInfo = s.RevocationInfo || sd.HasCRLs || d.Catalog()["DSS"] != nil
	if s.DigestAlg == crypto.SHA1 {
		r.Weak = append(r.Weak, "sha1")
	}
	var contentDigest []byte
	switch r.SubFilter {
	case "adbe.pkcs7.sha1":
		// Le contenu encapsulé est le SHA-1 de la plage signée.
		if !bytes.Equal(sd.EContent, pki.Digest(crypto.SHA1, signed)) {
			r.Integrity, r.IntegrityError = "modified", pki.ErrDigest.Error()
			return r
		}
		contentDigest = pki.Digest(s.DigestAlg, sd.EContent)
		r.Weak = append(r.Weak, "sha1")
	case "adbe.x509.rsa_sha1":
		return fail(errors.New("format adbe.x509.rsa_sha1 non pris en charge"))
	default:
		if s.DigestAlg == 0 {
			return fail(errors.New("algorithme de condensé inconnu"))
		}
		contentDigest = pki.Digest(s.DigestAlg, signed)
	}
	if err := s.Verify(cert, contentDigest); err != nil {
		if errors.Is(err, pki.ErrDigest) || errors.Is(err, pki.ErrSignature) {
			r.Integrity, r.IntegrityError = "modified", err.Error()
		} else {
			r.Integrity, r.IntegrityError = "error", err.Error()
		}
		return r
	}
	r.Integrity = "ok"
	// Horodatage de la signature.
	at := time.Now()
	if !s.SigningTime.IsZero() {
		at, r.TimeSource = s.SigningTime, "claimed"
	} else if !r.ClaimedTime.IsZero() {
		at, r.TimeSource = r.ClaimedTime, "claimed"
	}
	if s.TimeStampToken != nil {
		if tst, err := pki.ParseTimeStamp(s.TimeStampToken); err == nil {
			r.TimeStamp = verifyTST(tst, pki.Digest(tst.HashAlg, s.Signature), ts)
			if r.TimeStamp.Valid {
				at, r.TimeSource = tst.GenTime, "timestamp"
			}
		} else {
			r.TimeStamp = &TimeStamp{Error: err.Error()}
		}
	}
	r.SigningTime = at
	r.CertValidAtTime = !at.Before(cert.NotBefore) && !at.After(cert.NotAfter)
	ch := pki.BuildChain(cert, sd.Certs, ts, at)
	for _, c := range ch.Certs {
		r.Chain = append(r.Chain, info(c))
		if c.SigAlgo.String() == "1.2.840.113549.1.1.5" && !c.SelfSigned() {
			r.Weak = append(r.Weak, "sha1-cert")
		}
	}
	r.ChainProblems, r.Anchor = ch.Problems, ch.Anchor
	r.ChainTrusted = ch.Complete && len(ch.Problems) == 0
	switch {
	case r.ChainTrusted && ch.Anchor != nil && ch.Anchor.Qualified && cert.QcCompliance && cert.QcSSCD:
		r.Level = "qes"
	case r.ChainTrusted && ch.Anchor != nil && ch.Anchor.Qualified && cert.QcCompliance:
		r.Level = "qualified-cert"
	case r.ChainTrusted:
		r.Level = "advanced"
	}
	return r
}

func verifyTST(t *pki.TSTInfo, expect []byte, ts pki.TrustStore) *TimeStamp {
	out := &TimeStamp{Time: t.GenTime}
	if !bytes.Equal(t.Imprint, expect) {
		out.Error = "l'horodatage ne correspond pas aux données"
		return out
	}
	sd := t.SignedData
	s := sd.Signers[0]
	cert := sd.FindCert(s)
	if cert == nil {
		out.Error = "certificat de l'autorité d'horodatage absent"
		return out
	}
	out.TSA = cert.Subject.CommonName
	if err := s.Verify(cert, pki.Digest(s.DigestAlg, sd.EContent)); err != nil {
		out.Error = err.Error()
		return out
	}
	out.Valid = true
	ch := pki.BuildChain(cert, sd.Certs, ts, t.GenTime)
	out.Anchor, out.Chain = ch.Anchor, ch.Complete && len(ch.Problems) == 0
	return out
}

// Summary rend un état synthétique honnête.
func (r Result) Summary() string {
	switch {
	case r.Integrity != "ok":
		return "invalid"
	case !r.ChainTrusted:
		return "intact-untrusted"
	case !r.CoversWhole:
		return "intact-trusted-modified-after"
	}
	return "intact-trusted-revocation-unchecked"
}

var _ = fmt.Sprint
