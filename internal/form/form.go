// Package form lit et remplit les formulaires AcroForm d'un PDF. Le
// remplissage est une mise à jour incrémentale (octets d'origine conservés) :
// valeurs /V, état /AS des cases et boutons radio, apparence simple des
// champs texte et /NeedAppearances. Les formulaires XFA dynamiques (sans
// champs AcroForm) sont refusés.
package form

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/maxb1906/feuillet/internal/pdf"
)

// Types de champs.
const (
	Text      = "text"
	Checkbox  = "checkbox"
	Radio     = "radio"
	Choice    = "choice"
	Signature = "signature"
	Button    = "button"
)

// Field est un champ terminal.
type Field struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Value    string   `json:"value"`
	Options  []string `json:"options,omitempty"` // choix possibles, états « coché » des cases et radios
	ReadOnly bool     `json:"read_only,omitempty"`
	Required bool     `json:"required,omitempty"`
	MaxLen   int      `json:"max_len,omitempty"`
	ref      pdf.Ref
	dict     pdf.Dict
	widgets  []pdf.Ref
	flags    int64
}

// Info décrit le formulaire.
type Info struct {
	Fields []*Field `json:"fields"`
	XFA    bool     `json:"xfa"` // présence de XFA (ignoré au remplissage si des champs AcroForm existent)
}

// Erreurs.
var (
	ErrNoForm  = errors.New("aucun formulaire AcroForm")
	ErrXFAOnly = errors.New("formulaire XFA dynamique : non pris en charge")
)

func str(d *pdf.Document, o pdf.Object) string {
	switch v := d.Resolve(o).(type) {
	case pdf.String:
		return v.Text()
	case pdf.Name:
		return string(v)
	}
	return ""
}

func acroForm(d *pdf.Document) (pdf.Dict, pdf.Object) {
	raw := d.Catalog()["AcroForm"]
	af, _ := d.Resolve(raw).(pdf.Dict)
	return af, raw
}

// Read lit les champs du formulaire.
func Read(d *pdf.Document) (*Info, error) {
	af, _ := acroForm(d)
	if af == nil {
		return nil, ErrNoForm
	}
	info := &Info{XFA: af["XFA"] != nil}
	byName := map[string]*Field{}
	var walk func(o pdf.Object, prefix string, inh pdf.Dict, depth int)
	walk = func(o pdf.Object, prefix string, inh pdf.Dict, depth int) {
		if depth > 32 {
			return
		}
		ref, _ := o.(pdf.Ref)
		n, ok := d.Resolve(o).(pdf.Dict)
		if !ok {
			return
		}
		name := prefix
		if t := str(d, n["T"]); t != "" {
			if name != "" {
				name += "."
			}
			name += t
		}
		h := inh.Copy()
		for _, k := range []pdf.Name{"FT", "Ff", "V", "Opt", "MaxLen", "DA"} {
			if v, ok := n[k]; ok {
				h[k] = v
			}
		}
		kids, _ := d.Resolve(n["Kids"]).(pdf.Array)
		// Les enfants sans /T sont des widgets du champ courant.
		var fieldKids []pdf.Object
		var widgets []pdf.Ref
		for _, k := range kids {
			kd, _ := d.Resolve(k).(pdf.Dict)
			if kd == nil {
				continue
			}
			if kd["T"] == nil {
				if r, ok := k.(pdf.Ref); ok {
					widgets = append(widgets, r)
				}
			} else {
				fieldKids = append(fieldKids, k)
			}
		}
		if len(fieldKids) > 0 {
			for _, k := range fieldKids {
				walk(k, name, h, depth+1)
			}
			return
		}
		if n.Name("Subtype") == "Widget" && ref.Num != 0 {
			widgets = append(widgets, ref)
		}
		f := &Field{Name: name, ref: ref, dict: n, widgets: widgets}
		f.flags, _ = h.Int("Ff")
		f.ReadOnly, f.Required = f.flags&1 != 0, f.flags&2 != 0
		if m, ok := h.Int("MaxLen"); ok {
			f.MaxLen = int(m)
		}
		switch h.Name("FT") {
		case "Tx":
			f.Type = Text
		case "Ch":
			f.Type = Choice
			opts, _ := d.Resolve(h["Opt"]).(pdf.Array)
			for _, o := range opts {
				if a, ok := d.Resolve(o).(pdf.Array); ok && len(a) == 2 {
					o = a[0] // [export affiché]
				}
				f.Options = append(f.Options, str(d, o))
			}
		case "Sig":
			f.Type = Signature
		case "Btn":
			switch {
			case f.flags&(1<<16) != 0:
				f.Type = Button
			case f.flags&(1<<15) != 0:
				f.Type = Radio
			default:
				f.Type = Checkbox
			}
			f.Options = onStates(d, widgets)
		default:
			return
		}
		f.Value = str(d, h["V"])
		if prev, dup := byName[name]; dup && name != "" {
			prev.widgets = append(prev.widgets, widgets...)
			return
		}
		byName[name] = f
		info.Fields = append(info.Fields, f)
	}
	fields, _ := d.Resolve(af["Fields"]).(pdf.Array)
	for _, o := range fields {
		walk(o, "", pdf.Dict{}, 0)
	}
	if len(info.Fields) == 0 && info.XFA {
		return info, ErrXFAOnly
	}
	return info, nil
}

// onStates : noms d'apparence « activés » des widgets (tout sauf /Off).
func onStates(d *pdf.Document, widgets []pdf.Ref) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range widgets {
		wd, _ := d.Resolve(w).(pdf.Dict)
		ap, _ := d.Resolve(wd["AP"]).(pdf.Dict)
		n, _ := d.Resolve(ap["N"]).(pdf.Dict)
		for _, k := range n.Keys() {
			if k != "Off" && !seen[string(k)] {
				seen[string(k)] = true
				out = append(out, string(k))
			}
		}
	}
	sort.Strings(out)
	return out
}

// FillError liste les valeurs refusées.
type FillError struct{ Problems []string }

func (e *FillError) Error() string { return strings.Join(e.Problems, " ; ") }

func truthy(v string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "oui", "ja", "yes", "on", "x":
		return true, true
	case "0", "false", "non", "nee", "no", "off", "":
		return false, true
	}
	return false, false
}

// Fill remplit les champs (nom complet → valeur) ; renvoie le nouveau PDF et
// le nombre de champs remplis. Toutes les valeurs sont vérifiées avant
// toute écriture.
func Fill(d *pdf.Document, values map[string]string) ([]byte, int, error) {
	info, err := Read(d)
	if err != nil {
		return nil, 0, err
	}
	byName := map[string]*Field{}
	for _, f := range info.Fields {
		byName[f.Name] = f
	}
	var problems []string
	names := make([]string, 0, len(values))
	for n := range values {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f := byName[n]
		v := values[n]
		switch {
		case f == nil:
			problems = append(problems, fmt.Sprintf("%s : champ inconnu", n))
		case f.ReadOnly:
			problems = append(problems, fmt.Sprintf("%s : champ en lecture seule", n))
		case f.Type == Signature || f.Type == Button:
			problems = append(problems, fmt.Sprintf("%s : champ %s non remplissable", n, f.Type))
		case f.ref.Num == 0:
			problems = append(problems, fmt.Sprintf("%s : champ non modifiable (objet direct)", n))
		case f.Type == Text && f.MaxLen > 0 && len([]rune(v)) > f.MaxLen:
			problems = append(problems, fmt.Sprintf("%s : %d caractères au plus", n, f.MaxLen))
		case f.Type == Checkbox:
			if _, ok := truthy(v); !ok && !contains(f.Options, v) {
				problems = append(problems, fmt.Sprintf("%s : valeur %q (oui/non ou %s)", n, v, strings.Join(f.Options, ", ")))
			}
		case f.Type == Radio && v != "" && !contains(f.Options, v):
			problems = append(problems, fmt.Sprintf("%s : valeur %q (choix : %s)", n, v, strings.Join(f.Options, ", ")))
		case f.Type == Choice && v != "" && f.flags&(1<<18) == 0 && !contains(f.Options, v):
			problems = append(problems, fmt.Sprintf("%s : valeur %q (choix : %s)", n, v, strings.Join(f.Options, ", ")))
		}
	}
	if len(problems) > 0 {
		return nil, 0, &FillError{Problems: problems}
	}
	u, err := d.NewUpdate()
	if err != nil {
		return nil, 0, err
	}
	for _, n := range names {
		f, v := byName[n], values[n]
		fd := f.dict.Copy()
		switch f.Type {
		case Text, Choice:
			fd["V"] = pdf.EncodeTextString(v)
		case Checkbox, Radio:
			state := pdf.Name("Off")
			if f.Type == Checkbox {
				if on, ok := truthy(v); ok && on && len(f.Options) > 0 {
					state = pdf.Name(f.Options[0])
				} else if !ok {
					state = pdf.Name(v)
				}
			} else if v != "" {
				state = pdf.Name(v)
			}
			fd["V"] = state
			for _, w := range f.widgets {
				wd := widgetDict(u, w, f, fd)
				ap, _ := d.Resolve(wd["AP"]).(pdf.Dict)
				nd, _ := d.Resolve(ap["N"]).(pdf.Dict)
				if _, ok := nd[state]; ok {
					wd["AS"] = state
				} else {
					wd["AS"] = pdf.Name("Off")
				}
				if w.Num == f.ref.Num {
					fd = wd
				} else {
					u.Set(w, wd)
				}
			}
		}
		if f.Type == Text {
			for _, w := range f.widgets {
				wd := widgetDict(u, w, f, fd)
				if ap := textAppearance(d, wd, v); ap != nil {
					wd["AP"] = pdf.Dict{"N": u.Add(ap)}
				}
				if w.Num == f.ref.Num {
					fd = wd
				} else {
					u.Set(w, wd)
				}
			}
		}
		u.Set(f.ref, fd)
	}
	// NeedAppearances : le lecteur régénère l'apparence s'il le peut.
	af, raw := acroForm(d)
	af = af.Copy()
	af["NeedAppearances"] = true
	if r, ok := raw.(pdf.Ref); ok {
		u.Set(r, af)
	} else {
		root, _ := d.Trailer["Root"].(pdf.Ref)
		cat := d.Catalog().Copy()
		cat["AcroForm"] = af
		u.Set(root, cat)
	}
	out, err := u.Bytes()
	return out, len(names), err
}

func widgetDict(u *pdf.Update, w pdf.Ref, f *Field, fd pdf.Dict) pdf.Dict {
	if w.Num == f.ref.Num {
		return fd
	}
	wd, _ := u.Get(w).(pdf.Dict)
	return wd.Copy()
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// winAnsi convertit en WinAnsiEncoding (caractères hors table : « ? »).
func winAnsi(s string) []byte {
	extra := map[rune]byte{'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88, '‰': 0x89, 'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C, 'Ž': 0x8E,
		'‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B, 'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F}
	var b []byte
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b = append(b, ' ')
		case r >= 0x20 && r < 0x7F, r >= 0xA0 && r <= 0xFF:
			b = append(b, byte(r))
		default:
			if c, ok := extra[r]; ok {
				b = append(b, c)
			} else {
				b = append(b, '?')
			}
		}
	}
	return b
}

// textAppearance : apparence simple d'un champ texte (Helvetica, une ligne).
func textAppearance(d *pdf.Document, wd pdf.Dict, v string) *pdf.Stream {
	rect, _ := d.Resolve(wd["Rect"]).(pdf.Array)
	if len(rect) != 4 {
		return nil
	}
	var r [4]float64
	for i := range r {
		r[i], _ = pdf.Num(d.Resolve(rect[i]))
	}
	w, h := r[2]-r[0], r[3]-r[1]
	if w < 0 {
		w = -w
	}
	if h < 0 {
		h = -h
	}
	size := min(10, max(4, h-4))
	var s bytes.Buffer
	s.WriteString("/Tx BMC q BT /Helv ")
	fmt.Fprintf(&s, "%.1f Tf 0 g 2 %.2f Td ", size, (h-size)/2+size*0.22)
	pdf.Serialize(&s, pdf.String{Data: winAnsi(v)})
	s.WriteString(" Tj ET Q EMC")
	font := pdf.Dict{"Type": pdf.Name("Font"), "Subtype": pdf.Name("Type1"), "BaseFont": pdf.Name("Helvetica"), "Encoding": pdf.Name("WinAnsiEncoding")}
	return &pdf.Stream{Dict: pdf.Dict{"Type": pdf.Name("XObject"), "Subtype": pdf.Name("Form"), "BBox": pdf.Array{0.0, 0.0, w, h},
		"Resources": pdf.Dict{"Font": pdf.Dict{"Helv": font}}}, Raw: s.Bytes()}
}
