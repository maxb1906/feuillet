package ops

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // décodeurs
	"image/jpeg"
	_ "image/png"
	"strings"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"github.com/maxb1906/casse/feuillet/internal/meta"
	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

// ImageInput est une image à convertir.
type ImageInput struct {
	Name string
	Data []byte
}

// ImageOptions règle la mise en page.
type ImageOptions struct {
	PageSize string  // auto (taille de l'image), A4, Letter
	Margin   float64 // points
	DPI      float64 // pour « auto » (défaut 150)
}

var pageSizes = map[string][2]float64{"A4": {595.276, 841.89}, "LETTER": {612, 792}, "A3": {841.89, 1190.55}, "A5": {419.53, 595.276}}

// imageXObject crée le flux image (et éventuellement son masque).
func imageXObject(w *pdf.Writer, in ImageInput) (pdf.Ref, int, int, int, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(in.Data))
	if err != nil {
		return pdf.Ref{}, 0, 0, 0, fmt.Errorf("%s : image illisible (%w)", in.Name, err)
	}
	orient := 0
	if format == "jpeg" {
		if e, _, _ := meta.JPEGInfo(in.Data); e != nil {
			orient = map[int]int{3: 180, 6: 90, 8: 270}[e.Orientation]
		}
		if cfg.ColorModel != color.CMYKModel {
			cs := pdf.Name("DeviceRGB")
			if cfg.ColorModel == color.GrayModel {
				cs = "DeviceGray"
			}
			ref := w.Add(&pdf.Stream{Dict: pdf.Dict{"Type": pdf.Name("XObject"), "Subtype": pdf.Name("Image"), "Width": int64(cfg.Width),
				"Height": int64(cfg.Height), "ColorSpace": cs, "BitsPerComponent": int64(8), "Filter": pdf.Name("DCTDecode")}, Raw: in.Data})
			return ref, cfg.Width, cfg.Height, orient, nil
		}
	}
	img, _, err := image.Decode(bytes.NewReader(in.Data))
	if err != nil {
		return pdf.Ref{}, 0, 0, 0, fmt.Errorf("%s : %w", in.Name, err)
	}
	b := img.Bounds()
	wd, ht := b.Dx(), b.Dy()
	gray := false
	switch img.(type) {
	case *image.Gray, *image.Gray16:
		gray = true
	}
	var rgb, alpha []byte
	hasAlpha := false
	if gray {
		rgb = make([]byte, 0, wd*ht)
	} else {
		rgb = make([]byte, 0, wd*ht*3)
	}
	alpha = make([]byte, 0, wd*ht)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if gray {
				rgb = append(rgb, c.R)
			} else {
				rgb = append(rgb, c.R, c.G, c.B)
			}
			alpha = append(alpha, c.A)
			if c.A != 255 {
				hasAlpha = true
			}
		}
	}
	d := pdf.Dict{"Type": pdf.Name("XObject"), "Subtype": pdf.Name("Image"), "Width": int64(wd), "Height": int64(ht),
		"ColorSpace": pdf.Name("DeviceRGB"), "BitsPerComponent": int64(8), "Filter": pdf.Name("FlateDecode")}
	if gray {
		d["ColorSpace"] = pdf.Name("DeviceGray")
	}
	if hasAlpha {
		d["SMask"] = w.Add(&pdf.Stream{Dict: pdf.Dict{"Type": pdf.Name("XObject"), "Subtype": pdf.Name("Image"), "Width": int64(wd),
			"Height": int64(ht), "ColorSpace": pdf.Name("DeviceGray"), "BitsPerComponent": int64(8), "Filter": pdf.Name("FlateDecode")}, Raw: pdf.Deflate(alpha)})
	}
	return w.Add(&pdf.Stream{Dict: d, Raw: pdf.Deflate(rgb)}), wd, ht, orient, nil
}

// ImagesToPDF crée un PDF d'une page par image (scans, photos).
func ImagesToPDF(images []ImageInput, opt ImageOptions) ([]byte, error) {
	if len(images) == 0 {
		return nil, errors.New("aucune image")
	}
	if opt.DPI <= 0 {
		opt.DPI = 150
	}
	w := pdf.NewWriter()
	tree := pdf.NewPageTree(w)
	for _, in := range images {
		ref, iw, ih, orient, err := imageXObject(w, in)
		if err != nil {
			return nil, err
		}
		// Dimensions affichées (après orientation EXIF).
		dw, dh := float64(iw), float64(ih)
		if orient == 90 || orient == 270 {
			dw, dh = dh, dw
		}
		var pw, ph, sw, sh, x, y float64
		if sz, ok := pageSizes[strings.ToUpper(opt.PageSize)]; ok {
			pw, ph = sz[0], sz[1]
			if dw > dh {
				pw, ph = ph, pw
			}
			s := min((pw-2*opt.Margin)/dw, (ph-2*opt.Margin)/dh)
			sw, sh = dw*s, dh*s
			x, y = (pw-sw)/2, (ph-sh)/2
		} else {
			sw, sh = dw*72/opt.DPI, dh*72/opt.DPI
			pw, ph = sw+2*opt.Margin, sh+2*opt.Margin
			x, y = opt.Margin, opt.Margin
		}
		// Matrice : l'image (unité) est tournée selon l'orientation EXIF.
		var cm string
		switch orient {
		case 90:
			cm = fmt.Sprintf("0 -%.3f %.3f 0 %.3f %.3f cm", sh, sw, x, y+sh)
		case 180:
			cm = fmt.Sprintf("-%.3f 0 0 -%.3f %.3f %.3f cm", sw, sh, x+sw, y+sh)
		case 270:
			cm = fmt.Sprintf("0 %.3f -%.3f 0 %.3f %.3f cm", sh, sw, x+sw, y)
		default:
			cm = fmt.Sprintf("%.3f 0 0 %.3f %.3f %.3f cm", sw, sh, x, y)
		}
		content := []byte("q " + cm + " /Im0 Do Q\n")
		tree.AddPage(pdf.Dict{"MediaBox": pdf.Array{0.0, 0.0, pw, ph},
			"Resources": pdf.Dict{"XObject": pdf.Dict{"Im0": ref}},
			"Contents":  w.Add(&pdf.Stream{Dict: pdf.Dict{}, Raw: content})})
	}
	tree.Finish(nil)
	w.Info = w.Add(producerInfo())
	return w.Bytes(pdf.WriteOptions{Compress: true})
}

// ReencodeJPEG recompresse une image (utilitaire de compression d'images).
func ReencodeJPEG(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality})
	return buf.Bytes(), err
}
