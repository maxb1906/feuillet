package meta

import (
	"regexp"
	"sort"
	"strings"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

// PDFReport résume ce qu'un PDF révèle au-delà de son contenu visible.
type PDFReport struct {
	Info         map[string]string `json:"info"`
	XMP          map[string]string `json:"xmp,omitempty"`
	JavaScript   int               `json:"javascript"`
	Attachments  []string          `json:"attachments,omitempty"`
	Annotations  map[string]int    `json:"annotations,omitempty"` // par sous-type
	FormFields   int               `json:"form_fields"`
	Signatures   int               `json:"signatures"`
	Revisions    int               `json:"revisions"` // %%EOF : mises à jour incrémentales (versions antérieures récupérables)
	Encrypted    string            `json:"encrypted,omitempty"`
	PieceInfo    bool              `json:"piece_info"`
	HiddenLayers int               `json:"hidden_layers"`
	Pages        int               `json:"pages"`
}

var xmpFields = regexp.MustCompile(`(?s)<(dc:creator|dc:title|dc:description|xmp:CreatorTool|pdf:Producer|pdf:Author|xmpMM:DocumentID|photoshop:AuthorsPosition)[^>]*>(.*?)</`)
var xmlTags = regexp.MustCompile(`<[^>]+>`)

// InspectPDF analyse un document ouvert.
func InspectPDF(d *pdf.Document) *PDFReport {
	r := &PDFReport{Info: map[string]string{}, Annotations: map[string]int{}, Revisions: d.Revisions, Pages: len(d.Pages())}
	for k, v := range d.Info() {
		if s, ok := d.Resolve(v).(pdf.String); ok && strings.TrimSpace(s.Text()) != "" {
			r.Info[string(k)] = s.Text()
		}
	}
	cat := d.Catalog()
	if m, ok := d.Resolve(cat["Metadata"]).(*pdf.Stream); ok {
		if b, _, err := d.StreamData(m, false); err == nil {
			r.XMP = map[string]string{}
			for _, f := range xmpFields.FindAllSubmatch(b, -1) {
				v := strings.TrimSpace(xmlTags.ReplaceAllString(string(f[2]), " "))
				v = strings.Join(strings.Fields(v), " ")
				if v != "" {
					r.XMP[string(f[1])] = v
				}
			}
			if len(r.XMP) == 0 {
				r.XMP["xmp"] = "présent"
			}
		}
	}
	if algo, _, _ := d.EncryptionInfo(); algo != "" {
		r.Encrypted = algo
	}
	countJS := func(o pdf.Object) {
		if a, ok := d.Resolve(o).(pdf.Dict); ok && a.Name("S") == "JavaScript" {
			r.JavaScript++
		}
	}
	countJS(cat["OpenAction"])
	if aa, ok := d.Resolve(cat["AA"]).(pdf.Dict); ok {
		for _, v := range aa {
			countJS(v)
		}
	}
	if names, ok := d.Resolve(cat["Names"]).(pdf.Dict); ok {
		r.JavaScript += len(nameTree(d, names["JavaScript"]))
		r.Attachments = append(r.Attachments, nameTree(d, names["EmbeddedFiles"])...)
	}
	if af, ok := d.Resolve(cat["AcroForm"]).(pdf.Dict); ok {
		var walk func(o pdf.Object, depth int)
		walk = func(o pdf.Object, depth int) {
			if depth > 16 {
				return
			}
			f, ok := d.Resolve(o).(pdf.Dict)
			if !ok {
				return
			}
			if kids, ok := d.Resolve(f["Kids"]).(pdf.Array); ok && f["T"] == nil {
				for _, k := range kids {
					walk(k, depth+1)
				}
				return
			}
			r.FormFields++
			if f.Name("FT") == "Sig" && f["V"] != nil {
				r.Signatures++
			}
			if kids, ok := d.Resolve(f["Kids"]).(pdf.Array); ok {
				for _, k := range kids {
					if kd, ok := d.Resolve(k).(pdf.Dict); ok && kd["T"] != nil {
						walk(k, depth+1)
					}
				}
			}
		}
		if fields, ok := d.Resolve(af["Fields"]).(pdf.Array); ok {
			for _, f := range fields {
				walk(f, 0)
			}
		}
	}
	if oc, ok := d.Resolve(cat["OCProperties"]).(pdf.Dict); ok {
		if def, ok := d.Resolve(oc["D"]).(pdf.Dict); ok {
			if off, ok := d.Resolve(def["OFF"]).(pdf.Array); ok {
				r.HiddenLayers = len(off)
			}
		}
	}
	if cat["PieceInfo"] != nil {
		r.PieceInfo = true
	}
	for _, p := range d.Pages() {
		if p.Dict["PieceInfo"] != nil {
			r.PieceInfo = true
		}
		annots, _ := d.Resolve(p.Dict["Annots"]).(pdf.Array)
		for _, a := range annots {
			ad, ok := d.Resolve(a).(pdf.Dict)
			if !ok {
				continue
			}
			st := string(ad.Name("Subtype"))
			r.Annotations[st]++
			if st == "FileAttachment" {
				if fs, ok := d.Resolve(ad["FS"]).(pdf.Dict); ok {
					if n, ok := d.Resolve(fs["F"]).(pdf.String); ok {
						r.Attachments = append(r.Attachments, n.Text())
					}
				}
			}
			if aa, ok := d.Resolve(ad["A"]).(pdf.Dict); ok && aa.Name("S") == "JavaScript" {
				r.JavaScript++
			}
		}
	}
	sort.Strings(r.Attachments)
	return r
}

// nameTree liste les clés d'un arbre de noms.
func nameTree(d *pdf.Document, root pdf.Object) []string {
	var out []string
	seen := map[int]bool{}
	var walk func(o pdf.Object, depth int)
	walk = func(o pdf.Object, depth int) {
		if r, ok := o.(pdf.Ref); ok {
			if seen[r.Num] {
				return
			}
			seen[r.Num] = true
		}
		n, ok := d.Resolve(o).(pdf.Dict)
		if !ok || depth > 32 {
			return
		}
		if names, ok := d.Resolve(n["Names"]).(pdf.Array); ok {
			for i := 0; i+1 < len(names); i += 2 {
				if s, ok := d.Resolve(names[i]).(pdf.String); ok {
					out = append(out, s.Text())
				}
			}
		}
		if kids, ok := d.Resolve(n["Kids"]).(pdf.Array); ok {
			for _, k := range kids {
				walk(k, depth+1)
			}
		}
	}
	walk(root, 0)
	return out
}

// CleanOptions règle le nettoyage d'un PDF.
type CleanOptions struct {
	RemoveComments    bool // annotations de type commentaire (Text, FreeText, surlignage…)
	RemoveAttachments bool
	RemoveJavaScript  bool
	RemoveForms       bool
}

var commentTypes = map[pdf.Name]bool{"Text": true, "FreeText": true, "Highlight": true, "Underline": true, "Squiggly": true, "StrikeOut": true,
	"Ink": true, "Popup": true, "Caret": true, "Square": true, "Circle": true, "Line": true, "Polygon": true, "PolyLine": true, "Stamp": true,
	"Sound": true, "FileAttachment": true}

// CleanPDF produit une copie sans Info, XMP, PieceInfo, ni historique de
// révisions (réécriture complète), et selon les options sans commentaires,
// pièces jointes, JavaScript ni formulaires.
func CleanPDF(d *pdf.Document, o CleanOptions, wo pdf.WriteOptions) ([]byte, error) {
	w := pdf.NewWriter()
	tree := pdf.NewPageTree(w)
	for _, p := range d.Pages() {
		ref := tree.CopyPage(d, p, 0)
		pd := w.Get(ref).(pdf.Dict)
		delete(pd, "PieceInfo")
		delete(pd, "Metadata")
		delete(pd, "LastModified")
		if o.RemoveJavaScript {
			delete(pd, "AA")
		}
		annots, _ := w.Resolve(pd["Annots"]).(pdf.Array)
		var keep pdf.Array
		for _, a := range annots {
			ad, ok := w.Resolve(a).(pdf.Dict)
			if !ok {
				continue
			}
			st := ad.Name("Subtype")
			switch {
			case o.RemoveComments && commentTypes[st]:
				continue
			case o.RemoveAttachments && st == "FileAttachment":
				continue
			case o.RemoveForms && st == "Widget":
				continue
			}
			if o.RemoveJavaScript {
				if aa, ok := w.Resolve(ad["A"]).(pdf.Dict); ok && aa.Name("S") == "JavaScript" {
					delete(ad, "A")
				}
				delete(ad, "AA")
			}
			keep = append(keep, a)
		}
		if len(keep) > 0 {
			pd["Annots"] = keep
		} else {
			delete(pd, "Annots")
		}
	}
	extra := pdf.Dict{}
	cat := d.Catalog()
	for _, k := range []pdf.Name{"Outlines", "PageMode", "PageLayout", "ViewerPreferences", "Lang", "Dests", "MarkInfo"} {
		if v, ok := cat[k]; ok {
			extra[k] = w.Copy(d, v)
		}
	}
	if af, ok := cat["AcroForm"]; ok && !o.RemoveForms {
		extra["AcroForm"] = w.Copy(d, af)
	}
	if n, ok := d.Resolve(cat["Names"]).(pdf.Dict); ok {
		nn := pdf.Dict{}
		for k, v := range n {
			if (k == "JavaScript" && o.RemoveJavaScript) || (k == "EmbeddedFiles" && o.RemoveAttachments) {
				continue
			}
			nn[k] = w.Copy(d, v)
		}
		if len(nn) > 0 {
			extra["Names"] = nn
		}
	}
	if !o.RemoveJavaScript {
		for _, k := range []pdf.Name{"OpenAction", "AA"} {
			if v, ok := cat[k]; ok {
				extra[k] = w.Copy(d, v)
			}
		}
	} else if oa, ok := d.Resolve(cat["OpenAction"]).(pdf.Array); ok {
		extra["OpenAction"] = w.Copy(d, oa) // destination simple (pas de script)
	}
	tree.Finish(extra)
	w.Info = w.Add(pdf.Dict{"Producer": pdf.EncodeTextString("Feuillet (Casse)")})
	return w.Bytes(wo)
}
