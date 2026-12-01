package meta

import (
	"bytes"
	"image"
	_ "image/jpeg"
	"image/png"
	"os"
	"strings"
	"testing"
)

func TestJPEGExifGPSAndClean(t *testing.T) {
	b, err := os.ReadFile("../testdata/photo-gps.jpg")
	if err != nil {
		t.Fatal(err)
	}
	e, _, err := JPEGInfo(b)
	if err != nil || e == nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(e.Tags["Make"], "Fabricant") || e.Tags["Artist"] != "Marie Martin" || e.GPS == nil {
		t.Fatalf("%+v %+v", e.Tags, e.GPS)
	}
	// Liège : 50°37'57" N, 5°34'12" E
	if e.GPS.Lat < 50.632 || e.GPS.Lat > 50.633 || e.GPS.Lon < 5.569 || e.GPS.Lon > 5.571 {
		t.Fatalf("GPS %+v", e.GPS)
	}
	c, err := CleanJPEG(b)
	if err != nil {
		t.Fatal(err)
	}
	if e2, _, _ := JPEGInfo(c); e2 != nil {
		t.Fatal("EXIF encore présent")
	}
	if bytes.Contains(c, []byte("Marie Martin")) {
		t.Fatal("auteur encore présent")
	}
	if _, _, err := image.Decode(bytes.NewReader(c)); err != nil {
		t.Fatal("image nettoyée illisible :", err)
	}
}

func TestPNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	b := buf.Bytes()
	// Insère un bloc tEXt après IHDR.
	chunk := []byte{0, 0, 0, 11, 't', 'E', 'X', 't'}
	chunk = append(chunk, []byte("Author\x00Paul")...)
	chunk = append(chunk, 0, 0, 0, 0)
	ihdrEnd := 8 + 12 + 13
	b2 := append(append(append([]byte{}, b[:ihdrEnd]...), chunk...), b[ihdrEnd:]...)
	txt, _ := PNGText(b2)
	if len(txt) != 1 || txt[0] != "Author : Paul" {
		t.Fatal(txt)
	}
	c, _ := CleanPNG(b2)
	if txt, _ := PNGText(c); len(txt) != 0 || !bytes.Equal(c, b) {
		t.Fatal("PNG non nettoyé")
	}
}
