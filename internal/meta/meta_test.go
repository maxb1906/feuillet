package meta

import (
	"bytes"
	"encoding/xml"
	"os"
	"strings"
	"testing"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

func TestInspectAndCleanPDF(t *testing.T) {
	b, _ := os.ReadFile("../testdata/js-attach.pdf")
	d, err := pdf.Open(b, "")
	if err != nil {
		t.Fatal(err)
	}
	r := InspectPDF(d)
	if r.Info["Author"] != "Jean Dupont" || r.JavaScript != 1 || len(r.Attachments) != 1 || r.Attachments[0] != "note.txt" {
		t.Fatalf("%+v", r)
	}
	c, err := CleanPDF(d, CleanOptions{RemoveJavaScript: true, RemoveAttachments: true}, pdf.WriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d2, err := pdf.Open(c, "")
	if err != nil {
		t.Fatal(err)
	}
	r2 := InspectPDF(d2)
	if r2.Info["Author"] != "" || r2.JavaScript != 0 || len(r2.Attachments) != 0 || len(d2.Pages()) != 3 {
		t.Fatalf("%+v", r2)
	}
	if bytes.Contains(c, []byte("Jean Dupont")) || bytes.Contains(c, []byte("contenu cache")) {
		t.Fatal("trace résiduelle dans le fichier nettoyé")
	}
	// Révisions incrémentales : signalées, puis supprimées par la réécriture.
	ib, _ := os.ReadFile("../testdata/incremental.pdf")
	di, _ := pdf.Open(ib, "")
	if InspectPDF(di).Revisions != 2 {
		t.Fatal("révisions")
	}
	ci, _ := CleanPDF(di, CleanOptions{}, pdf.WriteOptions{})
	dc, _ := pdf.Open(ci, "")
	if dc.Revisions != 1 {
		t.Fatal("historique conservé")
	}
	s, _ := os.ReadFile("../testdata/signed.pdf")
	ds, _ := pdf.Open(s, "")
	if InspectPDF(ds).Signatures != 1 {
		t.Fatal("signature non comptée")
	}
}

func TestOffice(t *testing.T) {
	b, _ := os.ReadFile("../testdata/rapport.docx")
	r, err := InspectOffice(b)
	if err != nil {
		t.Fatal(err)
	}
	if r.Kind != "docx" || r.Core["creator"] != "Jean Dupont" || r.Core["lastModifiedBy"] != "Paul Durand" || r.App["Company"] != "Hôpital Saint-Exemple" ||
		len(r.Comments) != 1 || r.Comments[0].Author != "Sophie Lambert" || !strings.Contains(r.Comments[0].Text, "famille") || r.Insertions != 1 || r.Deletions != 1 {
		t.Fatalf("%+v", r)
	}
	c, done, err := CleanOffice(b)
	if err != nil || len(done) < 3 {
		t.Fatal(err, done)
	}
	r2, err := InspectOffice(c)
	if err != nil {
		t.Fatal(err)
	}
	if r2.Core["creator"] != "" || r2.Core["title"] != "Rapport RH" || r2.App["Company"] != "" || len(r2.Comments) != 0 || r2.Deletions != 0 || r2.Insertions != 0 {
		t.Fatalf("%+v", r2)
	}
	files, _, _ := readZip(c)
	for name, data := range files {
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
			dec := xml.NewDecoder(bytes.NewReader(data))
			for {
				if _, err := dec.Token(); err != nil {
					if err.Error() != "EOF" {
						t.Fatalf("%s mal formé après nettoyage : %v", name, err)
					}
					break
				}
			}
		}
	}
	doc := string(files["word/document.xml"])
	if strings.Contains(doc, "Salaire") || !strings.Contains(doc, "Texte ajouté.") || strings.Contains(doc, "commentReference") {
		t.Fatalf("révisions/commentaires : %s", doc)
	}
	x, _ := os.ReadFile("../testdata/budget.xlsx")
	rx, err := InspectOffice(x)
	if err != nil || len(rx.HiddenSheets) != 1 || !strings.HasPrefix(rx.HiddenSheets[0], "Salaires") {
		t.Fatalf("%+v %v", rx, err)
	}
}

func TestFolder(t *testing.T) {
	rs, err := InspectFolder("../testdata", false, 0)
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string][]string{}
	for _, r := range rs {
		for _, i := range r.Issues {
			codes[r.Path[strings.LastIndex(r.Path, "/")+1:]] = append(codes[r.Path[strings.LastIndex(r.Path, "/")+1:]], i.Code)
		}
	}
	has := func(f, c string) bool {
		for _, x := range codes[f] {
			if x == c {
				return true
			}
		}
		return false
	}
	for f, c := range map[string]string{"photo-gps.jpg": "gps", "rapport.docx": "revisions.tracked", "budget.xlsx": "hidden_sheet",
		"js-attach.pdf": "javascript", "incremental.pdf": "revisions", "aes256.pdf": "encrypted", "simple.pdf": "info.author"} {
		if !has(f, c) {
			t.Errorf("%s : %s absent (%v)", f, c, codes[f])
		}
	}
}
