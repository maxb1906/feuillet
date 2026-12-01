package pdf

// PageTree accumule des pages dans un writer et produit le catalogue.
type PageTree struct {
	w     *Writer
	pages Ref
	kids  Array
}

// NewPageTree prépare l'arbre de pages.
func NewPageTree(w *Writer) *PageTree { return &PageTree{w: w, pages: w.Reserve()} }

// Ref renvoie la référence du nœud /Pages.
func (t *PageTree) Ref() Ref { return t.pages }

// CopyPage copie une page d'un document source (attributs hérités rendus
// explicites, /Parent recâblé). rotate s'ajoute à la rotation existante.
func (t *PageTree) CopyPage(d *Document, p *Page, rotate int) Ref {
	nr := t.w.Reserve()
	if p.Ref.Num != 0 {
		t.w.MapRef(d, p.Ref, nr)
	}
	nd := t.w.Copy(d, p.Dict, "Parent", "Resources", "MediaBox", "CropBox", "Rotate", "StructParents", "B", "Thumb").(Dict)
	nd["Type"] = Name("Page")
	nd["Parent"] = t.pages
	nd["Resources"] = t.w.Copy(d, p.Resources)
	nd["MediaBox"] = Array{p.MediaBox[0], p.MediaBox[1], p.MediaBox[2], p.MediaBox[3]}
	if p.CropBox != p.MediaBox {
		nd["CropBox"] = Array{p.CropBox[0], p.CropBox[1], p.CropBox[2], p.CropBox[3]}
	}
	if r := ((p.Rotate+rotate)%360 + 360) % 360; r != 0 {
		nd["Rotate"] = int64(r)
	}
	t.w.Set(nr, nd)
	t.kids = append(t.kids, nr)
	return nr
}

// AddPage ajoute une page construite.
func (t *PageTree) AddPage(page Dict) Ref {
	page["Type"] = Name("Page")
	page["Parent"] = t.pages
	r := t.w.Add(page)
	t.kids = append(t.kids, r)
	return r
}

// Finish écrit le nœud /Pages et un catalogue minimal (extra fusionné dedans).
func (t *PageTree) Finish(extra Dict) Ref {
	t.w.Set(t.pages, Dict{"Type": Name("Pages"), "Kids": t.kids, "Count": int64(len(t.kids))})
	cat := Dict{"Type": Name("Catalog"), "Pages": t.pages}
	for k, v := range extra {
		cat[k] = v
	}
	t.w.Root = t.w.Add(cat)
	return t.w.Root
}

// Count renvoie le nombre de pages ajoutées.
func (t *PageTree) Count() int { return len(t.kids) }
