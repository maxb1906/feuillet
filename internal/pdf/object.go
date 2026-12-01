// Package pdf est le moteur PDF de Feuillet, écrit sans dépendance réseau
// (ni pdfcpu, ni crypto/x509) : lecture (xref classiques et en flux, flux
// d'objets, réparation), filtres, chiffrement standard RC4/AES-128/AES-256
// en lecture et en écriture, et réécriture complète de documents.
package pdf

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
)

// Object est un objet PDF : nil (null), bool, int64, float64, Name,
// String, Array, Dict, *Stream ou Ref.
type Object any

// Name est un nom PDF (sans la barre oblique).
type Name string

// String est une chaîne PDF (octets bruts).
type String struct {
	Data []byte
	Hex  bool
}

// Text décode une chaîne texte PDF (UTF-16BE avec BOM, UTF-8 avec BOM, ou PDFDocEncoding).
func (s String) Text() string { return DecodeTextString(s.Data) }

// Array est un tableau PDF.
type Array []Object

// Dict est un dictionnaire PDF.
type Dict map[Name]Object

// Ref est une référence indirecte.
type Ref struct {
	Num int
	Gen int
}

func (r Ref) String() string { return fmt.Sprintf("%d %d R", r.Num, r.Gen) }

// Stream est un flux : dictionnaire + données brutes (encodées selon
// /Filter, déjà déchiffrées).
type Stream struct {
	Dict Dict
	Raw  []byte
}

// Get renvoie une entrée (nil si absente).
func (d Dict) Get(k Name) Object { return d[k] }

// Name renvoie une entrée de type nom.
func (d Dict) Name(k Name) Name {
	n, _ := d[k].(Name)
	return n
}

// Int renvoie une entrée entière (sans résolution).
func (d Dict) Int(k Name) (int64, bool) {
	switch v := d[k].(type) {
	case int64:
		return v, true
	case float64:
		return int64(v), true
	}
	return 0, false
}

// Copy renvoie une copie superficielle.
func (d Dict) Copy() Dict {
	o := make(Dict, len(d))
	for k, v := range d {
		o[k] = v
	}
	return o
}

// Keys renvoie les clés triées (sortie déterministe).
func (d Dict) Keys() []Name {
	k := make([]Name, 0, len(d))
	for x := range d {
		k = append(k, x)
	}
	sort.Slice(k, func(i, j int) bool { return k[i] < k[j] })
	return k
}

// Num convertit un nombre PDF en float64.
func Num(o Object) (float64, bool) {
	switch v := o.(type) {
	case int64:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}

// Serialize écrit un objet (direct) en syntaxe PDF.
func Serialize(buf *bytes.Buffer, o Object) {
	switch v := o.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if v {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case int:
		buf.WriteString(strconv.Itoa(v))
	case int64:
		buf.WriteString(strconv.FormatInt(v, 10))
	case float64:
		s := strconv.FormatFloat(v, 'f', -1, 64)
		if len(s) > 12 {
			s = strconv.FormatFloat(v, 'f', 6, 64)
		}
		buf.WriteString(s)
	case Name:
		buf.WriteByte('/')
		for i := 0; i < len(v); i++ {
			c := v[i]
			if c < 0x21 || c > 0x7e || c == '#' || isDelim(c) {
				fmt.Fprintf(buf, "#%02X", c)
			} else {
				buf.WriteByte(c)
			}
		}
	case String:
		if v.Hex {
			fmt.Fprintf(buf, "<%X>", v.Data)
			return
		}
		buf.WriteByte('(')
		for _, c := range v.Data {
			switch c {
			case '(', ')', '\\':
				buf.WriteByte('\\')
				buf.WriteByte(c)
			case '\r':
				buf.WriteString(`\r`)
			case '\n':
				buf.WriteString(`\n`)
			default:
				buf.WriteByte(c)
			}
		}
		buf.WriteByte(')')
	case Array:
		buf.WriteByte('[')
		for i, x := range v {
			if i > 0 {
				buf.WriteByte(' ')
			}
			Serialize(buf, x)
		}
		buf.WriteByte(']')
	case Dict:
		buf.WriteString("<<")
		for _, k := range v.Keys() {
			Serialize(buf, k)
			buf.WriteByte(' ')
			Serialize(buf, v[k])
		}
		buf.WriteString(">>")
	case Ref:
		fmt.Fprintf(buf, "%d %d R", v.Num, v.Gen)
	case *Stream:
		// Un flux ne peut pas être direct : la sérialisation complète est faite par le Writer.
		Serialize(buf, v.Dict)
	default:
		fmt.Fprintf(buf, "%v", v)
	}
}

func isDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}
