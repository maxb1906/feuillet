package pdf

import (
	"strconv"
	"strings"
	"unicode/utf16"
)

// Font décode les codes de caractères d'une police en texte et largeurs.
type Font struct {
	Name     string
	Subtype  Name
	twoByte  bool
	toUni    map[int]string
	codeLens []int // longueurs de code de l'espace de codes (ToUnicode / CMap)
	enc      [256]rune
	widths   map[int]float64 // largeur en millièmes d'em
	dw       float64
	Vertical bool
}

var standardEncoding = func() [256]rune {
	var e [256]rune
	for i := 0x20; i < 0x7F; i++ {
		e[i] = rune(i)
	}
	e[0x27], e[0x60] = '’', '‘'
	for k, v := range map[int]rune{0xA1: '¡', 0xA2: '¢', 0xA3: '£', 0xA4: '⁄', 0xA5: '¥', 0xA6: 'ƒ', 0xA7: '§', 0xA8: '¤', 0xA9: '\'', 0xAA: '“',
		0xAB: '«', 0xAC: '‹', 0xAD: '›', 0xAE: 'ﬁ', 0xAF: 'ﬂ', 0xB1: '–', 0xB2: '†', 0xB3: '‡', 0xB4: '·', 0xB6: '¶', 0xB7: '•', 0xB8: '‚',
		0xB9: '„', 0xBA: '”', 0xBB: '»', 0xBC: '…', 0xBD: '‰', 0xBF: '¿', 0xC1: '`', 0xC2: '´', 0xC3: 'ˆ', 0xC4: '˜', 0xC5: '¯', 0xC6: '˘',
		0xC7: '˙', 0xC8: '¨', 0xCA: '˚', 0xCB: '¸', 0xCD: '˝', 0xCE: '˛', 0xCF: 'ˇ', 0xD0: '—', 0xE1: 'Æ', 0xE3: 'ª', 0xE8: 'Ł', 0xE9: 'Ø',
		0xEA: 'Œ', 0xEB: 'º', 0xF1: 'æ', 0xF5: 'ı', 0xF8: 'ł', 0xF9: 'ø', 0xFA: 'œ', 0xFB: 'ß'} {
		e[k] = v
	}
	return e
}()

func latin(high map[byte]rune) [256]rune {
	var e [256]rune
	for i := 0x20; i < 0x7F; i++ {
		e[i] = rune(i)
	}
	for k, v := range high {
		e[k] = v
	}
	return e
}

var winAnsiEncoding = latin(winAnsiHigh)
var macRomanEncoding = latin(macRomanHigh)

// GlyphRune résout un nom de glyphe (AGL courante, uniXXXX, uXXXX[XX]).
func GlyphRune(n string) (rune, bool) {
	if r, ok := glyphNames[n]; ok {
		return r, true
	}
	if base, _, ok := strings.Cut(n, "."); ok && base != "" {
		if r, ok := glyphNames[base]; ok {
			return r, true
		}
		n = base
	}
	if strings.HasPrefix(n, "uni") && len(n) >= 7 {
		if v, err := strconv.ParseUint(n[3:7], 16, 32); err == nil {
			return rune(v), true
		}
	}
	if strings.HasPrefix(n, "u") && len(n) >= 5 && len(n) <= 7 {
		if v, err := strconv.ParseUint(n[1:], 16, 32); err == nil {
			return rune(v), true
		}
	}
	return 0, false
}

// LoadFont construit le décodeur d'une police.
func (d *Document) LoadFont(fd Dict, name string) *Font {
	f := &Font{Name: name, Subtype: fd.Name("Subtype"), widths: map[int]float64{}, dw: 1000}
	if bf := d.Resolve(fd["BaseFont"]); bf != nil {
		if n, ok := bf.(Name); ok {
			f.Name = string(n)
		}
	}
	if f.Subtype == "Type0" {
		f.twoByte = true
		if enc, ok := d.Resolve(fd["Encoding"]).(Name); ok && strings.HasSuffix(string(enc), "-V") {
			f.Vertical = true
		}
		if desc, ok := d.Resolve(fd["DescendantFonts"]).(Array); ok && len(desc) > 0 {
			if cid, ok := d.Resolve(desc[0]).(Dict); ok {
				if v, ok := Num(d.Resolve(cid["DW"])); ok {
					f.dw = v
				}
				if w, ok := d.Resolve(cid["W"]).(Array); ok {
					for i := 0; i < len(w); {
						first, ok := Num(d.Resolve(w[i]))
						if !ok || i+1 >= len(w) {
							break
						}
						if arr, ok := d.Resolve(w[i+1]).(Array); ok {
							for k, x := range arr {
								v, _ := Num(d.Resolve(x))
								f.widths[int(first)+k] = v
							}
							i += 2
							continue
						}
						if i+2 >= len(w) {
							break
						}
						last, _ := Num(d.Resolve(w[i+1]))
						v, _ := Num(d.Resolve(w[i+2]))
						for c := int(first); c <= int(last) && c-int(first) < 65536; c++ {
							f.widths[c] = v
						}
						i += 3
					}
				}
			}
		}
	} else {
		f.dw = 0
		base := Name("")
		var diffs Array
		switch e := d.Resolve(fd["Encoding"]).(type) {
		case Name:
			base = e
		case Dict:
			base = e.Name("BaseEncoding")
			diffs, _ = d.Resolve(e["Differences"]).(Array)
		}
		switch base {
		case "WinAnsiEncoding":
			f.enc = winAnsiEncoding
		case "MacRomanEncoding":
			f.enc = macRomanEncoding
		default:
			f.enc = standardEncoding
			if strings.Contains(f.Name, "Symbol") || strings.Contains(f.Name, "Dingbats") {
				for i := range f.enc {
					f.enc[i] = 0
				}
			}
		}
		code := 0
		for _, x := range diffs {
			switch v := d.Resolve(x).(type) {
			case int64:
				code = int(v)
			case float64:
				code = int(v)
			case Name:
				if code >= 0 && code < 256 {
					if r, ok := GlyphRune(string(v)); ok {
						f.enc[code] = r
					}
				}
				code++
			}
		}
		if ws, ok := d.Resolve(fd["Widths"]).(Array); ok {
			fc, _ := Num(d.Resolve(fd["FirstChar"]))
			for i, x := range ws {
				v, _ := Num(d.Resolve(x))
				f.widths[int(fc)+i] = v
			}
		}
		if f.Subtype == "Type3" {
			// Les largeurs Type3 sont en unités glyphes : FontMatrix ≈ 0,001 dans la majorité des cas.
			if fm, ok := d.Resolve(fd["FontMatrix"]).(Array); ok && len(fm) == 6 {
				if a, ok := Num(d.Resolve(fm[0])); ok && a != 0 {
					for k, v := range f.widths {
						f.widths[k] = v * a * 1000
					}
				}
			}
		}
	}
	if tu, ok := d.Resolve(fd["ToUnicode"]).(*Stream); ok {
		if b, _, err := d.StreamData(tu, false); err == nil {
			f.toUni, f.codeLens = parseCMap(b)
		}
	}
	return f
}

// standard14Width : largeur moyenne approximative pour les polices standard
// sans /Widths (documents anciens). Courier est à chasse fixe.
func (f *Font) standard14Width() float64 {
	switch {
	case strings.Contains(f.Name, "Courier"):
		return 600
	case strings.Contains(f.Name, "Times"):
		return 480
	}
	return 556
}

// Glyph est un code décodé.
type Glyph struct {
	Code  int
	Text  string
	Width float64 // millièmes d'em
	Bytes int
	Space bool // code d'un seul octet 32 (espacement de mot Tw)
}

// Decode découpe une chaîne en glyphes.
func (f *Font) Decode(b []byte) []Glyph {
	var out []Glyph
	for i := 0; i < len(b); {
		n := 1
		if f.twoByte {
			n = 2
		}
		if len(f.codeLens) > 0 && !f.twoByte {
			n = 1
		} else if len(f.codeLens) > 0 {
			n = f.codeLens[0]
			for _, l := range f.codeLens {
				if i+l <= len(b) {
					code := 0
					for k := 0; k < l; k++ {
						code = code<<8 | int(b[i+k])
					}
					if _, ok := f.toUni[code]; ok {
						n = l
						break
					}
				}
			}
		}
		if i+n > len(b) {
			n = len(b) - i
		}
		code := 0
		for k := 0; k < n; k++ {
			code = code<<8 | int(b[i+k])
		}
		g := Glyph{Code: code, Bytes: n, Space: n == 1 && code == 32}
		if s, ok := f.toUni[code]; ok {
			g.Text = s
		} else if !f.twoByte && code < 256 && f.enc[code] != 0 {
			g.Text = string(f.enc[code])
		} else if !f.twoByte && code >= 32 && code < 127 {
			g.Text = string(rune(code))
		}
		if w, ok := f.widths[code]; ok {
			g.Width = w
		} else if f.twoByte {
			g.Width = f.dw
		} else if len(f.widths) == 0 {
			g.Width = f.standard14Width()
		}
		out = append(out, g)
		i += n
	}
	return out
}

// parseCMap lit un CMap ToUnicode (bfchar, bfrange, codespacerange).
func parseCMap(b []byte) (map[int]string, []int) {
	m := map[int]string{}
	lens := map[int]bool{}
	l := &lexer{b: b}
	hexInt := func(o Object) (int, int, bool) {
		s, ok := o.(String)
		if !ok {
			return 0, 0, false
		}
		v := 0
		for _, c := range s.Data {
			v = v<<8 | int(c)
		}
		return v, len(s.Data), true
	}
	uni := func(o Object) string {
		s, ok := o.(String)
		if !ok {
			return ""
		}
		u := make([]uint16, 0, len(s.Data)/2)
		for i := 0; i+1 < len(s.Data); i += 2 {
			u = append(u, uint16(s.Data[i])<<8|uint16(s.Data[i+1]))
		}
		return string(utf16.Decode(u))
	}
	var stack []Object
	for {
		t, err := l.token()
		if err != nil {
			break
		}
		k, isKw := t.(keyword)
		if !isKw || k == "[" {
			o, err := l.objectFrom(t)
			if err != nil {
				break
			}
			stack = append(stack, o)
			continue
		}
		switch k {
		case "endcodespacerange":
			for i := 0; i+1 < len(stack); i += 2 {
				if _, n, ok := hexInt(stack[i]); ok {
					lens[n] = true
				}
			}
		case "endbfchar":
			for i := 0; i+1 < len(stack); i += 2 {
				if c, n, ok := hexInt(stack[i]); ok {
					m[c] = uni(stack[i+1])
					lens[n] = true
				}
			}
		case "endbfrange":
			for i := 0; i+2 < len(stack); i += 3 {
				lo, n, ok1 := hexInt(stack[i])
				hi, _, ok2 := hexInt(stack[i+1])
				if !ok1 || !ok2 || hi < lo || hi-lo > 65535 {
					continue
				}
				lens[n] = true
				switch dst := stack[i+2].(type) {
				case Array:
					for k := 0; k <= hi-lo && k < len(dst); k++ {
						m[lo+k] = uni(dst[k])
					}
				case String:
					base := []rune(uni(dst))
					if len(base) == 0 {
						continue
					}
					for c := lo; c <= hi; c++ {
						r := append([]rune(nil), base...)
						r[len(r)-1] += rune(c - lo)
						m[c] = string(r)
					}
				}
			}
		}
		stack = stack[:0]
	}
	var ls []int
	for _, n := range []int{2, 1, 3, 4} {
		if lens[n] {
			ls = append(ls, n)
		}
	}
	return m, ls
}
