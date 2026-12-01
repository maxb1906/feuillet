package ops

import (
	"os"
	"strings"
	"testing"

	"github.com/maxb1906/casse/feuillet/internal/pdf"
)

func TestImagesToPDF(t *testing.T) {
	jpg, _ := os.ReadFile("../testdata/photo-gps.jpg")
	png, _ := os.ReadFile("../testdata/alpha.png")
	for _, size := range []string{"A4", "auto"} {
		b, err := ImagesToPDF([]ImageInput{{"photo.jpg", jpg}, {"alpha.png", png}}, ImageOptions{PageSize: size, Margin: 20})
		if err != nil {
			t.Fatal(err)
		}
		d := reopen(t, b, "")
		if len(d.Pages()) != 2 {
			t.Fatal("pages")
		}
		xo := d.Resolve(d.Pages()[1].Resources["XObject"]).(pdf.Dict)
		im := d.Resolve(xo["Im0"]).(*pdf.Stream)
		if im.Dict["SMask"] == nil {
			t.Fatal("masque de transparence absent")
		}
		jim := d.Resolve(d.Resolve(d.Pages()[0].Resources["XObject"]).(pdf.Dict)["Im0"]).(*pdf.Stream)
		if jim.Dict.Name("Filter") != "DCTDecode" || len(jim.Raw) != len(jpg) {
			t.Fatal("JPEG recompressé au lieu d'être incorporé")
		}
		if size == "A4" && d.Pages()[0].MediaBox[2] < 800 {
			t.Fatal("photo paysage sur page portrait")
		}
	}
}

func TestWatermark(t *testing.T) {
	b, err := Watermark(src(t, "simple.pdf", ""), WatermarkOptions{Text: "CONFIDENTIEL — copie", Pages: "1,3"}, pdf.WriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d := reopen(t, b, "")
	c1, c2 := string(d.Contents(d.Pages()[0])), string(d.Contents(d.Pages()[1]))
	if !strings.Contains(c1, "/FeuilletWM") || strings.Contains(c2, "/FeuilletWM") || !strings.Contains(c1, "Page 1 de 3") {
		t.Fatal("filigrane mal appliqué")
	}
	if !strings.Contains(c1, "(CONFIDENTIEL \x97 copie)") {
		t.Fatalf("encodage WinAnsi : %q", c1)
	}
}
