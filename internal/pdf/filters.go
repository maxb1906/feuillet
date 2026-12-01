package pdf

import (
	"bytes"
	"compress/lzw"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
)

// ErrUnsupportedFilter : filtre d'image laissé encodé (DCT, JPX, CCITT, JBIG2).
var ErrUnsupportedFilter = errors.New("filtre non décodé")

// MaxDecoded borne la taille décompressée d'un flux (bombes de décompression).
const MaxDecoded = 512 << 20

func filters(d Dict, resolve func(Object) Object) ([]Name, []Dict) {
	var names []Name
	var parms []Dict
	switch f := resolve(d["Filter"]).(type) {
	case Name:
		names = []Name{f}
	case Array:
		for _, x := range f {
			if n, ok := resolve(x).(Name); ok {
				names = append(names, n)
			}
		}
	}
	switch p := resolve(d["DecodeParms"]).(type) {
	case Dict:
		parms = []Dict{p}
	case Array:
		for _, x := range p {
			dp, _ := resolve(x).(Dict)
			parms = append(parms, dp)
		}
	}
	for len(parms) < len(names) {
		parms = append(parms, nil)
	}
	return names, parms
}

// Decode applique les filtres d'un flux. stopAtImage laisse les filtres
// d'image (DCT…) en place et renvoie leur nom.
func Decode(raw []byte, d Dict, resolve func(Object) Object, stopAtImage bool) ([]byte, Name, error) {
	names, parms := filters(d, resolve)
	data := raw
	for i, n := range names {
		var err error
		switch n {
		case "FlateDecode", "Fl":
			data, err = inflate(data)
		case "ASCIIHexDecode", "AHx":
			data, err = asciiHex(data)
		case "ASCII85Decode", "A85":
			data, err = ascii85(data)
		case "LZWDecode", "LZW":
			early := int64(1)
			if parms[i] != nil {
				if v, ok := parms[i].Int("EarlyChange"); ok {
					early = v
				}
			}
			data, err = lzwDecode(data, early == 1)
		case "RunLengthDecode", "RL":
			data, err = runLength(data)
		case "Crypt":
			continue // filtre Identity : le déchiffrement est déjà fait
		case "DCTDecode", "DCT", "JPXDecode", "CCITTFaxDecode", "CCF", "JBIG2Decode":
			if stopAtImage && i == len(names)-1 {
				return data, n, nil
			}
			return data, n, fmt.Errorf("%w : %s", ErrUnsupportedFilter, n)
		default:
			return data, n, fmt.Errorf("%w : %s", ErrUnsupportedFilter, n)
		}
		if err != nil {
			return data, n, err
		}
		if parms[i] != nil && (n == "FlateDecode" || n == "Fl" || n == "LZWDecode" || n == "LZW") {
			if data, err = predictor(data, parms[i]); err != nil {
				return data, n, err
			}
		}
	}
	return data, "", nil
}

func inflate(b []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		// Certains générateurs omettent l'en-tête zlib : essai en « raw deflate ».
		return rawInflate(b)
	}
	defer func() { _ = zr.Close() }()
	out, err := io.ReadAll(io.LimitReader(zr, MaxDecoded))
	if err != nil && len(out) > 0 {
		return out, nil // flux tronqué : on garde ce qui a été décodé (tolérance des lecteurs)
	}
	return out, err
}

func asciiHex(b []byte) ([]byte, error) {
	var out []byte
	var hi byte
	half := false
	for _, c := range b {
		if c == '>' {
			break
		}
		v, ok := hexVal(c)
		if !ok {
			continue
		}
		if half {
			out = append(out, hi<<4|v)
			half = false
		} else {
			hi, half = v, true
		}
	}
	if half {
		out = append(out, hi<<4)
	}
	return out, nil
}

func ascii85(b []byte) ([]byte, error) {
	var out []byte
	var group [5]byte
	n := 0
	b = bytes.TrimPrefix(bytes.TrimSpace(b), []byte("<~"))
	for _, c := range b {
		if c == '~' {
			break
		}
		if isSpace(c) {
			continue
		}
		if c == 'z' && n == 0 {
			out = append(out, 0, 0, 0, 0)
			continue
		}
		if c < '!' || c > 'u' {
			return out, errors.New("ASCII85 : caractère invalide")
		}
		group[n] = c - '!'
		n++
		if n == 5 {
			v := uint32(0)
			for _, g := range group {
				v = v*85 + uint32(g)
			}
			out = append(out, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
			n = 0
		}
	}
	if n > 0 {
		for i := n; i < 5; i++ {
			group[i] = 84
		}
		v := uint32(0)
		for _, g := range group {
			v = v*85 + uint32(g)
		}
		tmp := []byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
		out = append(out, tmp[:n-1]...)
	}
	return out, nil
}

func lzwDecode(b []byte, early bool) ([]byte, error) {
	if !early {
		r := lzw.NewReader(bytes.NewReader(b), lzw.MSB, 8)
		defer func() { _ = r.Close() }()
		return io.ReadAll(io.LimitReader(r, MaxDecoded))
	}
	return lzwEarly(b)
}

// lzwEarly : LZW « early change » (codes élargis un code plus tôt), utilisé par PDF.
func lzwEarly(b []byte) ([]byte, error) {
	dict := make([][]byte, 4096)
	for i := 0; i < 256; i++ {
		dict[i] = []byte{byte(i)}
	}
	next, width := 258, 9
	var out, prev []byte
	bitpos := 0
	read := func() int {
		if bitpos+width > len(b)*8 {
			return 257
		}
		v := 0
		for i := 0; i < width; i++ {
			byteIdx := (bitpos + i) / 8
			bit := 7 - (bitpos+i)%8
			v = v<<1 | int(b[byteIdx]>>uint(bit)&1)
		}
		bitpos += width
		return v
	}
	for {
		code := read()
		switch code {
		case 256:
			next, width, prev = 258, 9, nil
			continue
		case 257:
			return out, nil
		}
		var entry []byte
		switch {
		case code < next && dict[code] != nil:
			entry = dict[code]
		case code == next && prev != nil:
			entry = append(append([]byte{}, prev...), prev[0])
		default:
			return out, errors.New("LZW : code invalide")
		}
		out = append(out, entry...)
		if len(out) > MaxDecoded {
			return out, errors.New("LZW : flux trop grand")
		}
		if prev != nil && next < 4096 {
			dict[next] = append(append([]byte{}, prev...), entry[0])
			next++
		}
		if next+1 >= 1<<uint(width) && width < 12 {
			width++
		}
		prev = entry
	}
}

func runLength(b []byte) ([]byte, error) {
	var out []byte
	for i := 0; i < len(b); {
		n := int(b[i])
		i++
		switch {
		case n == 128:
			return out, nil
		case n < 128:
			end := min(i+n+1, len(b))
			out = append(out, b[i:end]...)
			i = end
		default:
			if i < len(b) {
				for k := 0; k < 257-n; k++ {
					out = append(out, b[i])
				}
				i++
			}
		}
	}
	return out, nil
}

// predictor applique les prédicteurs TIFF (2) et PNG (10–15).
func predictor(b []byte, p Dict) ([]byte, error) {
	pred, _ := p.Int("Predictor")
	if pred <= 1 {
		return b, nil
	}
	colors, ok := p.Int("Colors")
	if !ok || colors < 1 {
		colors = 1
	}
	bpc, ok := p.Int("BitsPerComponent")
	if !ok || bpc < 1 {
		bpc = 8
	}
	cols, ok := p.Int("Columns")
	if !ok || cols < 1 {
		cols = 1
	}
	bpp := int((colors*bpc + 7) / 8)
	rowLen := int((colors*bpc*cols + 7) / 8)
	if pred == 2 {
		if bpc != 8 {
			return b, nil
		}
		out := append([]byte(nil), b...)
		for r := 0; r+rowLen <= len(out); r += rowLen {
			for i := bpp; i < rowLen; i++ {
				out[r+i] += out[r+i-bpp]
			}
		}
		return out, nil
	}
	var out []byte
	prev := make([]byte, rowLen)
	for i := 0; i+1 <= len(b); i += rowLen + 1 {
		ft := b[i]
		end := min(i+1+rowLen, len(b))
		row := make([]byte, rowLen)
		copy(row, b[i+1:end])
		for x := 0; x < rowLen; x++ {
			var a, c byte
			if x >= bpp {
				a, c = row[x-bpp], prev[x-bpp]
			}
			up := prev[x]
			switch ft {
			case 1:
				row[x] += a
			case 2:
				row[x] += up
			case 3:
				row[x] += byte((int(a) + int(up)) / 2)
			case 4:
				row[x] += paeth(a, up, c)
			}
		}
		out = append(out, row...)
		prev = row
	}
	return out, nil
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))
	switch {
	case pa <= pb && pa <= pc:
		return a
	case pb <= pc:
		return b
	}
	return c
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Deflate compresse avec zlib (niveau par défaut).
func Deflate(b []byte) []byte {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	_, _ = w.Write(b)
	_ = w.Close()
	return buf.Bytes()
}
