package pdf

import (
	"bytes"
	"crypto/md5" //nolint:gosec // identifiant de fichier (non sécuritaire)
	"crypto/rand"
	"fmt"
	"io"
	"time"
)

// Writer construit un nouveau document (réécriture complète, jamais incrémentale).
type Writer struct {
	objs    []Object
	Root    Ref
	Info    Ref
	Version string
	copied  map[*Document]map[int]Ref
	ID      []byte
}

// NewWriter crée un document vide.
func NewWriter() *Writer {
	return &Writer{copied: map[*Document]map[int]Ref{}, Version: "1.7"}
}

// Reserve réserve un numéro d'objet.
func (w *Writer) Reserve() Ref {
	w.objs = append(w.objs, nil)
	return Ref{Num: len(w.objs)}
}

// Add ajoute un objet indirect.
func (w *Writer) Add(o Object) Ref {
	r := w.Reserve()
	w.objs[r.Num-1] = o
	return r
}

// Set remplace un objet réservé.
func (w *Writer) Set(r Ref, o Object) { w.objs[r.Num-1] = o }

// Get renvoie un objet du writer.
func (w *Writer) Get(r Ref) Object {
	if r.Num < 1 || r.Num > len(w.objs) {
		return nil
	}
	return w.objs[r.Num-1]
}

// Resolve suit les références internes au writer.
func (w *Writer) Resolve(o Object) Object {
	for i := 0; i < 32; i++ {
		r, ok := o.(Ref)
		if !ok {
			return o
		}
		o = w.Get(r)
	}
	return nil
}

// MapRef associe un objet source à un objet du writer (avant copie).
func (w *Writer) MapRef(d *Document, src Ref, dst Ref) {
	if w.copied[d] == nil {
		w.copied[d] = map[int]Ref{}
	}
	w.copied[d][src.Num] = dst
}

// Copy copie récursivement un objet d'un document source, en recréant les
// objets indirects référencés (une seule fois par document). skip liste les
// clés de dictionnaire à ne pas suivre au premier niveau.
func (w *Writer) Copy(d *Document, o Object, skip ...Name) Object {
	switch v := o.(type) {
	case Ref:
		if w.copied[d] == nil {
			w.copied[d] = map[int]Ref{}
		}
		if r, ok := w.copied[d][v.Num]; ok {
			return r
		}
		r := w.Reserve()
		w.copied[d][v.Num] = r
		w.Set(r, w.Copy(d, d.Resolve(v)))
		return r
	case Dict:
		out := make(Dict, len(v))
		for k, x := range v {
			if contains(skip, k) {
				continue
			}
			out[k] = w.Copy(d, x)
		}
		return out
	case Array:
		out := make(Array, len(v))
		for i, x := range v {
			out[i] = w.Copy(d, x)
		}
		return out
	case *Stream:
		return &Stream{Dict: w.Copy(d, v.Dict).(Dict), Raw: v.Raw}
	}
	return o
}

func contains(s []Name, n Name) bool {
	for _, x := range s {
		if x == n {
			return true
		}
	}
	return false
}

// WriteOptions règle l'écriture.
type WriteOptions struct {
	Encrypt *EncryptOptions
	// Compress compresse en Flate les flux non filtrés.
	Compress bool
}

// WriteTo sérialise le document.
func (w *Writer) WriteTo(out io.Writer, opt WriteOptions) error {
	if w.Root.Num == 0 {
		return fmt.Errorf("document sans catalogue")
	}
	if len(w.ID) == 0 {
		h := md5.New() //nolint:gosec
		fmt.Fprintf(h, "%d%d", time.Now().UnixNano(), len(w.objs))
		r := make([]byte, 16)
		_, _ = rand.Read(r)
		h.Write(r)
		w.ID = h.Sum(nil)
	}
	var sec *security
	var encRef Ref
	if opt.Encrypt != nil {
		var encDict Dict
		sec, encDict = newWriteSecurity(*opt.Encrypt, w.ID)
		encRef = w.Add(encDict)
		if sec.R >= 6 {
			if cat, ok := w.Get(w.Root).(Dict); ok {
				cat["Extensions"] = Dict{"ADBE": Dict{"BaseVersion": Name("1.7"), "ExtensionLevel": int64(8)}}
			}
		}
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-" + w.Version + "\n%\xE2\xE3\xCF\xD3\n")
	offsets := make([]int, len(w.objs)+1)
	for i, o := range w.objs {
		num := i + 1
		offsets[num] = buf.Len()
		ref := Ref{Num: num}
		fmt.Fprintf(&buf, "%d 0 obj\n", num)
		if o == nil {
			buf.WriteString("null")
		} else if st, ok := o.(*Stream); ok {
			data := st.Raw
			dict := st.Dict.Copy()
			if opt.Compress && dict["Filter"] == nil && len(data) > 64 {
				data = Deflate(data)
				dict["Filter"] = Name("FlateDecode")
			}
			if sec != nil && dict.Name("Type") != "XRef" {
				data = sec.encrypt(ref, data, sec.stmMethod)
				dict = encryptStrings(sec, ref, dict).(Dict)
			}
			dict["Length"] = int64(len(data))
			Serialize(&buf, dict)
			buf.WriteString("\nstream\n")
			buf.Write(data)
			buf.WriteString("\nendstream")
		} else {
			if sec != nil && num != encRef.Num {
				o = encryptStrings(sec, ref, o)
			}
			Serialize(&buf, o)
		}
		buf.WriteString("\nendobj\n")
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f\r\n", len(w.objs)+1)
	for i := 1; i <= len(w.objs); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n\r\n", offsets[i])
	}
	tr := Dict{"Size": int64(len(w.objs) + 1), "Root": w.Root, "ID": Array{String{Data: w.ID, Hex: true}, String{Data: w.ID, Hex: true}}}
	if w.Info.Num != 0 {
		tr["Info"] = w.Info
	}
	if encRef.Num != 0 {
		tr["Encrypt"] = encRef
	}
	buf.WriteString("trailer\n")
	Serialize(&buf, tr)
	fmt.Fprintf(&buf, "\nstartxref\n%d\n%%%%EOF\n", xref)
	_, err := out.Write(buf.Bytes())
	return err
}

func encryptStrings(s *security, ref Ref, o Object) Object {
	switch v := o.(type) {
	case String:
		return String{Data: s.encrypt(ref, v.Data, s.strMethod), Hex: true}
	case Array:
		out := make(Array, len(v))
		for i, x := range v {
			out[i] = encryptStrings(s, ref, x)
		}
		return out
	case Dict:
		out := make(Dict, len(v))
		for k, x := range v {
			out[k] = encryptStrings(s, ref, x)
		}
		return out
	}
	return o
}

// Bytes sérialise en mémoire.
func (w *Writer) Bytes(opt WriteOptions) ([]byte, error) {
	var b bytes.Buffer
	err := w.WriteTo(&b, opt)
	return b.Bytes(), err
}

// Mapped renvoie l'objet du writer correspondant à un objet source déjà copié.
func (w *Writer) Mapped(d *Document, src Ref) (Ref, bool) {
	r, ok := w.copied[d][src.Num]
	return r, ok
}

// Len renvoie le nombre d'objets du writer.
func (w *Writer) Len() int { return len(w.objs) }
