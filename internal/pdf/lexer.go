package pdf

import (
	"errors"
	"fmt"
	"strconv"
)

// lexer lit des objets PDF dans un tampon.
type lexer struct {
	b   []byte
	pos int
}

// ErrSyntax signale une erreur de syntaxe.
var ErrSyntax = errors.New("syntaxe PDF invalide")

type keyword string

func (l *lexer) skipSpace() {
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		if isSpace(c) {
			l.pos++
			continue
		}
		if c == '%' {
			for l.pos < len(l.b) && l.b[l.pos] != '\n' && l.b[l.pos] != '\r' {
				l.pos++
			}
			continue
		}
		break
	}
}

// token lit le prochain élément : objet simple, délimiteur ([ ] << >>) ou mot-clé.
func (l *lexer) token() (any, error) {
	l.skipSpace()
	if l.pos >= len(l.b) {
		return nil, fmt.Errorf("%w : fin de données", ErrSyntax)
	}
	c := l.b[l.pos]
	switch {
	case c == '/':
		l.pos++
		start := l.pos
		var out []byte
		for l.pos < len(l.b) && !isSpace(l.b[l.pos]) && !isDelim(l.b[l.pos]) {
			if l.b[l.pos] == '#' && l.pos+2 < len(l.b) {
				if v, err := strconv.ParseUint(string(l.b[l.pos+1:l.pos+3]), 16, 8); err == nil {
					out = append(out, byte(v))
					l.pos += 3
					continue
				}
			}
			out = append(out, l.b[l.pos])
			l.pos++
		}
		_ = start
		return Name(out), nil
	case c == '(':
		return l.literal()
	case c == '<':
		if l.pos+1 < len(l.b) && l.b[l.pos+1] == '<' {
			l.pos += 2
			return keyword("<<"), nil
		}
		return l.hexString()
	case c == '>':
		if l.pos+1 < len(l.b) && l.b[l.pos+1] == '>' {
			l.pos += 2
			return keyword(">>"), nil
		}
		l.pos++
		return nil, fmt.Errorf("%w : « > » isolé", ErrSyntax)
	case c == '[' || c == ']' || c == '{' || c == '}':
		l.pos++
		return keyword(string(c)), nil
	case c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9'):
		return l.number()
	}
	start := l.pos
	for l.pos < len(l.b) && !isSpace(l.b[l.pos]) && !isDelim(l.b[l.pos]) {
		l.pos++
	}
	if l.pos == start {
		l.pos++
		return keyword(string(c)), nil
	}
	w := string(l.b[start:l.pos])
	switch w {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null":
		return keyword("null"), nil
	}
	return keyword(w), nil
}

func (l *lexer) number() (any, error) {
	start := l.pos
	real := false
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		if c == '.' {
			real = true
		} else if (c < '0' || c > '9') && c != '-' && c != '+' {
			break
		}
		l.pos++
	}
	s := string(l.b[start:l.pos])
	if !real {
		if v, err := strconv.ParseInt(s, 10, 64); err == nil {
			return v, nil
		}
	}
	// Tolère « --5 », « 5- » et autres écritures produites par des générateurs fautifs.
	for len(s) > 1 && (s[0] == '-' || s[0] == '+') && (s[1] == '-' || s[1] == '+') {
		s = s[1:]
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0.0, nil //nolint:nilerr // nombre illisible lu comme 0 (tolérance des lecteurs PDF)
	}
	return v, nil
}

func (l *lexer) literal() (any, error) {
	l.pos++ // (
	depth := 1
	var out []byte
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		l.pos++
		switch c {
		case '(':
			depth++
			out = append(out, c)
		case ')':
			depth--
			if depth == 0 {
				return String{Data: out}, nil
			}
			out = append(out, c)
		case '\\':
			if l.pos >= len(l.b) {
				break
			}
			e := l.b[l.pos]
			l.pos++
			switch e {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '\r':
				if l.pos < len(l.b) && l.b[l.pos] == '\n' {
					l.pos++
				}
			case '\n':
			default:
				if e >= '0' && e <= '7' {
					v := int(e - '0')
					for k := 0; k < 2 && l.pos < len(l.b) && l.b[l.pos] >= '0' && l.b[l.pos] <= '7'; k++ {
						v = v*8 + int(l.b[l.pos]-'0')
						l.pos++
					}
					out = append(out, byte(v))
				} else {
					out = append(out, e)
				}
			}
		default:
			out = append(out, c)
		}
	}
	return nil, fmt.Errorf("%w : chaîne non terminée", ErrSyntax)
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func (l *lexer) hexString() (any, error) {
	l.pos++ // <
	var out []byte
	var hi byte
	half := false
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		l.pos++
		if c == '>' {
			if half {
				out = append(out, hi<<4)
			}
			return String{Data: out, Hex: true}, nil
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
	return nil, fmt.Errorf("%w : chaîne hexadécimale non terminée", ErrSyntax)
}

// object lit un objet complet (tableaux, dictionnaires, références).
func (l *lexer) object() (Object, error) {
	t, err := l.token()
	if err != nil {
		return nil, err
	}
	return l.objectFrom(t)
}

func (l *lexer) objectFrom(t any) (Object, error) {
	switch v := t.(type) {
	case keyword:
		switch v {
		case "null":
			return nil, nil
		case "[":
			var a Array
			for {
				l.skipSpace()
				if l.pos < len(l.b) && l.b[l.pos] == ']' {
					l.pos++
					return a, nil
				}
				o, err := l.object()
				if err != nil {
					return a, err
				}
				a = append(a, o)
			}
		case "<<":
			d := Dict{}
			for {
				t, err := l.token()
				if err != nil {
					return d, err
				}
				if k, ok := t.(keyword); ok && k == ">>" {
					return d, nil
				}
				key, ok := t.(Name)
				if !ok {
					continue // clé invalide : on l'ignore (PDF abîmés)
				}
				o, err := l.object()
				if err != nil {
					return d, err
				}
				if o != nil {
					d[key] = o
				}
			}
		}
		return nil, fmt.Errorf("%w : mot-clé inattendu %q", ErrSyntax, string(v))
	case int64:
		// Référence « n g R » ?
		save := l.pos
		t2, err := l.token()
		if g, ok := t2.(int64); err == nil && ok {
			t3, err := l.token()
			if k, ok := t3.(keyword); err == nil && ok && k == "R" {
				return Ref{Num: int(v), Gen: int(g)}, nil
			}
		}
		l.pos = save
		return v, nil
	}
	return t, nil
}
