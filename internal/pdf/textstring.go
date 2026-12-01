package pdf

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// pdfDocHigh : PDFDocEncoding 0x18–0x1F et 0x80–0xAD (le reste = Latin-1).
var pdfDocHigh = map[byte]rune{
	0x18: '˘', 0x19: 'ˇ', 0x1A: 'ˆ', 0x1B: '˙', 0x1C: '˝', 0x1D: '˛', 0x1E: '˚', 0x1F: '˜',
	0x80: '•', 0x81: '†', 0x82: '‡', 0x83: '…', 0x84: '—', 0x85: '–', 0x86: 'ƒ', 0x87: '⁄', 0x88: '‹', 0x89: '›',
	0x8A: '−', 0x8B: '‰', 0x8C: '„', 0x8D: '“', 0x8E: '”', 0x8F: '‘', 0x90: '’', 0x91: '‚', 0x92: '™', 0x93: 'ﬁ',
	0x94: 'ﬂ', 0x95: 'Ł', 0x96: 'Œ', 0x97: 'Š', 0x98: 'Ÿ', 0x99: 'Ž', 0x9A: 'ı', 0x9B: 'ł', 0x9C: 'œ', 0x9D: 'š',
	0x9E: 'ž', 0xA0: '€',
}

// DecodeTextString décode une chaîne texte PDF.
func DecodeTextString(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
		u := make([]uint16, 0, (len(b)-2)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		}
		return string(utf16.Decode(u))
	}
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF && utf8.Valid(b[3:]) {
		return string(b[3:])
	}
	var sb strings.Builder
	for _, c := range b {
		if r, ok := pdfDocHigh[c]; ok {
			sb.WriteRune(r)
		} else {
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

// EncodeTextString encode en PDFDocEncoding si possible, sinon UTF-16BE avec BOM.
func EncodeTextString(s string) String {
	rev := map[rune]byte{}
	for k, v := range pdfDocHigh {
		rev[v] = k
	}
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r < 0x18 || (r >= 0x20 && r < 0x7F) || (r >= 0xA1 && r <= 0xFF && r != 0xAD):
			out = append(out, byte(r))
		case rev[r] != 0:
			out = append(out, rev[r])
		default:
			u := utf16.Encode([]rune(s))
			b := []byte{0xFE, 0xFF}
			for _, x := range u {
				b = append(b, byte(x>>8), byte(x))
			}
			return String{Data: b}
		}
	}
	return String{Data: out}
}
