package form

import (
	"errors"
	"os"
	"testing"

	"github.com/maxb1906/feuillet/internal/pdf"
)

func s(v string) pdf.String { return pdf.String{Data: []byte(v)} }

func ap(w *pdf.Writer, states ...string) pdf.Dict {
	n := pdf.Dict{"Off": w.Add(&pdf.Stream{Dict: pdf.Dict{"Subtype": pdf.Name("Form"), "BBox": pdf.Array{0.0, 0.0, 10.0, 10.0}}})}
	for _, st := range states {
		n[pdf.Name(st)] = w.Add(&pdf.Stream{Dict: pdf.Dict{"Subtype": pdf.Name("Form"), "BBox": pdf.Array{0.0, 0.0, 10.0, 10.0}}, Raw: []byte("0 0 10 10 re f")})
	}
	return pdf.Dict{"N": n}
}

// sample construit un formulaire : texte, case, radio (2 widgets), liste,
// texte en lecture seule, signature.
func sample(t *testing.T) *pdf.Document {
	w := pdf.NewWriter()
	pages := w.Reserve()
	page := w.Reserve()
	rect := pdf.Array{50.0, 700.0, 250.0, 720.0}
	widget := func(extra pdf.Dict) pdf.Ref {
		d := pdf.Dict{"Type": pdf.Name("Annot"), "Subtype": pdf.Name("Widget"), "Rect": rect, "P": page}
		for k, v := range extra {
			d[k] = v
		}
		return w.Add(d)
	}
	nom := widget(pdf.Dict{"FT": pdf.Name("Tx"), "T": s("nom"), "MaxLen": int64(20)})
	accord := widget(pdf.Dict{"FT": pdf.Name("Btn"), "T": s("accord"), "AP": ap(w, "Oui"), "AS": pdf.Name("Off")})
	radio := w.Reserve()
	ra := widget(pdf.Dict{"Parent": radio, "AP": ap(w, "A"), "AS": pdf.Name("Off")})
	rb := widget(pdf.Dict{"Parent": radio, "AP": ap(w, "B"), "AS": pdf.Name("Off")})
	w.Set(radio, pdf.Dict{"FT": pdf.Name("Btn"), "Ff": int64(1 << 15), "T": s("choix"), "Kids": pdf.Array{ra, rb}})
	ville := widget(pdf.Dict{"FT": pdf.Name("Ch"), "T": s("ville"), "Opt": pdf.Array{s("Liège"), pdf.Array{s("BXL"), s("Bruxelles")}}})
	fixe := widget(pdf.Dict{"FT": pdf.Name("Tx"), "T": s("fixe"), "Ff": int64(1), "V": s("x")})
	sig := widget(pdf.Dict{"FT": pdf.Name("Sig"), "T": s("signature")})
	groupe := w.Add(pdf.Dict{"T": s("adresse"), "Kids": pdf.Array{}})
	rue := widget(pdf.Dict{"FT": pdf.Name("Tx"), "T": s("rue"), "Parent": groupe})
	w.Get(groupe).(pdf.Dict)["Kids"] = pdf.Array{rue}
	w.Set(page, pdf.Dict{"Type": pdf.Name("Page"), "Parent": pages, "MediaBox": pdf.Array{0.0, 0.0, 595.0, 842.0},
		"Annots": pdf.Array{nom, accord, ra, rb, ville, fixe, sig, rue}})
	w.Set(pages, pdf.Dict{"Type": pdf.Name("Pages"), "Kids": pdf.Array{page}, "Count": int64(1)})
	af := w.Add(pdf.Dict{"Fields": pdf.Array{nom, accord, radio, ville, fixe, sig, groupe}})
	w.Root = w.Add(pdf.Dict{"Type": pdf.Name("Catalog"), "Pages": pages, "AcroForm": af})
	b, err := w.Bytes(pdf.WriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := pdf.Open(b, "")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestReadFill(t *testing.T) {
	d := sample(t)
	info, err := Read(d)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*Field{}
	for _, f := range info.Fields {
		got[f.Name] = f
	}
	if len(info.Fields) != 7 || got["choix"].Type != Radio || len(got["choix"].Options) != 2 || got["accord"].Type != Checkbox ||
		got["ville"].Options[1] != "BXL" || !got["fixe"].ReadOnly || got["adresse.rue"] == nil || got["signature"].Type != Signature {
		t.Fatalf("%+v", info.Fields)
	}
	out, n, err := Fill(d, map[string]string{"nom": "Dupont – Émile", "accord": "oui", "choix": "B", "ville": "BXL", "adresse.rue": "Rue Haute 1"})
	if err != nil || n != 5 {
		t.Fatal(n, err)
	}
	d2, err := pdf.Open(out, "")
	if err != nil {
		t.Fatal(err)
	}
	info2, _ := Read(d2)
	vals := map[string]string{}
	for _, f := range info2.Fields {
		vals[f.Name] = f.Value
	}
	if vals["nom"] != "Dupont – Émile" || vals["accord"] != "Oui" || vals["choix"] != "B" || vals["ville"] != "BXL" || vals["adresse.rue"] != "Rue Haute 1" {
		t.Fatalf("%v", vals)
	}
	af, _ := d2.Resolve(d2.Catalog()["AcroForm"]).(pdf.Dict)
	if af["NeedAppearances"] != true {
		t.Error("NeedAppearances absent")
	}
	// État d'apparence des widgets radio.
	for _, f := range info2.Fields {
		if f.Name == "choix" {
			states := []pdf.Name{}
			for _, w := range f.widgets {
				wd, _ := d2.Resolve(w).(pdf.Dict)
				states = append(states, wd.Name("AS"))
			}
			if len(states) != 2 || states[0] != "Off" || states[1] != "B" {
				t.Errorf("AS : %v", states)
			}
		}
		if f.Name == "nom" {
			ap, _ := d2.Resolve(f.dict["AP"]).(pdf.Dict)
			if _, ok := d2.Resolve(ap["N"]).(*pdf.Stream); !ok {
				t.Error("apparence du champ texte absente")
			}
		}
	}
	var fe *FillError
	if _, _, err := Fill(d, map[string]string{"inconnu": "x", "fixe": "y", "choix": "Z", "ville": "Namur", "accord": "peut-être", "signature": "x", "nom": "123456789012345678901"}); !errors.As(err, &fe) || len(fe.Problems) != 7 {
		t.Fatalf("refus : %v", err)
	}
}

func TestNoForm(t *testing.T) {
	w := pdf.NewWriter()
	pages := w.Add(pdf.Dict{"Type": pdf.Name("Pages"), "Kids": pdf.Array{}, "Count": int64(0)})
	w.Root = w.Add(pdf.Dict{"Type": pdf.Name("Catalog"), "Pages": pages, "AcroForm": pdf.Dict{"Fields": pdf.Array{}, "XFA": s("<xdp/>")}})
	b, _ := w.Bytes(pdf.WriteOptions{})
	d, _ := pdf.Open(b, "")
	if _, err := Read(d); !errors.Is(err, ErrXFAOnly) {
		t.Fatal(err)
	}
}

// TestWriteSample régénère internal/testdata/formulaire.pdf (FEUILLET_GEN=1).
func TestWriteSample(t *testing.T) {
	if os.Getenv("FEUILLET_GEN") == "" {
		t.Skip("FEUILLET_GEN=1 pour régénérer")
	}
	if err := os.WriteFile("../testdata/formulaire.pdf", sample(t).Data(), 0o644); err != nil {
		t.Fatal(err)
	}
}
