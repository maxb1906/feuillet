package ops

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

func bigJPEG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 3000, 2000))
	for y := 0; y < 2000; y++ {
		for x := 0; x < 3000; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: 95})
	return b.Bytes()
}

func TestCompress(t *testing.T) {
	big := bigJPEG()
	c, err := CompressImage(big, ImageCompressOptions{MaxDim: 1200, Quality: 75})
	if err != nil || len(c) >= len(big) {
		t.Fatal("compression d'image", err)
	}
	cfg, _, _ := image.DecodeConfig(bytes.NewReader(c))
	if cfg.Width != 1200 || cfg.Height != 800 {
		t.Fatal(cfg)
	}
	// Photo 3000 px placée sur A4 paysage (≈ 802 pt de large → ≈ 270 dpi).
	p, err := ImagesToPDF([]ImageInput{{"p.jpg", big}}, ImageOptions{PageSize: "A4", Margin: 20})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := pdf.Open(p, "")
	out, st, err := CompressPDF(Source{Doc: d}, PDFCompressOptions{TargetDPI: 150, Quality: 70}, pdf.WriteOptions{})
	if err != nil || st.Resampled != 1 || st.After >= st.Before/2 {
		t.Fatalf("%+v %v", st, err)
	}
	d2 := reopen(t, out, "")
	im := d2.Resolve(d2.Resolve(d2.Pages()[0].Resources["XObject"]).(pdf.Dict)["Im0"]).(*pdf.Stream)
	w, _ := pdf.Num(im.Dict["Width"])
	if w < 1650 || w > 1690 { // A4 paysage : ≈ 802 pt utiles → 802/72×150 ≈ 1671 px
		t.Fatalf("largeur %v (≈ 150 dpi attendus)", w)
	}
}
