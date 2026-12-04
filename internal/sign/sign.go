// Package sign signe un PDF au format PAdES B-B (ETSI.CAdES.detached) :
// mise à jour incrémentale avec un champ de signature invisible, /ByteRange
// et /Contents, CMS SignedData détaché (SHA-256, SHA-384 pour P-384) avec
// signingCertificateV2. La clé privée n'est jamais lue : la signature passe
// par un crypto.Signer (sous Windows, CNG et le minipilote de la carte eID,
// le code PIN étant demandé par Windows). Pas d'horodatage (exigerait un
// serveur, donc le réseau).
package sign

import (
	"bytes"
	"crypto"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/maxb1906/feuillet/internal/pdf"
)

// Credential est un certificat de signature et sa clé (jamais extraite).
type Credential struct {
	Signer crypto.Signer
	Chain  [][]byte // DER : signataire d'abord, puis intermédiaires éventuels
}

// Options de signature.
type Options struct {
	Reason, Location, Name, Contact string
	Time                            time.Time
	Reserve                         int // octets réservés pour le CMS (défaut 16 Kio)
}

// raw est écrit tel quel par pdf.Serialize (fmt %v) : gabarits à largeur fixe.
type raw string

func (r raw) String() string { return string(r) }

const brPlaceholder = "[0 0000000000 0000000000 0000000000]"

// ErrTooLarge : le CMS dépasse la réserve.
var ErrTooLarge = errors.New("signature trop grande pour la place réservée")

func pdfDate(t time.Time) pdf.String {
	_, off := t.Zone()
	sign := '+'
	if off < 0 {
		sign, off = '-', -off
	}
	return pdf.String{Data: []byte(fmt.Sprintf("D:%s%c%02d'%02d'", t.Format("20060102150405"), sign, off/3600, off%3600/60))}
}

// Sign renvoie le PDF signé (octets d'origine conservés).
func Sign(d *pdf.Document, cred Credential, o Options) ([]byte, error) {
	if o.Reserve <= 0 {
		o.Reserve = 16384
	}
	if o.Time.IsZero() {
		o.Time = time.Now()
	}
	pages := d.Pages()
	if len(pages) == 0 {
		return nil, errors.New("document sans page")
	}
	u, err := d.NewUpdate()
	if err != nil {
		return nil, err
	}
	v := pdf.Dict{"Type": pdf.Name("Sig"), "Filter": pdf.Name("Adobe.PPKLite"), "SubFilter": pdf.Name("ETSI.CAdES.detached"),
		"ByteRange": raw(brPlaceholder), "Contents": raw("<" + string(bytes.Repeat([]byte("0"), 2*o.Reserve)) + ">"), "M": pdfDate(o.Time)}
	for k, s := range map[pdf.Name]string{"Reason": o.Reason, "Location": o.Location, "Name": o.Name, "ContactInfo": o.Contact} {
		if s != "" {
			v[k] = pdf.EncodeTextString(s)
		}
	}
	vRef := u.Add(v)
	// Champ de signature invisible sur la première page.
	page := pages[0]
	if page.Ref.Num == 0 {
		return nil, errors.New("page sans référence")
	}
	af, afRaw := acroForm(d)
	fields, _ := d.Resolve(af["Fields"]).(pdf.Array)
	name := fmt.Sprintf("Signature%d", len(fields)+1)
	field := pdf.Dict{"FT": pdf.Name("Sig"), "Type": pdf.Name("Annot"), "Subtype": pdf.Name("Widget"), "Rect": pdf.Array{0.0, 0.0, 0.0, 0.0},
		"F": int64(132), "T": pdf.EncodeTextString(name), "V": vRef, "P": page.Ref}
	fRef := u.Add(field)
	pd := page.Dict.Copy()
	annots, _ := d.Resolve(pd["Annots"]).(pdf.Array)
	if r, ok := pd["Annots"].(pdf.Ref); ok {
		u.Set(r, append(append(pdf.Array{}, annots...), fRef))
	} else {
		pd["Annots"] = append(append(pdf.Array{}, annots...), fRef)
		u.Set(page.Ref, pd)
	}
	af = af.Copy()
	af["Fields"] = append(append(pdf.Array{}, fields...), fRef)
	af["SigFlags"] = int64(3)
	if r, ok := afRaw.(pdf.Ref); ok {
		u.Set(r, af)
	} else {
		root, _ := d.Trailer["Root"].(pdf.Ref)
		cat := d.Catalog().Copy()
		cat["AcroForm"] = af
		u.Set(root, cat)
	}
	out, err := u.Bytes()
	if err != nil {
		return nil, err
	}
	start := len(d.Data())
	ci := bytes.Index(out[start:], []byte("/Contents <000"))
	bi := bytes.Index(out[start:], []byte("/ByteRange "+brPlaceholder))
	if ci < 0 || bi < 0 {
		return nil, errors.New("gabarit de signature introuvable")
	}
	holeStart := start + ci + len("/Contents ")
	holeEnd := holeStart + 2 + 2*o.Reserve
	br := fmt.Sprintf("[0 %010d %010d %010d]", holeStart, holeEnd, len(out)-holeEnd)
	copy(out[start+bi+len("/ByteRange "):], br)
	signed := append(append([]byte{}, out[:holeStart]...), out[holeEnd:]...)
	cms, err := buildCMS(cred.Signer, cred.Chain, signed)
	if err != nil {
		return nil, err
	}
	if len(cms) > o.Reserve {
		return nil, fmt.Errorf("%w (%d > %d octets)", ErrTooLarge, len(cms), o.Reserve)
	}
	h := []byte(hex.EncodeToString(cms))
	copy(out[holeStart+1:], bytes.ToUpper(h))
	return out, nil
}

func acroForm(d *pdf.Document) (pdf.Dict, pdf.Object) {
	r := d.Catalog()["AcroForm"]
	af, _ := d.Resolve(r).(pdf.Dict)
	if af == nil {
		af = pdf.Dict{}
	}
	return af, r
}
