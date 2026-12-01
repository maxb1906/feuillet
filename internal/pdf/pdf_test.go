package pdf

import (
	"bytes"
	a85enc "encoding/ascii85"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const td = "../testdata/"

func open(t *testing.T, name, pw string) *Document {
	t.Helper()
	b, err := os.ReadFile(td + name)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Open(b, pw)
	if err != nil {
		t.Fatalf("%s : %v", name, err)
	}
	return d
}

// verify contrôle un PDF produit avec qpdf (si CASSE_PDF_VERIFY = python du venv de test).
func verify(t *testing.T, data []byte, pw string) map[string]any {
	t.Helper()
	py := os.Getenv("CASSE_PDF_VERIFY")
	if py == "" {
		return nil
	}
	p := filepath.Join(t.TempDir(), "out.pdf")
	_ = os.WriteFile(p, data, 0o600)
	out, err := exec.Command(py, "../../../tools/genpdfcorpus/verify.py", p, pw).Output()
	if err != nil {
		t.Fatalf("vérificateur : %v", err)
	}
	var r map[string]any
	_ = json.Unmarshal(out, &r)
	if r["fatal"] != nil {
		t.Fatalf("qpdf refuse le fichier produit : %v", r["fatal"])
	}
	if errs, _ := r["errors"].([]any); len(errs) > 0 {
		t.Fatalf("qpdf signale : %v", errs)
	}
	return r
}

func TestOpenCorpus(t *testing.T) {
	cases := map[string]int{"simple.pdf": 3, "type0.pdf": 1, "objstm.pdf": 3, "linearized.pdf": 3, "incremental.pdf": 4,
		"broken-xref.pdf": 3, "images.pdf": 1, "js-attach.pdf": 3, "signed.pdf": 3, "signed-modified.pdf": 4, "signed-twice.pdf": 3,
		"signed-ts.pdf": 3, "signed-ecdsa.pdf": 3, "signed-tampered.pdf": 3}
	for name, n := range cases {
		d := open(t, name, "")
		if got := len(d.Pages()); got != n {
			t.Errorf("%s : %d pages au lieu de %d", name, got, n)
		}
		if name == "broken-xref.pdf" && !d.Repaired {
			t.Error("réparation non signalée")
		}
		if name == "simple.pdf" || name == "objstm.pdf" || name == "linearized.pdf" {
			if c := d.Contents(d.Pages()[0]); !bytes.Contains(c, []byte("Page 1 de 3")) {
				t.Errorf("%s : contenu de page illisible", name)
			}
			if d.Info()["Author"].(String).Text() != "Jean Dupont" {
				t.Errorf("%s : Info", name)
			}
		}
	}
	if d := open(t, "incremental.pdf", ""); d.Revisions != 2 || d.Info()["Title"].(String).Text() != "Titre modifié" {
		t.Errorf("incrémental : %d révisions, titre %q", d.Revisions, d.Info()["Title"])
	}
}

func TestEncrypted(t *testing.T) {
	for _, f := range []string{"rc4-40.pdf", "rc4-128.pdf", "aes128.pdf", "aes256.pdf"} {
		b, _ := os.ReadFile(td + f)
		if _, err := Open(b, ""); !errors.Is(err, ErrPassword) {
			t.Errorf("%s ouvert sans mot de passe : %v", f, err)
		}
		if _, err := Open(b, "faux"); !errors.Is(err, ErrPassword) {
			t.Errorf("%s ouvert avec un faux mot de passe", f)
		}
		for _, pw := range []string{"utilisateur", "proprietaire"} {
			d, err := Open(b, pw)
			if err != nil {
				t.Fatalf("%s/%s : %v", f, pw, err)
			}
			if c := d.Contents(d.Pages()[1]); !bytes.Contains(c, []byte("Page 2 de 3")) {
				t.Errorf("%s/%s : déchiffrement du contenu incorrect", f, pw)
			}
			if a := d.Info()["Author"].(String).Text(); a != "Jean Dupont" {
				t.Errorf("%s/%s : chaîne déchiffrée %q", f, pw, a)
			}
			if _, _, owner := d.EncryptionInfo(); owner != (pw == "proprietaire") {
				t.Errorf("%s : authentification propriétaire mal détectée", f)
			}
		}
	}
	d := open(t, "aes256-nouser.pdf", "")
	if algo, _, _ := d.EncryptionInfo(); algo != "AES-256" || len(d.Pages()) != 3 {
		t.Error("AES-256 sans mot de passe utilisateur")
	}
}

func rewrite(t *testing.T, d *Document, opt WriteOptions) []byte {
	t.Helper()
	w := NewWriter()
	tree := NewPageTree(w)
	for _, p := range d.Pages() {
		tree.CopyPage(d, p, 0)
	}
	tree.Finish(nil)
	w.Info = w.Add(w.Copy(d, d.Info()))
	b, err := w.Bytes(opt)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRoundTripAndEncryptWrite(t *testing.T) {
	src := open(t, "objstm.pdf", "")
	plain := rewrite(t, src, WriteOptions{})
	d2, err := Open(plain, "")
	if err != nil || len(d2.Pages()) != 3 || !strings.Contains(string(d2.Contents(d2.Pages()[2])), "Page 3 de 3") {
		t.Fatal("relecture", err)
	}
	if r := verify(t, plain, ""); r != nil && r["pages"].(float64) != 3 {
		t.Fatal(r)
	}
	for _, algo := range []string{"aes256", "aes128", "rc4-128"} {
		enc := rewrite(t, src, WriteOptions{Encrypt: &EncryptOptions{UserPassword: "abc", OwnerPassword: "xyz", Algorithm: algo, Print: true}})
		if _, err := Open(enc, ""); !errors.Is(err, ErrPassword) {
			t.Fatalf("%s : ouvert sans mot de passe", algo)
		}
		for _, pw := range []string{"abc", "xyz"} {
			d3, err := Open(enc, pw)
			if err != nil || !strings.Contains(string(d3.Contents(d3.Pages()[0])), "Page 1 de 3") || d3.Info()["Author"].(String).Text() != "Jean Dupont" {
				t.Fatalf("%s/%s : %v", algo, pw, err)
			}
		}
		if r := verify(t, enc, "abc"); r != nil && (r["pages"].(float64) != 3 || r["encrypted"] != true) {
			t.Fatalf("%s : %v", algo, r)
		}
	}
}

func TestFilters(t *testing.T) {
	src := []byte("Bonjour, Feuillet ! 0123456789 0123456789 0123456789")
	a85 := make([]byte, a85enc.MaxEncodedLen(len(src)))
	a85 = append(a85[:a85enc.Encode(a85, src)], '~', '>')
	for name, enc := range map[Name][]byte{"ASCIIHexDecode": []byte("426f6e6a6f7572>"), "ASCII85Decode": a85} {
		out, _, err := Decode(enc, Dict{"Filter": name}, func(o Object) Object { return o }, false)
		if err != nil || !bytes.HasPrefix(src, out) {
			t.Errorf("%s : %q %v", name, out, err)
		}
	}
	out, _, err := Decode(Deflate(src), Dict{"Filter": Name("FlateDecode")}, func(o Object) Object { return o }, false)
	if err != nil || !bytes.Equal(out, src) {
		t.Fatal("Flate")
	}
	rl, _, _ := Decode([]byte{2, 'a', 'b', 'c', 254, 'x', 128}, Dict{"Filter": Name("RunLengthDecode")}, func(o Object) Object { return o }, false)
	if string(rl) != "abcxxx" {
		t.Fatalf("RunLength %q", rl)
	}
}

func TestTextString(t *testing.T) {
	for _, s := range []string{"Élève à Liège", "œuvre — €", "Łódź ∑"} {
		if got := EncodeTextString(s).Text(); got != s {
			t.Errorf("%q → %q", s, got)
		}
	}
}
