package ops

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

// ErrNoTesseract : le module OCR (Tesseract) n'est pas installé.
var ErrNoTesseract = errors.New("module OCR absent : installer Tesseract à côté de Feuillet (dossier « tesseract ») ou indiquer son chemin")

// Tesseract est un moteur OCR externe (Apache-2.0), jamais téléchargé par Feuillet.
type Tesseract struct {
	Path      string
	Version   string
	Languages []string
}

// FindTesseract cherche tesseract : chemin configuré, variable TESSERACT,
// dossier « tesseract » à côté de l'exécutable, Program Files, PATH.
func FindTesseract(configured string) (*Tesseract, error) {
	var cands []string
	if configured != "" {
		cands = append(cands, configured)
	}
	if e := os.Getenv("TESSERACT"); e != "" {
		cands = append(cands, e)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		cands = append(cands, filepath.Join(dir, "tesseract", "tesseract.exe"), filepath.Join(dir, "tesseract", "tesseract"))
	}
	for _, pf := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA") + `\Programs`} {
		if pf != "" && pf != `\Programs` {
			cands = append(cands, filepath.Join(pf, "Tesseract-OCR", "tesseract.exe"))
		}
	}
	if p, err := exec.LookPath("tesseract"); err == nil {
		cands = append(cands, p)
	}
	for _, c := range cands {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() { //nolint:gosec // chemins candidats connus
			t := &Tesseract{Path: c}
			if out, err := t.run(context.Background(), "--version"); err == nil {
				t.Version = strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
			}
			if out, err := t.run(context.Background(), "--list-langs"); err == nil {
				for _, l := range strings.Split(string(out), "\n")[1:] {
					if l = strings.TrimSpace(l); l != "" {
						t.Languages = append(t.Languages, l)
					}
				}
			}
			return t, nil
		}
	}
	return nil, ErrNoTesseract
}

func (t *Tesseract) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, t.Path, args...)
	hideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("tesseract : %w : %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// Langs choisit les langues disponibles parmi fra, nld, deu, eng.
func (t *Tesseract) Langs(want []string) string {
	if len(want) == 0 {
		want = []string{"fra", "nld", "deu", "eng"}
	}
	var ok []string
	have := map[string]bool{}
	for _, l := range t.Languages {
		have[l] = true
	}
	for _, w := range want {
		if have[w] || len(t.Languages) == 0 {
			ok = append(ok, w)
		}
	}
	if len(ok) == 0 {
		return "eng"
	}
	return strings.Join(ok, "+")
}

// Word est un mot reconnu (coordonnées en pixels de l'image).
type Word struct {
	Text                     string
	Left, Top, Width, Height float64
	Conf                     float64
	Line                     string
}

// ParseTSV lit la sortie « tsv » de Tesseract (niveau 5 = mot).
func ParseTSV(r io.Reader) ([]Word, error) {
	cr := csv.NewReader(r)
	cr.Comma = '\t'
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	recs, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	var out []Word
	for i, rec := range recs {
		if i == 0 || len(rec) < 12 || rec[0] != "5" {
			continue
		}
		f := func(k int) float64 { v, _ := strconv.ParseFloat(rec[k], 64); return v }
		txt := strings.TrimSpace(rec[11])
		if txt == "" {
			continue
		}
		out = append(out, Word{Text: txt, Left: f(6), Top: f(7), Width: f(8), Height: f(9), Conf: f(10), Line: rec[2] + "." + rec[3] + "." + rec[4]})
	}
	return out, nil
}

// TextLayer produit un contenu PDF de texte invisible (mode de rendu 3)
// plaçant chaque mot sur sa zone ; imgW/imgH : taille en pixels ; box :
// emplacement de l'image sur la page.
func TextLayer(words []Word, imgW, imgH float64, box pdf.Rect, font pdf.Name) []byte {
	var b bytes.Buffer
	sx := (box.X1 - box.X0) / imgW
	sy := (box.Y1 - box.Y0) / imgH
	b.WriteString("q BT 3 Tr\n")
	for _, w := range words {
		size := math.Max(w.Height*sy, 1)
		x := box.X0 + w.Left*sx
		y := box.Y1 - (w.Top+w.Height)*sy + 0.2*size
		txt := WinAnsi(w.Text)
		natural := 0.556 * size * float64(len(txt)) // largeur moyenne Helvetica (celle de l'extracteur sans /Widths)
		tz := 100.0
		if natural > 0 {
			tz = math.Max(10, math.Min(400, w.Width*sx/natural*100))
		}
		fmt.Fprintf(&b, "/%s %.2f Tf %.1f Tz 1 0 0 1 %.2f %.2f Tm ", font, size, tz, x, y)
		pdf.Serialize(&b, pdf.String{Data: txt})
		b.WriteString(" Tj\n")
	}
	b.WriteString("ET Q\n")
	return b.Bytes()
}

// OCRStats résume l'OCR.
type OCRStats struct {
	Pages       int `json:"pages"`
	Recognized  int `json:"recognized"`
	SkippedText int `json:"skipped_text"`  // pages ayant déjà du texte
	SkippedImg  int `json:"skipped_image"` // image non extractible (CCITT, JBIG2…)
	Words       int `json:"words"`
}

// pageImage extrait la plus grande image d'une page en fichier lisible par Tesseract.
func pageImage(d *pdf.Document, p *pdf.Page, dir string, n int) (string, float64, float64, pdf.Rect, error) {
	var best pdf.ImagePlacement
	area := 0.0
	xres, _ := d.Resolve(p.Resources["XObject"]).(pdf.Dict)
	for _, im := range d.PageImages(p) {
		if im.Form || im.Name == "" {
			continue
		}
		a := (im.Box.X1 - im.Box.X0) * (im.Box.Y1 - im.Box.Y0)
		if a > area {
			best, area = im, a
		}
	}
	if area == 0 {
		return "", 0, 0, pdf.Rect{}, errors.New("aucune image")
	}
	st, ok := d.Resolve(xres[best.Name]).(*pdf.Stream)
	if !ok {
		return "", 0, 0, pdf.Rect{}, errors.New("image introuvable")
	}
	w, _ := pdf.Num(d.Resolve(st.Dict["Width"]))
	h, _ := pdf.Num(d.Resolve(st.Dict["Height"]))
	data, filter, err := d.StreamData(st, true)
	if err != nil {
		return "", 0, 0, pdf.Rect{}, err
	}
	switch filter {
	case "DCTDecode":
		p := filepath.Join(dir, fmt.Sprintf("p%d.jpg", n))
		return p, w, h, best.Box, os.WriteFile(p, data, 0o600)
	case "":
		cs, _ := d.Resolve(st.Dict["ColorSpace"]).(pdf.Name)
		bpc, _ := pdf.Num(d.Resolve(st.Dict["BitsPerComponent"]))
		var img image.Image
		switch {
		case cs == "DeviceGray" && bpc == 8 && len(data) >= int(w*h):
			g := image.NewGray(image.Rect(0, 0, int(w), int(h)))
			copy(g.Pix, data)
			img = g
		case cs == "DeviceRGB" && bpc == 8 && len(data) >= int(w*h)*3:
			rgba := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
			for i, j := 0, 0; j+3 < len(rgba.Pix) && i+2 < len(data); i, j = i+3, j+4 {
				rgba.Pix[j], rgba.Pix[j+1], rgba.Pix[j+2], rgba.Pix[j+3] = data[i], data[i+1], data[i+2], 255
			}
			img = rgba
		case bpc == 1 && len(data) >= int((w+7)/8*h):
			g := image.NewGray(image.Rect(0, 0, int(w), int(h)))
			stride := int((w + 7) / 8)
			for y := 0; y < int(h); y++ {
				for x := 0; x < int(w); x++ {
					if data[y*stride+x/8]&(0x80>>uint(x%8)) != 0 {
						g.Pix[y*int(w)+x] = 255
					}
				}
			}
			img = g
		default:
			return "", 0, 0, pdf.Rect{}, errors.New("format d'image non pris en charge par l'OCR")
		}
		p := filepath.Join(dir, fmt.Sprintf("p%d.png", n))
		f, err := os.Create(p)
		if err != nil {
			return "", 0, 0, pdf.Rect{}, err
		}
		err = png.Encode(f, img)
		_ = f.Close()
		return p, w, h, best.Box, err
	}
	return "", 0, 0, pdf.Rect{}, fmt.Errorf("filtre %s non pris en charge par l'OCR", filter)
}

// OCRPDF ajoute une couche de texte invisible aux pages numérisées
// (l'image d'origine reste intacte ; les pages qui ont déjà du texte sont
// laissées telles quelles).
func OCRPDF(ctx context.Context, t *Tesseract, src Source, langs []string, wo pdf.WriteOptions, progress func(done, total int)) ([]byte, OCRStats, error) {
	d := src.Doc
	pages := d.Pages()
	st := OCRStats{Pages: len(pages)}
	tmp, err := os.MkdirTemp("", "feuillet-ocr-")
	if err != nil {
		return nil, st, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	w := pdf.NewWriter()
	tree := pdf.NewPageTree(w)
	font := w.Add(pdf.Dict{"Type": pdf.Name("Font"), "Subtype": pdf.Name("Type1"), "BaseFont": pdf.Name("Helvetica"), "Encoding": pdf.Name("WinAnsiEncoding")})
	lang := t.Langs(langs)
	for i, p := range pages {
		if progress != nil {
			progress(i, len(pages))
		}
		ref := tree.CopyPage(d, p, 0)
		if strings.TrimSpace(d.PageText(p)) != "" {
			st.SkippedText++
			continue
		}
		path, iw, ih, box, err := pageImage(d, p, tmp, i)
		if err != nil {
			st.SkippedImg++
			continue
		}
		out, err := t.run(ctx, path, "stdout", "-l", lang, "--psm", "1", "tsv")
		if err != nil {
			return nil, st, err
		}
		words, err := ParseTSV(bytes.NewReader(out))
		if err != nil {
			return nil, st, err
		}
		if len(words) == 0 {
			continue
		}
		st.Recognized++
		st.Words += len(words)
		pd := w.Get(ref).(pdf.Dict)
		res, _ := w.Resolve(pd["Resources"]).(pdf.Dict)
		res = res.Copy()
		fonts, _ := w.Resolve(res["Font"]).(pdf.Dict)
		fonts = fonts.Copy()
		fonts["FeuilletOCR"] = font
		res["Font"] = fonts
		pd["Resources"] = res
		layer := w.Add(&pdf.Stream{Dict: pdf.Dict{}, Raw: TextLayer(words, iw, ih, box, "FeuilletOCR")})
		switch c := pd["Contents"].(type) {
		case pdf.Array:
			pd["Contents"] = append(c, layer)
		case nil:
			pd["Contents"] = layer
		default:
			pd["Contents"] = pdf.Array{c, layer}
		}
	}
	tree.Finish(nil)
	w.Info = w.Add(infoCopy(d))
	b, err := w.Bytes(wo)
	return b, st, err
}
