package pdf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
)

// Update est une mise à jour incrémentale : les octets d'origine sont
// conservés tels quels et les objets modifiés ou ajoutés sont écrits à la
// suite, avec une nouvelle section de références croisées (/Prev). C'est la
// seule façon de modifier un PDF sans invalider ses signatures existantes,
// et la forme exigée pour signer (PAdES).
type Update struct {
	d    *Document
	objs map[int]Object
	gens map[int]int
	next int
}

// ErrNoIncremental : document chiffré ou réparé (références croisées
// reconstruites), une mise à jour incrémentale n'est pas fiable.
var ErrNoIncremental = errors.New("mise à jour incrémentale impossible (document chiffré ou réparé)")

// NewUpdate prépare une mise à jour incrémentale du document.
func (d *Document) NewUpdate() (*Update, error) {
	if d.sec != nil || d.Repaired {
		return nil, ErrNoIncremental
	}
	if _, _, err := d.lastXref(); err != nil {
		return nil, err
	}
	next := d.MaxObjectNumber() + 1
	if s, ok := d.Trailer.Int("Size"); ok && int(s) > next {
		next = int(s)
	}
	return &Update{d: d, objs: map[int]Object{}, gens: map[int]int{}, next: next}, nil
}

// lastXref renvoie le décalage de la dernière section et s'il s'agit d'un
// flux de références croisées.
func (d *Document) lastXref() (int64, bool, error) {
	tail := d.data[max(0, len(d.data)-2048):]
	i := bytes.LastIndex(tail, []byte("startxref"))
	if i < 0 {
		return 0, false, errors.New("startxref absent")
	}
	l := &lexer{b: tail, pos: i + len("startxref")}
	t, err := l.token()
	off, ok := t.(int64)
	if err != nil || !ok || off <= 0 || off >= int64(len(d.data)) {
		return 0, false, errors.New("décalage startxref invalide")
	}
	l = &lexer{b: d.data, pos: int(off)}
	l.skipSpace()
	return off, !bytes.HasPrefix(d.data[l.pos:], []byte("xref")), nil
}

// Set remplace l'objet r (même numéro et génération).
func (u *Update) Set(r Ref, o Object) {
	u.objs[r.Num] = o
	u.gens[r.Num] = r.Gen
}

// Add ajoute un nouvel objet.
func (u *Update) Add(o Object) Ref {
	r := Ref{Num: u.next}
	u.next++
	u.objs[r.Num] = o
	return r
}

// Get renvoie l'objet modifié s'il l'est, sinon celui du document.
func (u *Update) Get(r Ref) Object {
	if o, ok := u.objs[r.Num]; ok {
		return o
	}
	return u.d.Resolve(r)
}

// Resolve suit une référence (objets modifiés compris).
func (u *Update) Resolve(o Object) Object {
	if r, ok := o.(Ref); ok {
		return u.Get(r)
	}
	return o
}

func writeObj(buf *bytes.Buffer, num, gen int, o Object) {
	fmt.Fprintf(buf, "%d %d obj\n", num, gen)
	if st, ok := o.(*Stream); ok {
		dict := st.Dict.Copy()
		dict["Length"] = int64(len(st.Raw))
		Serialize(buf, dict)
		buf.WriteString("\nstream\n")
		buf.Write(st.Raw)
		buf.WriteString("\nendstream")
	} else {
		Serialize(buf, o)
	}
	buf.WriteString("\nendobj\n")
}

// Bytes renvoie le document mis à jour : octets d'origine + mise à jour.
func (u *Update) Bytes() ([]byte, error) {
	prev, stream, err := u.d.lastXref()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.Write(u.d.data)
	if n := len(u.d.data); n > 0 && u.d.data[n-1] != '\n' && u.d.data[n-1] != '\r' {
		buf.WriteByte('\n')
	}
	nums := make([]int, 0, len(u.objs))
	for n := range u.objs {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	offsets := map[int]int{}
	for _, n := range nums {
		offsets[n] = buf.Len()
		writeObj(&buf, n, u.gens[n], u.objs[n])
	}
	tr := Dict{"Size": int64(u.next), "Root": u.d.Trailer["Root"], "Prev": prev}
	for _, k := range []Name{"Info", "ID"} {
		if v, ok := u.d.Trailer[k]; ok {
			tr[k] = v
		}
	}
	// Sous-sections contiguës.
	type sub struct{ start, count int }
	var subs []sub
	for _, n := range nums {
		if len(subs) > 0 && subs[len(subs)-1].start+subs[len(subs)-1].count == n {
			subs[len(subs)-1].count++
		} else {
			subs = append(subs, sub{n, 1})
		}
	}
	xref := buf.Len()
	if !stream {
		buf.WriteString("xref\n")
		for _, s := range subs {
			fmt.Fprintf(&buf, "%d %d\n", s.start, s.count)
			for n := s.start; n < s.start+s.count; n++ {
				fmt.Fprintf(&buf, "%010d %05d n\r\n", offsets[n], u.gens[n])
			}
		}
		buf.WriteString("trailer\n")
		Serialize(&buf, tr)
	} else {
		// Le document utilise des flux de références croisées : la mise à jour aussi.
		self := u.next
		tr["Size"] = int64(self + 1)
		tr["Type"] = Name("XRef")
		tr["W"] = Array{int64(1), int64(4), int64(2)}
		offsets[self] = xref
		subs = append(subs, sub{self, 1})
		var idx Array
		var raw bytes.Buffer
		for _, s := range subs {
			idx = append(idx, int64(s.start), int64(s.count))
			for n := s.start; n < s.start+s.count; n++ {
				raw.WriteByte(1)
				_ = binary.Write(&raw, binary.BigEndian, uint32(offsets[n])) //nolint:gosec // G115 : décalage < 4 Gio (fichiers chargés en mémoire ≤ 1 Gio)
				_ = binary.Write(&raw, binary.BigEndian, uint16(u.gens[n]))  //nolint:gosec // G115 : génération ≤ 65535
			}
		}
		tr["Index"] = idx
		writeObj(&buf, self, 0, &Stream{Dict: tr, Raw: raw.Bytes()})
	}
	fmt.Fprintf(&buf, "\nstartxref\n%d\n%%%%EOF\n", xref)
	return buf.Bytes(), nil
}
