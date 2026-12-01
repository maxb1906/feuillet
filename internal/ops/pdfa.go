package ops

import (
	"bytes"
	"fmt"
	"html"
	"sort"
	"time"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

// PDFAReport décrit la conversion PDF/A-2b.
type PDFAReport struct {
	Fixed      []string `json:"fixed"`
	Remaining  []string `json:"remaining"`  // non-conformités que Feuillet ne peut pas corriger
	Conformant bool     `json:"conformant"` // aucune non-conformité détectée par les contrôles de Feuillet
}

// ToPDFA2B convertit en PDF/A-2b « au mieux » : profil de sortie sRGB,
// XMP d'identification, suppression du chiffrement, du JavaScript, des
// pièces jointes et des actions interdites, annotations imprimables,
// recompression LZW → Flate. Les polices non incorporées et les espaces
// CMYK sans profil ne peuvent pas être corrigés : ils sont signalés.
func ToPDFA2B(src Source) ([]byte, *PDFAReport, error) {
	d := src.Doc
	rep := &PDFAReport{}
	fix := func(s string) {
		for _, x := range rep.Fixed {
			if x == s {
				return
			}
		}
		rep.Fixed = append(rep.Fixed, s)
	}
	remain := map[string]bool{}
	if d.Encrypted() {
		fix("encryption")
	}
	w := pdf.NewWriter()
	tree := pdf.NewPageTree(w)
	for _, p := range d.Pages() {
		ref := tree.CopyPage(d, p, 0)
		pd := w.Get(ref).(pdf.Dict)
		if pd["AA"] != nil {
			delete(pd, "AA")
			fix("actions")
		}
		annots, _ := w.Resolve(pd["Annots"]).(pdf.Array)
		var keep pdf.Array
		for _, a := range annots {
			ad, ok := w.Resolve(a).(pdf.Dict)
			if !ok {
				continue
			}
			st := ad.Name("Subtype")
			if st == "FileAttachment" || st == "Sound" || st == "Movie" || st == "Screen" || st == "3D" || st == "RichMedia" {
				fix("annotations")
				continue
			}
			if aa, ok := w.Resolve(ad["A"]).(pdf.Dict); ok && aa.Name("S") != "GoTo" && aa.Name("S") != "URI" && aa.Name("S") != "Named" && aa.Name("S") != "GoToR" {
				delete(ad, "A")
				fix("actions")
			}
			delete(ad, "AA")
			if st != "Popup" {
				f, _ := pdf.Num(w.Resolve(ad["F"]))
				nf := (int64(f) | 4) &^ (1 | 2 | 32) // imprimable, ni caché ni invisible ni NoView
				if nf != int64(f) {
					ad["F"] = nf
					fix("annotation-flags")
				}
			}
			keep = append(keep, a)
		}
		if len(keep) > 0 {
			pd["Annots"] = keep
		} else {
			delete(pd, "Annots")
		}
	}
	// Contrôles sur les objets copiés : polices, espaces colorimétriques, filtres.
	cmyk := false
	for i := 1; i <= w.Len(); i++ {
		o := w.Get(pdf.Ref{Num: i})
		switch v := o.(type) {
		case pdf.Dict:
			if v.Name("Type") == "Font" || v["BaseFont"] != nil {
				checkFont(w, v, remain)
			}
			if v["CS"] == pdf.Name("DeviceCMYK") {
				cmyk = true
			}
		case *pdf.Stream:
			if v.Dict.Name("ColorSpace") == "DeviceCMYK" {
				cmyk = true
			}
			names, _ := filterNames(v.Dict)
			for _, n := range names {
				if n == "LZWDecode" || n == "LZW" {
					if raw, _, err := pdf.Decode(v.Raw, v.Dict, w.Resolve, true); err == nil {
						nd := v.Dict.Copy()
						delete(nd, "DecodeParms")
						nd["Filter"] = pdf.Name("FlateDecode")
						w.Set(pdf.Ref{Num: i}, &pdf.Stream{Dict: nd, Raw: pdf.Deflate(raw)})
						fix("lzw")
					}
				}
			}
			if bytes.Contains(v.Raw, []byte("/DeviceCMYK")) || bytes.Contains(v.Raw, []byte(" k\n")) {
				cmyk = cmyk || bytes.Contains(v.Raw, []byte(" k\n")) || bytes.Contains(v.Raw, []byte(" K\n"))
			}
		}
	}
	if cmyk {
		remain["cmyk"] = true
	}
	icc := w.Add(&pdf.Stream{Dict: pdf.Dict{"N": int64(3)}, Raw: SRGBProfile()})
	intent := w.Add(pdf.Dict{"Type": pdf.Name("OutputIntent"), "S": pdf.Name("GTS_PDFA1"),
		"OutputConditionIdentifier": pdf.EncodeTextString("sRGB IEC61966-2.1"), "Info": pdf.EncodeTextString("sRGB IEC61966-2.1"),
		"RegistryName": pdf.EncodeTextString("http://www.color.org"), "DestOutputProfile": icc})
	fix("output-intent")
	info := pdf.Dict{}
	title := ""
	for k, v := range d.Info() {
		if s, ok := d.Resolve(v).(pdf.String); ok && (k == "Title" || k == "Author" || k == "Subject" || k == "Keywords" || k == "Creator") {
			info[k] = pdf.EncodeTextString(s.Text())
			if k == "Title" {
				title = s.Text()
			}
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	pdfDate := now.Format("D:20060102150405Z")
	info["Producer"] = pdf.EncodeTextString("Feuillet (Casse)")
	info["ModDate"] = pdf.EncodeTextString(pdfDate)
	if _, ok := info["CreationDate"]; !ok {
		info["CreationDate"] = pdf.EncodeTextString(pdfDate)
	}
	xmp := xmpPacket(title, info, now)
	meta := w.Add(&pdf.Stream{Dict: pdf.Dict{"Type": pdf.Name("Metadata"), "Subtype": pdf.Name("XML")}, Raw: xmp})
	fix("xmp")
	extra := pdf.Dict{"OutputIntents": pdf.Array{intent}, "Metadata": meta}
	cat := d.Catalog()
	for _, k := range []pdf.Name{"Outlines", "PageMode", "PageLayout", "Lang", "MarkInfo", "StructTreeRoot", "Dests", "ViewerPreferences"} {
		if v, ok := cat[k]; ok {
			extra[k] = w.Copy(d, v)
		}
	}
	if cat["OpenAction"] != nil || cat["AA"] != nil {
		fix("actions")
	}
	if n, ok := d.Resolve(cat["Names"]).(pdf.Dict); ok && (n["JavaScript"] != nil || n["EmbeddedFiles"] != nil) {
		fix("javascript-embedded")
	}
	if af, ok := d.Resolve(cat["AcroForm"]).(pdf.Dict); ok {
		c := w.Copy(d, af).(pdf.Dict)
		delete(c, "XFA")
		c["NeedAppearances"] = false
		extra["AcroForm"] = c
	}
	tree.Finish(extra)
	w.Info = w.Add(info)
	w.Version = "1.7"
	b, err := w.Bytes(pdf.WriteOptions{})
	for k := range remain {
		rep.Remaining = append(rep.Remaining, k)
	}
	sort.Strings(rep.Remaining)
	sort.Strings(rep.Fixed)
	rep.Conformant = len(rep.Remaining) == 0
	return b, rep, err
}

func filterNames(d pdf.Dict) ([]pdf.Name, error) {
	switch f := d["Filter"].(type) {
	case pdf.Name:
		return []pdf.Name{f}, nil
	case pdf.Array:
		var out []pdf.Name
		for _, x := range f {
			if n, ok := x.(pdf.Name); ok {
				out = append(out, n)
			}
		}
		return out, nil
	}
	return nil, nil
}

func checkFont(w *pdf.Writer, f pdf.Dict, remain map[string]bool) {
	if f.Name("Subtype") == "Type3" {
		return
	}
	fd, _ := w.Resolve(f["FontDescriptor"]).(pdf.Dict)
	if f.Name("Subtype") == "Type0" {
		if desc, ok := w.Resolve(f["DescendantFonts"]).(pdf.Array); ok && len(desc) > 0 {
			if df, ok := w.Resolve(desc[0]).(pdf.Dict); ok {
				fd, _ = w.Resolve(df["FontDescriptor"]).(pdf.Dict)
			}
		}
	}
	if fd == nil || (fd["FontFile"] == nil && fd["FontFile2"] == nil && fd["FontFile3"] == nil) {
		remain["font-not-embedded:"+string(f.Name("BaseFont"))] = true
	}
}

func xmpPacket(title string, info pdf.Dict, now time.Time) []byte {
	get := func(k pdf.Name) string {
		if s, ok := info[k].(pdf.String); ok {
			return html.EscapeString(s.Text())
		}
		return ""
	}
	ts := now.Format(time.RFC3339)
	var b bytes.Buffer
	b.WriteString("<?xpacket begin=\"\xef\xbb\xbf\" id=\"W5M0MpCehiHzreSzNTczkc9d\"?>\n")
	b.WriteString(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` + "\n")
	b.WriteString(`<rdf:Description rdf:about="" xmlns:pdfaid="http://www.aiim.org/pdfa/ns/id/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:xmp="http://ns.adobe.com/xap/1.0/" xmlns:pdf="http://ns.adobe.com/pdf/1.3/">` + "\n")
	b.WriteString("<pdfaid:part>2</pdfaid:part><pdfaid:conformance>B</pdfaid:conformance>\n")
	if title != "" {
		fmt.Fprintf(&b, `<dc:title><rdf:Alt><rdf:li xml:lang="x-default">%s</rdf:li></rdf:Alt></dc:title>`+"\n", html.EscapeString(title))
	}
	if a := get("Author"); a != "" {
		fmt.Fprintf(&b, "<dc:creator><rdf:Seq><rdf:li>%s</rdf:li></rdf:Seq></dc:creator>\n", a)
	}
	if s := get("Subject"); s != "" {
		fmt.Fprintf(&b, `<dc:description><rdf:Alt><rdf:li xml:lang="x-default">%s</rdf:li></rdf:Alt></dc:description>`+"\n", s)
	}
	if k := get("Keywords"); k != "" {
		fmt.Fprintf(&b, "<pdf:Keywords>%s</pdf:Keywords>\n", k)
	}
	fmt.Fprintf(&b, "<pdf:Producer>Feuillet (Casse)</pdf:Producer><xmp:CreateDate>%s</xmp:CreateDate><xmp:ModifyDate>%s</xmp:ModifyDate><xmp:MetadataDate>%s</xmp:MetadataDate>\n", ts, ts, ts)
	if c := get("Creator"); c != "" {
		fmt.Fprintf(&b, "<xmp:CreatorTool>%s</xmp:CreatorTool>\n", c)
	}
	b.WriteString("</rdf:Description></rdf:RDF></x:xmpmeta>\n")
	b.WriteString(string(bytes.Repeat([]byte(" "), 2000)))
	b.WriteString("\n<?xpacket end=\"w\"?>")
	return b.Bytes()
}
