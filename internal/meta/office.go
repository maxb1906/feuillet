package meta

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// OfficeReport résume les informations cachées d'un document Office (OOXML).
type OfficeReport struct {
	Kind         string            `json:"kind"` // docx, xlsx, pptx
	Core         map[string]string `json:"core,omitempty"`
	App          map[string]string `json:"app,omitempty"`
	Custom       int               `json:"custom_properties"`
	Comments     []Comment         `json:"comments,omitempty"`
	Insertions   int               `json:"insertions"`
	Deletions    int               `json:"deletions"`
	RevAuthors   []string          `json:"revision_authors,omitempty"`
	HiddenSheets []string          `json:"hidden_sheets,omitempty"`
	HiddenSlides int               `json:"hidden_slides"`
	Macros       bool              `json:"macros"`
	Embedded     []string          `json:"embedded,omitempty"`
}

// Comment est un commentaire de relecture.
type Comment struct {
	Author string `json:"author"`
	Text   string `json:"text"`
}

func readZip(b []byte) (map[string][]byte, []string, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, nil, errors.New("document Office illisible (zip)")
	}
	files := map[string][]byte{}
	var order []string
	var total int64
	for _, f := range zr.File {
		if f.UncompressedSize64 > 256<<20 {
			return nil, nil, fmt.Errorf("%s : partie trop volumineuse", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 256<<20))
		_ = rc.Close()
		if err != nil {
			return nil, nil, err
		}
		total += int64(len(data))
		if total > 1<<30 {
			return nil, nil, errors.New("document trop volumineux une fois décompressé")
		}
		files[f.Name] = data
		order = append(order, f.Name)
	}
	return files, order, nil
}

// leaves extrait les éléments simples (nom local → texte) d'un XML plat.
func leaves(b []byte) map[string]string {
	out := map[string]string{}
	d := xml.NewDecoder(bytes.NewReader(b))
	var cur string
	var txt strings.Builder
	depth := 0
	for {
		t, err := d.Token()
		if err != nil {
			break
		}
		switch v := t.(type) {
		case xml.StartElement:
			depth++
			cur = v.Name.Local
			txt.Reset()
		case xml.CharData:
			txt.Write(v)
		case xml.EndElement:
			if depth == 2 && strings.TrimSpace(txt.String()) != "" {
				out[cur] = strings.TrimSpace(txt.String())
			}
			depth--
			txt.Reset()
		}
	}
	return out
}

var (
	reIns       = regexp.MustCompile(`<w:ins\b[^>]*\bw:author="([^"]*)"`)
	reDel       = regexp.MustCompile(`<w:del\b[^>]*\bw:author="([^"]*)"`)
	reSheet     = regexp.MustCompile(`<sheet\b[^>]*>`)
	reAttr      = regexp.MustCompile(`(\w+)="([^"]*)"`)
	reWT        = regexp.MustCompile(`<w:t(?:\s[^>]*)?>([^<]*)</w:t>`)
	reComment   = regexp.MustCompile(`(?s)<w:comment\b([^>]*)>(.*?)</w:comment>`)
	reXLAuthor  = regexp.MustCompile(`<author>([^<]*)</author>`)
	reHiddenSld = regexp.MustCompile(`<p:sld\b[^>]*\bshow="0"`)
)

// InspectOffice analyse un docx/xlsx/pptx.
func InspectOffice(b []byte) (*OfficeReport, error) {
	files, _, err := readZip(b)
	if err != nil {
		return nil, err
	}
	r := &OfficeReport{}
	switch {
	case files["word/document.xml"] != nil:
		r.Kind = "docx"
	case files["xl/workbook.xml"] != nil:
		r.Kind = "xlsx"
	case files["ppt/presentation.xml"] != nil:
		r.Kind = "pptx"
	default:
		return nil, errors.New("format Office non reconnu")
	}
	if c := files["docProps/core.xml"]; c != nil {
		r.Core = leaves(c)
	}
	if a := files["docProps/app.xml"]; a != nil {
		r.App = map[string]string{}
		for k, v := range leaves(a) {
			if k == "Company" || k == "Manager" || k == "Template" || k == "TotalTime" || k == "Application" || k == "HyperlinkBase" {
				r.App[k] = v
			}
		}
	}
	if c := files["docProps/custom.xml"]; c != nil {
		r.Custom = strings.Count(string(c), "<property ")
	}
	authors := map[string]bool{}
	for name, data := range files {
		switch {
		case name == "word/comments.xml":
			for _, m := range reComment.FindAllSubmatch(data, -1) {
				c := Comment{}
				for _, a := range reAttr.FindAllSubmatch(m[1], -1) {
					if string(a[1]) == "author" {
						c.Author = string(a[2])
					}
				}
				var t []string
				for _, x := range reWT.FindAllSubmatch(m[2], -1) {
					t = append(t, string(x[1]))
				}
				c.Text = strings.Join(t, "")
				r.Comments = append(r.Comments, c)
			}
		case strings.HasPrefix(name, "word/") && strings.HasSuffix(name, ".xml") && !strings.Contains(name, "comments"):
			for _, m := range reIns.FindAllSubmatch(data, -1) {
				r.Insertions++
				authors[string(m[1])] = true
			}
			for _, m := range reDel.FindAllSubmatch(data, -1) {
				r.Deletions++
				authors[string(m[1])] = true
			}
		case strings.HasPrefix(name, "xl/comments") && strings.HasSuffix(name, ".xml"):
			for _, a := range reXLAuthor.FindAllSubmatch(data, -1) {
				r.Comments = append(r.Comments, Comment{Author: string(a[1])})
			}
		case strings.HasPrefix(name, "ppt/comments/") || strings.HasPrefix(name, "ppt/comments"):
			r.Comments = append(r.Comments, Comment{Author: "?", Text: path.Base(name)})
		case strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml"):
			if reHiddenSld.Match(data) {
				r.HiddenSlides++
			}
		case strings.HasSuffix(name, "vbaProject.bin"):
			r.Macros = true
		case strings.Contains(name, "/embeddings/"):
			r.Embedded = append(r.Embedded, path.Base(name))
		}
	}
	if wb := files["xl/workbook.xml"]; wb != nil {
		for _, s := range reSheet.FindAll(wb, -1) {
			attrs := map[string]string{}
			for _, a := range reAttr.FindAllSubmatch(s, -1) {
				attrs[string(a[1])] = string(a[2])
			}
			if attrs["state"] == "hidden" || attrs["state"] == "veryHidden" {
				r.HiddenSheets = append(r.HiddenSheets, attrs["name"]+" ("+attrs["state"]+")")
			}
		}
	}
	for a := range authors {
		r.RevAuthors = append(r.RevAuthors, a)
	}
	sort.Strings(r.RevAuthors)
	sort.Strings(r.Embedded)
	return r, nil
}

var (
	reDelSelf    = regexp.MustCompile(`<w:(del|moveFrom)\b[^>]*/>`)
	reDelBlock   = regexp.MustCompile(`(?s)<w:del\b[^>]*>.*?</w:del>`)
	reMoveFrom   = regexp.MustCompile(`(?s)<w:moveFrom\b[^>]*>.*?</w:moveFrom>`)
	reInsOpen    = regexp.MustCompile(`<w:(ins|moveTo)\b[^>]*>`)
	reInsClose   = regexp.MustCompile(`</w:(ins|moveTo)>`)
	reInsSelf    = regexp.MustCompile(`<w:(ins|moveTo)\b[^>]*/>`)
	rePrChange   = regexp.MustCompile(`(?s)<w:(rPrChange|pPrChange|sectPrChange|tblPrChange|trPrChange|tcPrChange|numberingChange)\b.*?</w:(rPrChange|pPrChange|sectPrChange|tblPrChange|trPrChange|tcPrChange|numberingChange)>`)
	reMoveRange  = regexp.MustCompile(`<w:(moveFromRangeStart|moveFromRangeEnd|moveToRangeStart|moveToRangeEnd)\b[^>]*/>`)
	reCommentRef = regexp.MustCompile(`<w:(commentRangeStart|commentRangeEnd|commentReference)\b[^>]*/>`)
	reRelComment = regexp.MustCompile(`<Relationship\b[^>]*Target="comments[^"]*"[^>]*/>`)
	reRelCustom  = regexp.MustCompile(`<Relationship\b[^>]*Target="docProps/custom\.xml"[^>]*/>`)
	reCTComment  = regexp.MustCompile(`<Override\b[^>]*PartName="/word/comments[^"]*"[^>]*/>`)
	reCTCustom   = regexp.MustCompile(`<Override\b[^>]*PartName="/docProps/custom\.xml"[^>]*/>`)
	reAppStrip   = regexp.MustCompile(`(?s)<(Company|Manager|Template|TotalTime|HyperlinkBase)>.*?</(Company|Manager|Template|TotalTime|HyperlinkBase)>`)
)

// CleanOffice produit une copie sans propriétés personnelles (auteurs,
// société, modèle, temps d'édition), sans propriétés personnalisées et, pour
// Word, sans commentaires et avec les révisions acceptées.
func CleanOffice(b []byte) ([]byte, []string, error) {
	files, order, err := readZip(b)
	if err != nil {
		return nil, nil, err
	}
	var done []string
	title := ""
	if c := files["docProps/core.xml"]; c != nil {
		title = leaves(c)["title"]
		var t bytes.Buffer
		_ = xml.EscapeText(&t, []byte(title))
		files["docProps/core.xml"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
			`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:dcmitype="http://purl.org/dc/dcmitype/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
			map[bool]string{true: "<dc:title>" + t.String() + "</dc:title>", false: ""}[title != ""] + `</cp:coreProperties>`)
		done = append(done, "core")
	}
	if a := files["docProps/app.xml"]; a != nil {
		files["docProps/app.xml"] = reAppStrip.ReplaceAll(a, nil)
		done = append(done, "app")
	}
	if files["docProps/custom.xml"] != nil {
		delete(files, "docProps/custom.xml")
		files["_rels/.rels"] = reRelCustom.ReplaceAll(files["_rels/.rels"], nil)
		files["[Content_Types].xml"] = reCTCustom.ReplaceAll(files["[Content_Types].xml"], nil)
		done = append(done, "custom")
	}
	if files["word/document.xml"] != nil {
		for name, data := range files {
			if !strings.HasPrefix(name, "word/") || !strings.HasSuffix(name, ".xml") {
				continue
			}
			orig := data
			data = rePrChange.ReplaceAll(data, nil)
			data = reDelSelf.ReplaceAll(data, nil)
			data = reDelBlock.ReplaceAll(data, nil)
			data = reMoveFrom.ReplaceAll(data, nil)
			data = reMoveRange.ReplaceAll(data, nil)
			data = reInsSelf.ReplaceAll(data, nil)
			data = reInsOpen.ReplaceAll(data, nil)
			data = reInsClose.ReplaceAll(data, nil)
			data = reCommentRef.ReplaceAll(data, nil)
			if !bytes.Equal(orig, data) {
				files[name] = data
				done = append(done, "revisions:"+name)
			}
		}
		for name := range files {
			if strings.HasPrefix(name, "word/comments") || strings.HasPrefix(name, "word/people.xml") {
				delete(files, name)
				done = append(done, "comments")
			}
		}
		files["word/_rels/document.xml.rels"] = reRelComment.ReplaceAll(files["word/_rels/document.xml.rels"], nil)
		files["[Content_Types].xml"] = reCTComment.ReplaceAll(files["[Content_Types].xml"], nil)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, name := range order {
		data, ok := files[name]
		if !ok {
			continue
		}
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)}
		if name == "mimetype" {
			hdr.Method = zip.Store
		}
		fw, err := zw.CreateHeader(hdr)
		if err != nil {
			return nil, nil, err
		}
		if _, err := fw.Write(data); err != nil {
			return nil, nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, nil, err
	}
	return out.Bytes(), done, nil
}
