package ops

import (
	"bytes"
	"fmt"
	"math"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

// WatermarkOptions règle le filigrane.
type WatermarkOptions struct {
	Text    string
	Size    float64 // 0 = ajusté à la diagonale
	Opacity float64 // 0–1 (défaut 0,25)
	Angle   float64 // degrés ; -1 = diagonale de la page
	Color   [3]float64
	Under   bool   // sous le contenu (sinon par-dessus)
	Pages   string // plages (vide = toutes)
}

// WinAnsi encode du texte en WinAnsiEncoding (caractères absents → « ? »).
func WinAnsi(s string) []byte {
	special := map[rune]byte{'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88, '‰': 0x89, 'Š': 0x8A,
		'‹': 0x8B, 'Œ': 0x8C, 'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99,
		'š': 0x9A, '›': 0x9B, 'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F}
	var out []byte
	for _, r := range s {
		switch {
		case r >= 0x20 && r < 0x7F, r >= 0xA0 && r <= 0xFF:
			out = append(out, byte(r))
		case special[r] != 0:
			out = append(out, special[r])
		default:
			out = append(out, '?')
		}
	}
	return out
}

// Watermark ajoute un texte en filigrane sur les pages choisies.
func Watermark(src Source, o WatermarkOptions, opt pdf.WriteOptions) ([]byte, error) {
	if o.Opacity <= 0 || o.Opacity > 1 {
		o.Opacity = 0.25
	}
	if o.Color == [3]float64{} {
		o.Color = [3]float64{0.75, 0.1, 0.1}
	}
	pages := src.Doc.Pages()
	idx, err := ParseRanges(o.Pages, len(pages))
	if err != nil {
		return nil, err
	}
	sel := map[int]bool{}
	for _, i := range idx {
		sel[i] = true
	}
	w := pdf.NewWriter()
	tree := pdf.NewPageTree(w)
	font := w.Add(pdf.Dict{"Type": pdf.Name("Font"), "Subtype": pdf.Name("Type1"), "BaseFont": pdf.Name("Helvetica-Bold"), "Encoding": pdf.Name("WinAnsiEncoding")})
	gs := w.Add(pdf.Dict{"Type": pdf.Name("ExtGState"), "ca": o.Opacity, "CA": o.Opacity})
	text := WinAnsi(o.Text)
	for i, p := range pages {
		ref := tree.CopyPage(src.Doc, p, 0)
		if !sel[i] {
			continue
		}
		pd := w.Get(ref).(pdf.Dict)
		res, _ := w.Resolve(pd["Resources"]).(pdf.Dict)
		res = res.Copy()
		fonts, _ := w.Resolve(res["Font"]).(pdf.Dict)
		fonts = fonts.Copy()
		fonts["FeuilletWM"] = font
		res["Font"] = fonts
		gss, _ := w.Resolve(res["ExtGState"]).(pdf.Dict)
		gss = gss.Copy()
		gss["FeuilletWMgs"] = gs
		res["ExtGState"] = gss
		pd["Resources"] = res
		bx := p.CropBox
		pw, ph := bx[2]-bx[0], bx[3]-bx[1]
		angle := o.Angle
		if angle < 0 || (angle == 0 && o.Size == 0) {
			angle = math.Atan2(ph, pw) * 180 / math.Pi
		}
		size := o.Size
		est := 0.62 * float64(len(text)) // largeur moyenne Helvetica-Bold (em)
		if size <= 0 {
			size = math.Min(math.Hypot(pw, ph)*0.8/est, 160)
		}
		tw := est * size
		a := angle * math.Pi / 180
		cx, cy := bx[0]+pw/2, bx[1]+ph/2
		tx := cx - math.Cos(a)*tw/2 + math.Sin(a)*size*0.35
		ty := cy - math.Sin(a)*tw/2 - math.Cos(a)*size*0.35
		var wm bytes.Buffer
		fmt.Fprintf(&wm, "q /FeuilletWMgs gs %.3f %.3f %.3f rg BT /FeuilletWM %.2f Tf %.5f %.5f %.5f %.5f %.2f %.2f Tm ",
			o.Color[0], o.Color[1], o.Color[2], size, math.Cos(a), math.Sin(a), -math.Sin(a), math.Cos(a), tx, ty)
		pdf.Serialize(&wm, pdf.String{Data: text})
		wm.WriteString(" Tj ET Q\n")
		wmRef := w.Add(&pdf.Stream{Dict: pdf.Dict{}, Raw: wm.Bytes()})
		open := w.Add(&pdf.Stream{Dict: pdf.Dict{}, Raw: []byte("q\n")})
		closeRef := w.Add(&pdf.Stream{Dict: pdf.Dict{}, Raw: []byte("\nQ\n")})
		var orig pdf.Array
		switch c := pd["Contents"].(type) {
		case pdf.Array:
			orig = c
		case pdf.Ref:
			if a, ok := w.Resolve(c).(pdf.Array); ok {
				orig = a
			} else {
				orig = pdf.Array{c}
			}
		}
		var contents pdf.Array
		if o.Under {
			contents = append(pdf.Array{wmRef, open}, orig...)
			contents = append(contents, closeRef)
		} else {
			contents = append(pdf.Array{open}, orig...)
			contents = append(contents, closeRef, wmRef)
		}
		pd["Contents"] = contents
	}
	tree.Finish(nil)
	w.Info = w.Add(infoCopy(src.Doc))
	return w.Bytes(opt)
}
