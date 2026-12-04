package pdf

import (
	"bytes"
	"os"
	"testing"
)

func TestIncrementalUpdate(t *testing.T) {
	for _, name := range []string{"simple.pdf", "objstm.pdf", "incremental.pdf"} {
		b, err := os.ReadFile("../testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		d, err := Open(b, "")
		if err != nil {
			t.Fatal(err)
		}
		u, err := d.NewUpdate()
		if err != nil {
			t.Fatalf("%s : %v", name, err)
		}
		info := u.Add(Dict{"Title": EncodeTextString("Mis à jour")})
		root, _ := d.Trailer["Root"].(Ref)
		cat := d.Catalog().Copy()
		cat["Lang"] = String{Data: []byte("fr-BE")}
		u.Set(root, cat)
		_ = info
		out, err := u.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(out, b) {
			t.Fatalf("%s : octets d'origine modifiés", name)
		}
		d2, err := Open(out, "")
		if err != nil || d2.Repaired {
			t.Fatalf("%s : relecture %v (réparé : %v)", name, err, d2 != nil && d2.Repaired)
		}
		if s, _ := d2.Catalog()["Lang"].(String); string(s.Data) != "fr-BE" || len(d2.Pages()) != len(d.Pages()) {
			t.Fatalf("%s : mise à jour non lue", name)
		}
		if d2.Revisions != d.Revisions+1 {
			t.Errorf("%s : révisions %d → %d", name, d.Revisions, d2.Revisions)
		}
	}
	b, _ := os.ReadFile("../testdata/aes256.pdf")
	d, _ := Open(b, "utilisateur")
	if _, err := d.NewUpdate(); err == nil {
		t.Error("document chiffré accepté")
	}
}
