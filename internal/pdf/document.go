package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
)

type xrefEntry struct {
	typ    byte // 0 libre, 1 décalage, 2 dans un flux d'objets
	off    int64
	gen    int
	stream int
	idx    int
}

// Document est un PDF ouvert en lecture.
type Document struct {
	data     []byte
	xref     map[int]xrefEntry
	Trailer  Dict
	Version  string
	cache    map[int]Object
	loading  map[int]bool
	sec      *security
	objStms  map[int]map[int]Object
	Repaired bool
	Warnings []string
	// Revisions : nombre de sections %%EOF (mises à jour incrémentales).
	Revisions int
}

// ErrNotPDF signale un fichier qui n'est pas un PDF.
var ErrNotPDF = errors.New("ce fichier n'est pas un PDF")

// Open ouvre un PDF. password peut être vide ; ErrPassword est renvoyée si
// le document est chiffré et que le mot de passe ne convient pas.
func Open(data []byte, password string) (*Document, error) {
	i := bytes.Index(data[:min(len(data), 1024)], []byte("%PDF-"))
	if i < 0 {
		return nil, ErrNotPDF
	}
	d := &Document{data: data, xref: map[int]xrefEntry{}, cache: map[int]Object{}, loading: map[int]bool{}, objStms: map[int]map[int]Object{}}
	if i+8 <= len(data) {
		d.Version = string(data[i+5 : i+8])
	}
	d.Revisions = bytes.Count(data, []byte("%%EOF"))
	if err := d.readXrefChain(); err != nil || d.Trailer == nil || d.Trailer["Root"] == nil {
		if err == nil {
			err = errors.New("trailer sans /Root")
		}
		d.Warnings = append(d.Warnings, "xref invalide, reconstruction : "+err.Error())
		if err := d.repair(); err != nil {
			return nil, err
		}
	}
	if v := d.Catalog().Name("Version"); v != "" && v > Name(d.Version) {
		d.Version = string(v)
	}
	if enc := d.Resolve(d.Trailer["Encrypt"]); enc != nil {
		ed, ok := enc.(Dict)
		if !ok {
			return nil, errors.New("dictionnaire /Encrypt invalide")
		}
		var id0 []byte
		if ids, ok := d.Resolve(d.Trailer["ID"]).(Array); ok && len(ids) > 0 {
			id0 = strBytes(d.Resolve(ids[0]))
		}
		sec, err := newSecurity(ed, id0, password, d.Resolve)
		if err != nil {
			return nil, err
		}
		// Les objets déjà lus (xref, Encrypt) l'ont été en clair : on vide le cache.
		d.sec = sec
		d.cache = map[int]Object{}
		d.objStms = map[int]map[int]Object{}
	}
	return d, nil
}

// Encrypted indique si le document était chiffré.
func (d *Document) Encrypted() bool { return d.sec != nil }

// EncryptionInfo décrit le chiffrement d'origine.
func (d *Document) EncryptionInfo() (algo string, permissions int32, owner bool) {
	if d.sec == nil {
		return "", 0, false
	}
	switch {
	case d.sec.R >= 5:
		algo = "AES-256"
	case d.sec.stmMethod == "AESV2":
		algo = "AES-128"
	case len(d.sec.key) == 5:
		algo = "RC4-40"
	default:
		algo = "RC4-" + strconv.Itoa(len(d.sec.key)*8)
	}
	return algo, d.sec.P, d.sec.Owner
}

// Data renvoie les octets du fichier.
func (d *Document) Data() []byte { return d.data }

func (d *Document) readXrefChain() error {
	tail := d.data[max(0, len(d.data)-2048):]
	i := bytes.LastIndex(tail, []byte("startxref"))
	if i < 0 {
		return errors.New("startxref absent")
	}
	l := &lexer{b: tail, pos: i + len("startxref")}
	t, err := l.token()
	off, ok := t.(int64)
	if err != nil || !ok || off <= 0 || off >= int64(len(d.data)) {
		return errors.New("décalage startxref invalide")
	}
	seen := map[int64]bool{}
	for off > 0 && !seen[off] {
		seen[off] = true
		trailer, err := d.readXrefAt(off)
		if err != nil {
			return err
		}
		if d.Trailer == nil {
			d.Trailer = trailer
		} else {
			for k, v := range trailer {
				if _, exists := d.Trailer[k]; !exists && k != "Prev" && k != "XRefStm" {
					d.Trailer[k] = v
				}
			}
		}
		if x, ok := trailer.Int("XRefStm"); ok && !seen[x] {
			seen[x] = true
			if _, err := d.readXrefAt(x); err != nil {
				d.Warnings = append(d.Warnings, "XRefStm illisible : "+err.Error())
			}
		}
		prev, ok := trailer.Int("Prev")
		if !ok {
			break
		}
		off = prev
	}
	return nil
}

func (d *Document) setEntry(num int, e xrefEntry) {
	if _, exists := d.xref[num]; !exists {
		d.xref[num] = e // la section la plus récente (lue en premier) prévaut
	}
}

func (d *Document) readXrefAt(off int64) (Dict, error) {
	l := &lexer{b: d.data, pos: int(off)}
	l.skipSpace()
	if bytes.HasPrefix(d.data[l.pos:], []byte("xref")) {
		l.pos += 4
		for {
			l.skipSpace()
			if bytes.HasPrefix(d.data[l.pos:], []byte("trailer")) {
				l.pos += 7
				o, err := l.object()
				if err != nil {
					return nil, err
				}
				t, ok := o.(Dict)
				if !ok {
					return nil, errors.New("trailer invalide")
				}
				return t, nil
			}
			a, err := l.token()
			if err != nil {
				return nil, err
			}
			b, err := l.token()
			if err != nil {
				return nil, err
			}
			start, ok1 := a.(int64)
			count, ok2 := b.(int64)
			if !ok1 || !ok2 || count < 0 || count > 10_000_000 {
				return nil, errors.New("sous-section xref invalide")
			}
			for k := int64(0); k < count; k++ {
				o1, _ := l.token()
				o2, _ := l.token()
				o3, err := l.token()
				if err != nil {
					return nil, err
				}
				ofs, _ := o1.(int64)
				gen, _ := o2.(int64)
				kind, _ := o3.(keyword)
				num := int(start + k)
				if kind == "n" && ofs > 0 {
					d.setEntry(num, xrefEntry{typ: 1, off: ofs, gen: int(gen)})
				} else {
					d.setEntry(num, xrefEntry{typ: 0})
				}
			}
		}
	}
	// Flux xref.
	_, obj, err := d.parseIndirectAt(int(off), nil)
	if err != nil {
		return nil, fmt.Errorf("flux xref : %w", err)
	}
	st, ok := obj.(*Stream)
	if !ok || st.Dict.Name("Type") != "XRef" {
		return nil, errors.New("ni table ni flux xref à ce décalage")
	}
	raw, _, err := Decode(st.Raw, st.Dict, func(o Object) Object { return o }, false)
	if err != nil {
		return nil, err
	}
	w, _ := st.Dict["W"].(Array)
	if len(w) != 3 {
		return nil, errors.New("/W invalide")
	}
	ws := [3]int{}
	for i := range ws {
		v, _ := Num(w[i])
		ws[i] = int(v)
	}
	size, _ := st.Dict.Int("Size")
	idx := Array{int64(0), size}
	if a, ok := st.Dict["Index"].(Array); ok && len(a)%2 == 0 {
		idx = a
	}
	rowLen := ws[0] + ws[1] + ws[2]
	if rowLen == 0 {
		return nil, errors.New("/W nul")
	}
	field := func(b []byte) int64 {
		v := int64(0)
		for _, c := range b {
			v = v<<8 | int64(c)
		}
		return v
	}
	p := 0
	for i := 0; i+1 < len(idx); i += 2 {
		start, _ := Num(idx[i])
		count, _ := Num(idx[i+1])
		for k := 0; k < int(count) && p+rowLen <= len(raw); k++ {
			row := raw[p : p+rowLen]
			p += rowLen
			t := int64(1)
			if ws[0] > 0 {
				t = field(row[:ws[0]])
			}
			f2, f3 := field(row[ws[0]:ws[0]+ws[1]]), field(row[ws[0]+ws[1]:])
			num := int(start) + k
			switch t {
			case 1:
				d.setEntry(num, xrefEntry{typ: 1, off: f2, gen: int(f3)})
			case 2:
				d.setEntry(num, xrefEntry{typ: 2, stream: int(f2), idx: int(f3)})
			default:
				d.setEntry(num, xrefEntry{typ: 0})
			}
		}
	}
	return st.Dict, nil
}

var objRe = regexp.MustCompile(`(?m)(\d+)[ \t\r\n]+(\d+)[ \t\r\n]+obj\b`)

// repair reconstruit la table xref en balayant le fichier.
func (d *Document) repair() error {
	d.Repaired = true
	d.xref = map[int]xrefEntry{}
	d.cache = map[int]Object{}
	for _, m := range objRe.FindAllSubmatchIndex(d.data, -1) {
		num, _ := strconv.Atoi(string(d.data[m[2]:m[3]]))
		gen, _ := strconv.Atoi(string(d.data[m[4]:m[5]]))
		if m[0] > 0 && !isSpace(d.data[m[0]-1]) && !isDelim(d.data[m[0]-1]) {
			continue
		}
		d.xref[num] = xrefEntry{typ: 1, off: int64(m[0]), gen: gen} // la dernière occurrence prévaut
	}
	if len(d.xref) == 0 {
		return errors.New("aucun objet trouvé : fichier PDF illisible")
	}
	trailer := Dict{}
	// Trailers classiques (le dernier prévaut).
	for _, i := range allIndex(d.data, []byte("trailer")) {
		l := &lexer{b: d.data, pos: i + 7}
		if o, err := l.object(); err == nil {
			if t, ok := o.(Dict); ok {
				for k, v := range t {
					trailer[k] = v
				}
			}
		}
	}
	// Flux d'objets et xref en flux : indexer leurs objets.
	nums := make([]int, 0, len(d.xref))
	for n := range d.xref {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	for _, n := range nums {
		e := d.xref[n]
		_, o, err := d.parseIndirectAt(int(e.off), nil)
		if err != nil {
			continue
		}
		st, ok := o.(*Stream)
		if !ok {
			continue
		}
		switch st.Dict.Name("Type") {
		case "ObjStm":
			if objs, err := d.parseObjStm(st, n); err == nil {
				for on := range objs {
					if _, exists := d.xref[on]; !exists {
						d.xref[on] = xrefEntry{typ: 2, stream: n}
					}
				}
			}
		case "XRef":
			for k, v := range st.Dict {
				if k == "Root" || k == "Info" || k == "ID" || k == "Encrypt" {
					trailer[k] = v
				}
			}
		}
	}
	if trailer["Root"] == nil {
		for _, n := range nums {
			if dd, ok := d.Resolve(Ref{Num: n}).(Dict); ok && dd.Name("Type") == "Catalog" {
				trailer["Root"] = Ref{Num: n, Gen: d.xref[n].gen}
			}
		}
	}
	if trailer["Root"] == nil {
		return errors.New("catalogue introuvable : fichier PDF illisible")
	}
	d.Trailer = trailer
	d.cache = map[int]Object{}
	return nil
}

func allIndex(b, sep []byte) []int {
	var out []int
	for i := 0; ; {
		j := bytes.Index(b[i:], sep)
		if j < 0 {
			return out
		}
		out = append(out, i+j)
		i += j + len(sep)
	}
}

// parseIndirectAt lit « n g obj … endobj » à un décalage.
func (d *Document) parseIndirectAt(off int, expect *Ref) (Ref, Object, error) {
	if off < 0 || off >= len(d.data) {
		return Ref{}, nil, errors.New("décalage hors du fichier")
	}
	l := &lexer{b: d.data, pos: off}
	t1, _ := l.token()
	t2, _ := l.token()
	t3, err := l.token()
	num, ok1 := t1.(int64)
	gen, ok2 := t2.(int64)
	kw, ok3 := t3.(keyword)
	if err != nil || !ok1 || !ok2 || !ok3 || kw != "obj" {
		return Ref{}, nil, errors.New("objet indirect attendu")
	}
	ref := Ref{Num: int(num), Gen: int(gen)}
	if expect != nil && expect.Num != ref.Num {
		return ref, nil, fmt.Errorf("objet %d attendu, %d trouvé", expect.Num, ref.Num)
	}
	o, err := l.object()
	if err != nil {
		return ref, nil, err
	}
	dict, isDict := o.(Dict)
	if !isDict {
		return ref, o, nil
	}
	save := l.pos
	t, _ := l.token()
	if k, ok := t.(keyword); !ok || k != "stream" {
		l.pos = save
		return ref, o, nil
	}
	// Données du flux : après EOL suivant « stream ».
	p := l.pos
	if p < len(d.data) && d.data[p] == '\r' {
		p++
	}
	if p < len(d.data) && d.data[p] == '\n' {
		p++
	}
	length := -1
	switch lv := dict["Length"].(type) {
	case int64:
		length = int(lv)
	case Ref:
		if lv.Num != ref.Num {
			if n, ok := Num(d.Resolve(lv)); ok {
				length = int(n)
			}
		}
	}
	end := -1
	if length >= 0 && p+length <= len(d.data) {
		rest := d.data[p+length : min(len(d.data), p+length+32)]
		if bytes.Contains(rest, []byte("endstream")) {
			end = p + length
		}
	}
	if end < 0 {
		j := bytes.Index(d.data[p:], []byte("endstream"))
		if j < 0 {
			return ref, nil, errors.New("endstream absent")
		}
		end = p + j
		for end > p && (d.data[end-1] == '\n' || d.data[end-1] == '\r') {
			end--
		}
	}
	return ref, &Stream{Dict: dict, Raw: d.data[p:end]}, nil
}

func (d *Document) parseObjStm(st *Stream, num int) (map[int]Object, error) {
	if m, ok := d.objStms[num]; ok {
		return m, nil
	}
	raw, _, err := Decode(st.Raw, st.Dict, d.Resolve, false)
	if err != nil {
		return nil, err
	}
	n, _ := Num(d.Resolve(st.Dict["N"]))
	first, _ := Num(d.Resolve(st.Dict["First"]))
	l := &lexer{b: raw}
	type pair struct{ num, off int }
	var pairs []pair
	for i := 0; i < int(n); i++ {
		a, _ := l.token()
		b, err := l.token()
		if err != nil {
			break
		}
		on, _ := a.(int64)
		oo, _ := b.(int64)
		pairs = append(pairs, pair{int(on), int(oo)})
	}
	out := map[int]Object{}
	for _, p := range pairs {
		ol := &lexer{b: raw, pos: int(first) + p.off}
		o, err := ol.object()
		if err == nil {
			out[p.num] = o
		}
	}
	d.objStms[num] = out
	return out, nil
}

// Resolve suit une référence (récursivement) ; les autres objets sont renvoyés tels quels.
func (d *Document) Resolve(o Object) Object {
	for i := 0; i < 32; i++ {
		r, ok := o.(Ref)
		if !ok {
			return o
		}
		o = d.get(r)
	}
	return nil
}

func (d *Document) get(r Ref) Object {
	if o, ok := d.cache[r.Num]; ok {
		return o
	}
	if d.loading[r.Num] {
		return nil // référence circulaire (ex. /Length qui se référence elle-même)
	}
	d.loading[r.Num] = true
	defer delete(d.loading, r.Num)
	e, ok := d.xref[r.Num]
	var o Object
	switch {
	case !ok || e.typ == 0:
		o = nil
	case e.typ == 1:
		ref, obj, err := d.parseIndirectAt(int(e.off), &r)
		if err != nil {
			return nil
		}
		o = obj
		if d.sec != nil && !d.isEncryptDict(ref) {
			o = d.decryptIndirect(ref, o)
		}
	case e.typ == 2:
		st, ok := d.get(Ref{Num: e.stream}).(*Stream)
		if !ok {
			return nil
		}
		objs, err := d.parseObjStm(st, e.stream)
		if err != nil {
			return nil
		}
		o = objs[r.Num] // les objets d'un flux d'objets ne sont pas chiffrés individuellement
	}
	d.cache[r.Num] = o
	return o
}

func (d *Document) isEncryptDict(r Ref) bool {
	er, ok := d.Trailer["Encrypt"].(Ref)
	return ok && er.Num == r.Num
}

func (d *Document) decryptIndirect(ref Ref, o Object) Object {
	switch v := o.(type) {
	case *Stream:
		if v.Dict.Name("Type") == "XRef" {
			return v
		}
		dict := d.sec.decryptObject(ref, v.Dict).(Dict)
		if v.Dict.Name("Type") == "Metadata" && !d.sec.encryptMetadata {
			return &Stream{Dict: dict, Raw: v.Raw}
		}
		method := d.sec.stmMethod
		if names, _ := filters(v.Dict, func(o Object) Object { return o }); len(names) > 0 && names[0] == "Crypt" {
			method = "Identity"
		}
		return &Stream{Dict: dict, Raw: d.sec.decrypt(ref, v.Raw, method)}
	default:
		return d.sec.decryptObject(ref, o)
	}
}

// Catalog renvoie le dictionnaire /Root.
func (d *Document) Catalog() Dict {
	c, _ := d.Resolve(d.Trailer["Root"]).(Dict)
	if c == nil {
		return Dict{}
	}
	return c
}

// Info renvoie le dictionnaire /Info (éventuellement vide).
func (d *Document) Info() Dict {
	i, _ := d.Resolve(d.Trailer["Info"]).(Dict)
	if i == nil {
		return Dict{}
	}
	return i
}

// Stream renvoie les données décodées d'un flux (filtres d'image laissés en place si stopAtImage).
func (d *Document) StreamData(s *Stream, stopAtImage bool) ([]byte, Name, error) {
	return Decode(s.Raw, s.Dict, d.Resolve, stopAtImage)
}

// MaxObjectNumber renvoie le plus grand numéro d'objet connu.
func (d *Document) MaxObjectNumber() int {
	m := 0
	for n := range d.xref {
		m = max(m, n)
	}
	return m
}

// ObjectNumbers liste les objets utilisés.
func (d *Document) ObjectNumbers() []int {
	var out []int
	for n, e := range d.xref {
		if e.typ != 0 {
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out
}

// Page est une page avec ses attributs hérités résolus.
type Page struct {
	Ref       Ref
	Dict      Dict
	Resources Dict
	MediaBox  [4]float64
	CropBox   [4]float64
	Rotate    int
}

func box(o Object, resolve func(Object) Object) ([4]float64, bool) {
	a, ok := resolve(o).(Array)
	if !ok || len(a) != 4 {
		return [4]float64{}, false
	}
	var b [4]float64
	for i := range b {
		v, _ := Num(resolve(a[i]))
		b[i] = v
	}
	if b[0] > b[2] {
		b[0], b[2] = b[2], b[0]
	}
	if b[1] > b[3] {
		b[1], b[3] = b[3], b[1]
	}
	return b, true
}

// Pages renvoie les pages dans l'ordre.
func (d *Document) Pages() []*Page {
	var out []*Page
	seen := map[int]bool{}
	var walk func(node Object, inh Dict, depth int)
	walk = func(node Object, inh Dict, depth int) {
		if depth > 64 {
			return
		}
		ref, _ := node.(Ref)
		if ref.Num != 0 {
			if seen[ref.Num] {
				return
			}
			seen[ref.Num] = true
		}
		n, ok := d.Resolve(node).(Dict)
		if !ok {
			return
		}
		h := inh.Copy()
		for _, k := range []Name{"Resources", "MediaBox", "CropBox", "Rotate"} {
			if v, ok := n[k]; ok {
				h[k] = v
			}
		}
		t := n.Name("Type")
		kids, hasKids := d.Resolve(n["Kids"]).(Array)
		if t == "Pages" || (t == "" && hasKids) {
			for _, k := range kids {
				walk(k, h, depth+1)
			}
			return
		}
		p := &Page{Ref: ref, Dict: n}
		p.Resources, _ = d.Resolve(h["Resources"]).(Dict)
		if p.Resources == nil {
			p.Resources = Dict{}
		}
		mb, ok := box(h["MediaBox"], d.Resolve)
		if !ok {
			mb = [4]float64{0, 0, 595.276, 841.89} // A4 par défaut
		}
		p.MediaBox = mb
		if cb, ok := box(h["CropBox"], d.Resolve); ok {
			p.CropBox = cb
		} else {
			p.CropBox = mb
		}
		if r, ok := Num(d.Resolve(h["Rotate"])); ok {
			p.Rotate = ((int(r) % 360) + 360) % 360
		}
		out = append(out, p)
	}
	walk(d.Catalog()["Pages"], Dict{}, 0)
	return out
}

// Contents renvoie le contenu décodé concaténé d'une page.
func (d *Document) Contents(p *Page) []byte {
	var buf bytes.Buffer
	add := func(o Object) {
		if s, ok := d.Resolve(o).(*Stream); ok {
			if b, _, err := d.StreamData(s, false); err == nil {
				buf.Write(b)
				buf.WriteByte('\n')
			}
		}
	}
	switch c := d.Resolve(p.Dict["Contents"]).(type) {
	case *Stream:
		add(c)
	case Array:
		for _, x := range c {
			add(x)
		}
	}
	return buf.Bytes()
}
