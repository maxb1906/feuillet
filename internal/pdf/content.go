package pdf

import "bytes"

// Op est un opérateur de flux de contenu avec ses opérandes.
type Op struct {
	Name string
	Args []Object
	// Pos et End délimitent l'opération dans le flux (réécriture ciblée).
	Pos, End int
	// Inline contient les données d'une image en ligne (BI … ID … EI).
	Inline []byte
}

// ParseContent découpe un flux de contenu en opérations.
func ParseContent(b []byte) []Op {
	l := &lexer{b: b}
	var ops []Op
	var args []Object
	start := -1
	for {
		l.skipSpace()
		if l.pos >= len(b) {
			break
		}
		if start < 0 {
			start = l.pos
		}
		t, err := l.token()
		if err != nil {
			break
		}
		k, isKw := t.(keyword)
		if !isKw || k == "[" || k == "<<" || k == "null" {
			o, err := l.objectFrom(t)
			if err != nil {
				break
			}
			args = append(args, o)
			continue
		}
		if k == "BI" {
			// Image en ligne : paires clé/valeur jusqu'à ID, puis données jusqu'à EI.
			d := Dict{}
			for {
				t2, err := l.token()
				if err != nil {
					return ops
				}
				if kw, ok := t2.(keyword); ok && kw == "ID" {
					break
				}
				if n, ok := t2.(Name); ok {
					v, err := l.object()
					if err != nil {
						return ops
					}
					d[n] = v
				}
			}
			if l.pos < len(b) && isSpace(b[l.pos]) {
				l.pos++
			}
			dataStart := l.pos
			end := findEI(b, dataStart)
			op := Op{Name: "BI", Args: []Object{d}, Pos: start, Inline: b[dataStart:end]}
			l.pos = min(end+2, len(b))
			op.End = l.pos
			ops = append(ops, op)
			args, start = nil, -1
			continue
		}
		ops = append(ops, Op{Name: string(k), Args: args, Pos: start, End: l.pos})
		args, start = nil, -1
	}
	return ops
}

// findEI cherche « EI » précédé et suivi d'un blanc.
func findEI(b []byte, from int) int {
	for i := from; i+2 <= len(b); i++ {
		j := bytes.Index(b[i:], []byte("EI"))
		if j < 0 {
			return len(b)
		}
		i += j
		before := i == from || isSpace(b[i-1])
		after := i+2 == len(b) || isSpace(b[i+2])
		if before && after {
			return i
		}
	}
	return len(b)
}
