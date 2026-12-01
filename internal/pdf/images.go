package pdf

// ImagePlacement est un dessin d'image ou de formulaire sur la page.
type ImagePlacement struct {
	Op   int  // index de l'opération Do (ou BI) dans le contenu de la page
	Name Name // nom de ressource ("" pour une image en ligne)
	Box  Rect
	Form bool
}

// PageImages repère les Do/BI du contenu de page et leur boîte (le carré
// unité transformé par la CTM ; pour un formulaire, sa /BBox).
func (d *Document) PageImages(p *Page) []ImagePlacement {
	var out []ImagePlacement
	ctm := Identity
	var stack []Matrix
	xres := d.resDict(p.Resources, "XObject")
	for i, op := range ParseContent(d.Contents(p)) {
		switch op.Name {
		case "q":
			stack = append(stack, ctm)
		case "Q":
			if len(stack) > 0 {
				ctm = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
		case "cm":
			if m, ok := matrixOf(op.Args); ok {
				ctm = m.Mul(ctm)
			}
		case "BI":
			out = append(out, ImagePlacement{Op: i, Box: unitBox(ctm, Rect{0, 0, 1, 1})})
		case "Do":
			if len(op.Args) == 0 {
				continue
			}
			n, _ := op.Args[0].(Name)
			st, ok := d.Resolve(xres[n]).(*Stream)
			if !ok {
				continue
			}
			if st.Dict.Name("Subtype") == "Form" {
				bb := Rect{0, 0, 1, 1}
				if b, ok := box(st.Dict["BBox"], d.Resolve); ok {
					bb = Rect{b[0], b[1], b[2], b[3]}
				}
				m := Identity
				if fm, ok := d.Resolve(st.Dict["Matrix"]).(Array); ok {
					if mm, ok := matrixOf(fm); ok {
						m = mm
					}
				}
				out = append(out, ImagePlacement{Op: i, Name: n, Box: unitBox(m.Mul(ctm), bb), Form: true})
			} else {
				out = append(out, ImagePlacement{Op: i, Name: n, Box: unitBox(ctm, Rect{0, 0, 1, 1})})
			}
		}
	}
	return out
}

func unitBox(m Matrix, r Rect) Rect {
	out := Rect{1e18, 1e18, -1e18, -1e18}
	for _, pt := range [][2]float64{{r.X0, r.Y0}, {r.X1, r.Y0}, {r.X0, r.Y1}, {r.X1, r.Y1}} {
		x, y := m.Apply(pt[0], pt[1])
		out.X0, out.Y0 = min(out.X0, x), min(out.Y0, y)
		out.X1, out.Y1 = max(out.X1, x), max(out.Y1, y)
	}
	return out
}
