package pdf

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// Matrix est une matrice affine PDF [a b c d e f].
type Matrix [6]float64

// Identity est la matrice identité.
var Identity = Matrix{1, 0, 0, 1, 0, 0}

// Mul renvoie m × n (m appliquée d'abord).
func (m Matrix) Mul(n Matrix) Matrix {
	return Matrix{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

// Apply transforme un point.
func (m Matrix) Apply(x, y float64) (float64, float64) {
	return x*m[0] + y*m[2] + m[4], x*m[1] + y*m[3] + m[5]
}

func matrixOf(a []Object) (Matrix, bool) {
	if len(a) < 6 {
		return Identity, false
	}
	var m Matrix
	for i := 0; i < 6; i++ {
		v, ok := Num(a[len(a)-6+i])
		if !ok {
			return Identity, false
		}
		m[i] = v
	}
	return m, true
}

// Rect est un rectangle en espace page.
type Rect struct{ X0, Y0, X1, Y1 float64 }

// Intersects indique un recouvrement.
func (r Rect) Intersects(o Rect) bool {
	return r.X0 < o.X1 && o.X0 < r.X1 && r.Y0 < o.Y1 && o.Y0 < r.Y1
}

// PlacedGlyph est un glyphe positionné sur la page.
type PlacedGlyph struct {
	Text     string
	Box      Rect
	X, Y     float64 // origine (ligne de base)
	Size     float64 // taille apparente
	Dir      float64 // angle de la ligne de base (radians)
	Op       int     // index de l'opération de texte dans le contenu de la page (-1 si dans un XObject)
	Index    int     // rang du glyphe dans l'opération
	Bytes    int     // octets du code dans la chaîne
	Form     Name    // XObject de formulaire contenant le glyphe ("" = page)
	FontName string
	Adv      float64 // avance en espace texte (unités non mises à l'échelle)
	Scale    float64 // taille de police × échelle horizontale (conversion TJ)
}

type textState struct {
	ctm                  Matrix
	tc, tw, th, tl, rise float64
	fontSize             float64
	font                 *Font
}

// PageGlyphs renvoie les glyphes positionnés d'une page.
func (d *Document) PageGlyphs(p *Page) []PlacedGlyph {
	var out []PlacedGlyph
	fonts := map[string]*Font{}
	d.runContent(d.Contents(p), p.Resources, Identity, "", fonts, &out, 0)
	return out
}

func (d *Document) fontFor(res Dict, name Name, cache map[string]*Font) *Font {
	fd, _ := d.Resolve(d.resDict(res, "Font")[name]).(Dict)
	key := string(name)
	if r, ok := d.resDict(res, "Font")[name].(Ref); ok {
		key = r.String()
	}
	if f, ok := cache[key]; ok {
		return f
	}
	f := &Font{widths: map[int]float64{}}
	if fd != nil {
		f = d.LoadFont(fd, string(name))
	}
	cache[key] = f
	return f
}

func (d *Document) resDict(res Dict, k Name) Dict {
	r, _ := d.Resolve(res[k]).(Dict)
	return r
}

func (d *Document) runContent(content []byte, res Dict, base Matrix, form Name, fonts map[string]*Font, out *[]PlacedGlyph, depth int) {
	if depth > 8 {
		return
	}
	ops := ParseContent(content)
	st := textState{ctm: base, th: 1}
	var stack []textState
	var tm, tlm Matrix
	for oi, op := range ops {
		a := op.Args
		num := func(i int) float64 {
			if i < len(a) {
				v, _ := Num(a[i])
				return v
			}
			return 0
		}
		switch op.Name {
		case "q":
			stack = append(stack, st)
		case "Q":
			if len(stack) > 0 {
				st = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
		case "cm":
			if m, ok := matrixOf(a); ok {
				st.ctm = m.Mul(st.ctm)
			}
		case "BT":
			tm, tlm = Identity, Identity
		case "Tf":
			if len(a) >= 2 {
				if n, ok := a[0].(Name); ok {
					st.font = d.fontFor(res, n, fonts)
				}
				st.fontSize = num(1)
			}
		case "Tc":
			st.tc = num(0)
		case "Tw":
			st.tw = num(0)
		case "Tz":
			st.th = num(0) / 100
		case "TL":
			st.tl = num(0)
		case "Ts":
			st.rise = num(0)
		case "Td":
			tlm = Matrix{1, 0, 0, 1, num(0), num(1)}.Mul(tlm)
			tm = tlm
		case "TD":
			st.tl = -num(1)
			tlm = Matrix{1, 0, 0, 1, num(0), num(1)}.Mul(tlm)
			tm = tlm
		case "Tm":
			if m, ok := matrixOf(a); ok {
				tm, tlm = m, m
			}
		case "T*":
			tlm = Matrix{1, 0, 0, 1, 0, -st.tl}.Mul(tlm)
			tm = tlm
		case "Tj", "'", "\"", "TJ":
			if op.Name == "'" || op.Name == "\"" {
				if op.Name == "\"" && len(a) >= 3 {
					st.tw, st.tc = num(0), num(1)
				}
				tlm = Matrix{1, 0, 0, 1, 0, -st.tl}.Mul(tlm)
				tm = tlm
			}
			if st.font == nil {
				st.font = &Font{widths: map[int]float64{}}
			}
			idx := 0
			show := func(s String) {
				for _, g := range st.font.Decode(s.Data) {
					w0 := g.Width / 1000 * st.fontSize
					adv := (w0 + st.tc) * st.th
					if g.Space {
						adv += st.tw * st.th
					}
					trm := Matrix{st.fontSize * st.th, 0, 0, st.fontSize, 0, st.rise}.Mul(tm).Mul(st.ctm)
					x0, y0 := trm.Apply(0, 0)
					wr := w0 / math.Max(st.fontSize, 1e-9) // largeur en unités de texte
					pts := [4][2]float64{}
					pts[0][0], pts[0][1] = trm.Apply(0, -0.22)
					pts[1][0], pts[1][1] = trm.Apply(wr, -0.22)
					pts[2][0], pts[2][1] = trm.Apply(0, 0.85)
					pts[3][0], pts[3][1] = trm.Apply(wr, 0.85)
					box := Rect{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
					for _, pt := range pts {
						box.X0, box.Y0 = math.Min(box.X0, pt[0]), math.Min(box.Y0, pt[1])
						box.X1, box.Y1 = math.Max(box.X1, pt[0]), math.Max(box.Y1, pt[1])
					}
					size := math.Hypot(trm[2], trm[3])
					opIdx := oi
					if form != "" {
						opIdx = -1
					}
					*out = append(*out, PlacedGlyph{Text: g.Text, Box: box, X: x0, Y: y0, Size: size, Dir: math.Atan2(trm[1], trm[0]),
						Op: opIdx, Index: idx, Bytes: g.Bytes, Form: form, FontName: st.font.Name, Adv: adv, Scale: st.fontSize * st.th})
					idx++
					tm = Matrix{1, 0, 0, 1, adv, 0}.Mul(tm)
				}
			}
			switch op.Name {
			case "TJ":
				if arr, ok := lastArray(a); ok {
					for _, x := range arr {
						switch v := x.(type) {
						case String:
							show(v)
						case int64, float64:
							n, _ := Num(v)
							tm = Matrix{1, 0, 0, 1, -n / 1000 * st.fontSize * st.th, 0}.Mul(tm)
						}
					}
				}
			default:
				if len(a) > 0 {
					if s, ok := a[len(a)-1].(String); ok {
						show(s)
					}
				}
			}
		case "Do":
			if len(a) == 0 {
				continue
			}
			name, _ := a[0].(Name)
			xo, ok := d.Resolve(d.resDict(res, "XObject")[name]).(*Stream)
			if !ok || xo.Dict.Name("Subtype") != "Form" {
				continue
			}
			m := Identity
			if fm, ok := d.Resolve(xo.Dict["Matrix"]).(Array); ok {
				if mm, ok := matrixOf(fm); ok {
					m = mm
				}
			}
			fres, _ := d.Resolve(xo.Dict["Resources"]).(Dict)
			if fres == nil {
				fres = res
			}
			if body, _, err := d.StreamData(xo, false); err == nil {
				f := form
				if f == "" {
					f = name
				}
				d.runContent(body, fres, m.Mul(st.ctm), f, fonts, out, depth+1)
			}
		}
	}
}

func lastArray(a []Object) (Array, bool) {
	if len(a) == 0 {
		return nil, false
	}
	arr, ok := a[len(a)-1].(Array)
	return arr, ok
}

// Line est une ligne de texte reconstituée.
type Line struct {
	Text   string
	Y      float64
	Glyphs []PlacedGlyph
}

// Lines regroupe les glyphes en lignes (lecture gauche → droite, haut → bas).
func Lines(gs []PlacedGlyph) []Line {
	var hs []PlacedGlyph
	for _, g := range gs {
		if g.Text != "" {
			hs = append(hs, g)
		}
	}
	sort.SliceStable(hs, func(i, j int) bool {
		if math.Abs(hs[i].Y-hs[j].Y) > 0.4*math.Max(hs[i].Size, 1) {
			return hs[i].Y > hs[j].Y
		}
		return hs[i].X < hs[j].X
	})
	var lines []Line
	for _, g := range hs {
		if n := len(lines); n > 0 && math.Abs(lines[n-1].Y-g.Y) <= 0.4*math.Max(g.Size, 1) {
			lines[n-1].Glyphs = append(lines[n-1].Glyphs, g)
			continue
		}
		lines = append(lines, Line{Y: g.Y, Glyphs: []PlacedGlyph{g}})
	}
	for i := range lines {
		gl := lines[i].Glyphs
		sort.SliceStable(gl, func(a, b int) bool { return gl[a].X < gl[b].X })
		var sb strings.Builder
		for k, g := range gl {
			if k > 0 {
				prev := gl[k-1]
				gap := g.Box.X0 - prev.Box.X1
				last, _ := lastRune(sb.String())
				if gap > 0.15*math.Max(g.Size, 1) && !unicode.IsSpace(last) && !strings.HasPrefix(g.Text, " ") {
					sb.WriteByte(' ')
				}
			}
			sb.WriteString(g.Text)
		}
		lines[i].Text = strings.TrimRight(sb.String(), " ")
	}
	return lines
}

func lastRune(s string) (rune, bool) {
	r := []rune(s)
	if len(r) == 0 {
		return 0, false
	}
	return r[len(r)-1], true
}

// PageText renvoie le texte d'une page.
func (d *Document) PageText(p *Page) string {
	var sb strings.Builder
	for _, l := range Lines(d.PageGlyphs(p)) {
		sb.WriteString(l.Text)
		sb.WriteByte('\n')
	}
	return sb.String()
}
