package ops

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"

	xdraw "golang.org/x/image/draw"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

// ImageCompressOptions règle la compression d'une image isolée.
type ImageCompressOptions struct {
	MaxDim  int    // plus grand côté en pixels (0 = inchangé)
	Quality int    // qualité JPEG (défaut 82)
	Format  string // jpeg (défaut), png
}

// Resize redimensionne pour que le plus grand côté vaille maxDim (sans agrandir).
func Resize(img image.Image, maxDim int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if maxDim <= 0 || (w <= maxDim && h <= maxDim) {
		return img
	}
	s := float64(maxDim) / float64(max(w, h))
	nw, nh := max(1, int(math.Round(float64(w)*s))), max(1, int(math.Round(float64(h)*s)))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
	return dst
}

// CompressImage recompresse une image (les métadonnées ne sont pas reprises).
func CompressImage(data []byte, o ImageCompressOptions) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	img = Resize(img, o.MaxDim)
	if o.Quality <= 0 || o.Quality > 100 {
		o.Quality = 82
	}
	var buf bytes.Buffer
	if o.Format == "png" {
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img)
	} else {
		err = jpeg.Encode(&buf, flatten(img), &jpeg.Options{Quality: o.Quality})
	}
	return buf.Bytes(), err
}

// flatten compose la transparence sur fond blanc (JPEG n'a pas d'alpha).
func flatten(img image.Image) image.Image {
	b := img.Bounds()
	out := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			a := float64(c.A) / 255
			out.Set(x, y, color.RGBA{uint8(float64(c.R)*a + 255*(1-a)), uint8(float64(c.G)*a + 255*(1-a)), uint8(float64(c.B)*a + 255*(1-a)), 255})
		}
	}
	return out
}

// PDFCompressOptions règle le sous-échantillonnage des images d'un PDF.
type PDFCompressOptions struct {
	TargetDPI float64 // résolution cible (défaut 150)
	Quality   int     // qualité JPEG (défaut 75)
}

// CompressStats résume l'opération.
type CompressStats struct {
	Images    int `json:"images"`
	Resampled int `json:"resampled"`
	Skipped   int `json:"skipped"`
	Before    int `json:"bytes_before"`
	After     int `json:"bytes_after"`
}

// imageUses calcule, pour chaque image, la plus petite taille d'affichage
// (points) sur l'ensemble des pages : on ne réduit jamais en dessous de ce
// qu'exige l'usage le plus grand.
func imageUses(d *pdf.Document) map[int][2]float64 {
	uses := map[int][2]float64{}
	var run func(content []byte, res pdf.Dict, ctm pdf.Matrix, depth int)
	run = func(content []byte, res pdf.Dict, ctm pdf.Matrix, depth int) {
		if depth > 6 {
			return
		}
		var stack []pdf.Matrix
		for _, op := range pdf.ParseContent(content) {
			switch op.Name {
			case "q":
				stack = append(stack, ctm)
			case "Q":
				if len(stack) > 0 {
					ctm = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
				}
			case "cm":
				if len(op.Args) == 6 {
					var m pdf.Matrix
					for i := range m {
						m[i], _ = pdf.Num(op.Args[i])
					}
					ctm = m.Mul(ctm)
				}
			case "Do":
				if len(op.Args) == 0 {
					continue
				}
				n, _ := op.Args[0].(pdf.Name)
				xres, _ := d.Resolve(res["XObject"]).(pdf.Dict)
				ref, isRef := xres[n].(pdf.Ref)
				st, ok := d.Resolve(xres[n]).(*pdf.Stream)
				if !ok {
					continue
				}
				switch st.Dict.Name("Subtype") {
				case "Image":
					if !isRef {
						continue
					}
					w, h := math.Hypot(ctm[0], ctm[1]), math.Hypot(ctm[2], ctm[3])
					u, seen := uses[ref.Num]
					if !seen || w > u[0] || h > u[1] {
						uses[ref.Num] = [2]float64{math.Max(w, u[0]), math.Max(h, u[1])}
					}
				case "Form":
					m := pdf.Identity
					if fm, ok := d.Resolve(st.Dict["Matrix"]).(pdf.Array); ok && len(fm) == 6 {
						for i := range m {
							m[i], _ = pdf.Num(d.Resolve(fm[i]))
						}
					}
					fres, _ := d.Resolve(st.Dict["Resources"]).(pdf.Dict)
					if fres == nil {
						fres = res
					}
					if body, _, err := d.StreamData(st, false); err == nil {
						run(body, fres, m.Mul(ctm), depth+1)
					}
				}
			}
		}
	}
	for _, p := range d.Pages() {
		run(d.Contents(p), p.Resources, pdf.Identity, 0)
	}
	return uses
}

// CompressPDF réduit la résolution des images trop fines pour leur taille
// d'affichage et les recompresse en JPEG (images photographiques uniquement).
func CompressPDF(src Source, o PDFCompressOptions, wo pdf.WriteOptions) ([]byte, CompressStats, error) {
	if o.TargetDPI <= 0 {
		o.TargetDPI = 150
	}
	if o.Quality <= 0 || o.Quality > 100 {
		o.Quality = 75
	}
	d := src.Doc
	st := CompressStats{Before: len(d.Data())}
	uses := imageUses(d)
	w := pdf.NewWriter()
	tree := pdf.NewPageTree(w)
	for _, p := range d.Pages() {
		tree.CopyPage(d, p, 0)
	}
	extra := pdf.Dict{}
	for _, k := range []pdf.Name{"Outlines", "PageMode", "Names", "AcroForm", "Lang", "Dests"} {
		if v, ok := d.Catalog()[k]; ok {
			extra[k] = w.Copy(d, v)
		}
	}
	tree.Finish(extra)
	w.Info = w.Add(infoCopy(d))
	for num, size := range uses {
		st.Images++
		img, ok := d.Resolve(pdf.Ref{Num: num}).(*pdf.Stream)
		dst, mapped := w.Mapped(d, pdf.Ref{Num: num})
		if !ok || !mapped {
			st.Skipped++
			continue
		}
		ns, err := resample(d, img, size, o)
		if err != nil || ns == nil {
			st.Skipped++
			continue
		}
		// Le masque éventuel est conservé tel quel (référence déjà copiée) : ses
		// dimensions doivent rester cohérentes, donc on ne touche pas aux images masquées.
		w.Set(dst, ns)
		st.Resampled++
	}
	b, err := w.Bytes(wo)
	st.After = len(b)
	return b, st, err
}

var errSkip = errors.New("image non traitée")

func resample(d *pdf.Document, s *pdf.Stream, size [2]float64, o PDFCompressOptions) (*pdf.Stream, error) {
	dict := s.Dict
	if dict["SMask"] != nil || dict["Mask"] != nil || dict["ImageMask"] == true || dict["Decode"] != nil {
		return nil, errSkip
	}
	bpc, _ := pdf.Num(d.Resolve(dict["BitsPerComponent"]))
	if bpc != 8 {
		return nil, errSkip
	}
	cs, _ := d.Resolve(dict["ColorSpace"]).(pdf.Name)
	if cs != "DeviceRGB" && cs != "DeviceGray" {
		return nil, errSkip
	}
	wd, _ := pdf.Num(d.Resolve(dict["Width"]))
	ht, _ := pdf.Num(d.Resolve(dict["Height"]))
	if wd <= 0 || ht <= 0 || size[0] <= 0 || size[1] <= 0 {
		return nil, errSkip
	}
	needW := size[0] / 72 * o.TargetDPI
	needH := size[1] / 72 * o.TargetDPI
	scale := math.Max(needW/wd, needH/ht)
	if scale > 0.8 {
		return nil, errSkip // gain insuffisant
	}
	data, filter, err := d.StreamData(s, true)
	if err != nil {
		return nil, err
	}
	var src image.Image
	switch filter {
	case "DCTDecode":
		if src, err = jpeg.Decode(bytes.NewReader(data)); err != nil {
			return nil, err
		}
	case "":
		ch := 3
		if cs == "DeviceGray" {
			ch = 1
		}
		if len(data) < int(wd*ht)*ch {
			return nil, errSkip
		}
		if ch == 1 {
			g := image.NewGray(image.Rect(0, 0, int(wd), int(ht)))
			copy(g.Pix, data)
			src = g
		} else {
			rgba := image.NewRGBA(image.Rect(0, 0, int(wd), int(ht)))
			for i, j := 0, 0; i+2 < int(wd*ht)*3; i, j = i+3, j+4 {
				rgba.Pix[j], rgba.Pix[j+1], rgba.Pix[j+2], rgba.Pix[j+3] = data[i], data[i+1], data[i+2], 255
			}
			src = rgba
		}
	default:
		return nil, errSkip
	}
	nw := max(1, int(math.Round(wd*scale)))
	nh := max(1, int(math.Round(ht*scale)))
	dstImg := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(dstImg, dstImg.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	var out image.Image = dstImg
	if cs == "DeviceGray" {
		g := image.NewGray(dstImg.Bounds())
		xdraw.Draw(g, g.Bounds(), dstImg, image.Point{}, xdraw.Src)
		out = g
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: o.Quality}); err != nil {
		return nil, err
	}
	if buf.Len() >= len(s.Raw) {
		return nil, errSkip
	}
	nd := pdf.Dict{"Type": pdf.Name("XObject"), "Subtype": pdf.Name("Image"), "Width": int64(nw), "Height": int64(nh),
		"ColorSpace": cs, "BitsPerComponent": int64(8), "Filter": pdf.Name("DCTDecode")}
	if intent, ok := dict["Intent"]; ok {
		nd["Intent"] = intent
	}
	return &pdf.Stream{Dict: nd, Raw: buf.Bytes()}, nil
}
