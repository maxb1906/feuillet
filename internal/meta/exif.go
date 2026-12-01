// Package meta lit et nettoie les métadonnées des fichiers avant envoi :
// EXIF/GPS des images JPEG, blocs texte des PNG, propriétés et contenus
// cachés des documents Office, Info/XMP des PDF. Le nettoyage produit
// toujours un nouveau fichier.
package meta

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Exif est le résumé des métadonnées d'une photo.
type Exif struct {
	Tags        map[string]string `json:"tags"`
	Orientation int               `json:"orientation,omitempty"`
	GPS         *GPS              `json:"gps,omitempty"`
}

// GPS est une position décimale.
type GPS struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
	Alt float64 `json:"alt,omitempty"`
}

var tagNames = map[uint16]string{
	0x010E: "ImageDescription", 0x010F: "Make", 0x0110: "Model", 0x0112: "Orientation", 0x0131: "Software", 0x0132: "DateTime",
	0x013B: "Artist", 0x8298: "Copyright", 0x9003: "DateTimeOriginal", 0x9004: "DateTimeDigitized", 0xA430: "CameraOwnerName",
	0xA431: "BodySerialNumber", 0xA434: "LensModel", 0xA435: "LensSerialNumber", 0x9C9D: "XPAuthor", 0x9C9C: "XPComment",
	0x9C9F: "XPSubject", 0x9C9E: "XPKeywords", 0x9286: "UserComment", 0xA420: "ImageUniqueID",
}

// ParseTIFF lit un bloc EXIF (en-tête TIFF « II*\0 » ou « MM\0* »).
func ParseTIFF(b []byte) (*Exif, error) {
	if len(b) < 8 {
		return nil, errors.New("EXIF trop court")
	}
	var bo binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return nil, errors.New("en-tête TIFF invalide")
	}
	e := &Exif{Tags: map[string]string{}}
	seen := map[uint32]bool{}
	var gpsOff uint32
	var walk func(off uint32, depth int)
	walk = func(off uint32, depth int) {
		if depth > 4 || seen[off] || int(off)+2 > len(b) {
			return
		}
		seen[off] = true
		n := int(bo.Uint16(b[off:]))
		for i := 0; i < n; i++ {
			p := int(off) + 2 + i*12
			if p+12 > len(b) {
				return
			}
			tag, typ, count := bo.Uint16(b[p:]), bo.Uint16(b[p+2:]), bo.Uint32(b[p+4:])
			val := b[p+8 : p+12]
			size := map[uint16]int{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 7: 1, 9: 4, 10: 8}[typ] * int(count)
			data := val
			if size > 4 {
				o := bo.Uint32(val)
				if int(o)+size > len(b) || size < 0 {
					continue
				}
				data = b[o : int(o)+size]
			}
			switch tag {
			case 0x8769: // ExifIFD
				walk(bo.Uint32(val), depth+1)
				continue
			case 0x8825: // GPS
				gpsOff = bo.Uint32(val)
				continue
			case 0x0112:
				if typ == 3 {
					e.Orientation = int(bo.Uint16(data))
				}
			}
			name, ok := tagNames[tag]
			if !ok {
				continue
			}
			switch {
			case typ == 2:
				e.Tags[name] = strings.TrimRight(string(data[:min(len(data), size)]), "\x00 ")
			case typ == 1 && strings.HasPrefix(name, "XP"): // UTF-16LE
				u := make([]rune, 0, len(data)/2)
				for k := 0; k+1 < len(data); k += 2 {
					c := rune(binary.LittleEndian.Uint16(data[k:]))
					if c == 0 {
						break
					}
					u = append(u, c)
				}
				e.Tags[name] = string(u)
			case typ == 7 && name == "UserComment" && len(data) > 8:
				e.Tags[name] = strings.TrimRight(string(data[8:]), "\x00 ")
			case typ == 3:
				e.Tags[name] = fmt.Sprint(bo.Uint16(data))
			}
		}
		if next := int(off) + 2 + n*12; depth == 0 && next+4 <= len(b) {
			if o := bo.Uint32(b[next:]); o != 0 {
				walk(o, depth+1) // IFD1 (vignette)
			}
		}
	}
	walk(bo.Uint32(b[4:]), 0)
	if gpsOff != 0 && int(gpsOff)+2 <= len(b) {
		e.GPS = parseGPS(b, gpsOff, bo)
	}
	return e, nil
}

func parseGPS(b []byte, off uint32, bo binary.ByteOrder) *GPS {
	n := int(bo.Uint16(b[off:]))
	refs := map[uint16]string{}
	rats := map[uint16][]float64{}
	for i := 0; i < n; i++ {
		p := int(off) + 2 + i*12
		if p+12 > len(b) {
			break
		}
		tag, typ, count := bo.Uint16(b[p:]), bo.Uint16(b[p+2:]), bo.Uint32(b[p+4:])
		switch typ {
		case 2:
			refs[tag] = string(b[p+8 : p+9])
		case 5:
			o := int(bo.Uint32(b[p+8:]))
			var v []float64
			for k := 0; k < int(count) && o+8*k+8 <= len(b); k++ {
				num, den := bo.Uint32(b[o+8*k:]), bo.Uint32(b[o+8*k+4:])
				if den != 0 {
					v = append(v, float64(num)/float64(den))
				} else {
					v = append(v, 0)
				}
			}
			rats[tag] = v
		case 1:
			refs[tag] = string(rune('0' + b[p+8]))
		}
	}
	dms := func(v []float64) (float64, bool) {
		if len(v) < 3 {
			return 0, false
		}
		return v[0] + v[1]/60 + v[2]/3600, true
	}
	lat, ok1 := dms(rats[2])
	lon, ok2 := dms(rats[4])
	if !ok1 || !ok2 {
		return nil
	}
	if refs[1] == "S" {
		lat = -lat
	}
	if refs[3] == "W" {
		lon = -lon
	}
	g := &GPS{Lat: math.Round(lat*1e6) / 1e6, Lon: math.Round(lon*1e6) / 1e6}
	if a := rats[6]; len(a) > 0 {
		g.Alt = a[0]
		if refs[5] == "1" {
			g.Alt = -g.Alt
		}
	}
	return g
}

// JPEGSegment est un segment de marqueur JPEG.
type JPEGSegment struct {
	Marker byte
	Data   []byte
}

// JPEGSegments découpe l'en-tête d'un JPEG jusqu'au début des données (SOS).
func JPEGSegments(b []byte) ([]JPEGSegment, int, error) {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return nil, 0, errors.New("pas un JPEG")
	}
	var segs []JPEGSegment
	p := 2
	for p+4 <= len(b) {
		if b[p] != 0xFF {
			return segs, p, errors.New("marqueur JPEG attendu")
		}
		m := b[p+1]
		if m == 0xFF {
			p++
			continue
		}
		if m == 0xDA { // SOS : la suite est l'image
			return segs, p, nil
		}
		l := int(binary.BigEndian.Uint16(b[p+2:]))
		if l < 2 || p+2+l > len(b) {
			return segs, p, errors.New("segment JPEG tronqué")
		}
		segs = append(segs, JPEGSegment{Marker: m, Data: b[p+4 : p+2+l]})
		p += 2 + l
	}
	return segs, p, errors.New("SOS introuvable")
}

// JPEGInfo extrait EXIF et indique la présence d'IPTC/XMP/commentaires.
func JPEGInfo(b []byte) (*Exif, []string, error) {
	segs, _, err := JPEGSegments(b)
	if err != nil {
		return nil, nil, err
	}
	var e *Exif
	var other []string
	for _, s := range segs {
		switch {
		case s.Marker == 0xE1 && bytes.HasPrefix(s.Data, []byte("Exif\x00\x00")):
			e, _ = ParseTIFF(s.Data[6:])
		case s.Marker == 0xE1 && bytes.HasPrefix(s.Data, []byte("http://ns.adobe.com/xap/1.0/")):
			other = append(other, "XMP")
		case s.Marker == 0xED:
			other = append(other, "IPTC/Photoshop")
		case s.Marker == 0xFE:
			other = append(other, "Commentaire : "+strings.TrimSpace(string(s.Data)))
		}
	}
	return e, other, nil
}

// CleanJPEG supprime EXIF, XMP, IPTC et commentaires ; conserve JFIF,
// profil ICC (APP2) et Adobe (APP14, nécessaire aux couleurs) et les données
// d'image à l'identique (aucune recompression).
func CleanJPEG(b []byte) ([]byte, error) {
	segs, sos, err := JPEGSegments(b)
	if err != nil {
		return nil, err
	}
	out := []byte{0xFF, 0xD8}
	for _, s := range segs {
		keep := (s.Marker < 0xE1 || s.Marker > 0xEF) && s.Marker != 0xFE
		if s.Marker == 0xE2 && bytes.HasPrefix(s.Data, []byte("ICC_PROFILE")) {
			keep = true
		}
		if s.Marker == 0xEE && bytes.HasPrefix(s.Data, []byte("Adobe")) {
			keep = true
		}
		if !keep {
			continue
		}
		out = append(out, 0xFF, s.Marker, byte((len(s.Data)+2)>>8), byte(len(s.Data)+2))
		out = append(out, s.Data...)
	}
	return append(out, b[sos:]...), nil
}

var pngSig = []byte("\x89PNG\r\n\x1a\n")

// PNGText liste les blocs texte et métadonnées d'un PNG.
func PNGText(b []byte) ([]string, error) {
	if !bytes.HasPrefix(b, pngSig) {
		return nil, errors.New("pas un PNG")
	}
	var out []string
	for p := 8; p+12 <= len(b); {
		l := int(binary.BigEndian.Uint32(b[p:]))
		t := string(b[p+4 : p+8])
		if p+12+l > len(b) {
			break
		}
		data := b[p+8 : p+8+l]
		switch t {
		case "tEXt", "iTXt", "zTXt":
			k, v, _ := bytes.Cut(data, []byte{0})
			s := string(k)
			if t == "tEXt" {
				s += " : " + string(v)
			}
			out = append(out, s)
		case "eXIf":
			out = append(out, "EXIF")
		case "tIME":
			out = append(out, "tIME")
		}
		p += 12 + l
	}
	return out, nil
}

// CleanPNG supprime tEXt, iTXt, zTXt, eXIf et tIME (pixels inchangés).
func CleanPNG(b []byte) ([]byte, error) {
	if !bytes.HasPrefix(b, pngSig) {
		return nil, errors.New("pas un PNG")
	}
	out := append([]byte(nil), pngSig...)
	for p := 8; p+12 <= len(b); {
		l := int(binary.BigEndian.Uint32(b[p:]))
		if p+12+l > len(b) {
			return nil, errors.New("PNG tronqué")
		}
		t := string(b[p+4 : p+8])
		if t != "tEXt" && t != "iTXt" && t != "zTXt" && t != "eXIf" && t != "tIME" {
			out = append(out, b[p:p+12+l]...)
		}
		p += 12 + l
	}
	return out, nil
}
