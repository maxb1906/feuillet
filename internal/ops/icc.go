package ops

import (
	"bytes"
	"encoding/binary"
	"math"
)

// SRGBProfile génère un profil ICC v2 sRGB (matrice + courbes TRC tabulées
// sur 1024 points, primaires adaptées D50). Écrit par Feuillet : aucune
// dépendance de licence.
func SRGBProfile() []byte {
	s15 := func(v float64) []byte {
		b := make([]byte, 4)
		binary.BigEndian.PutUint32(b, uint32(int32(math.Round(v*65536))))
		return b
	}
	xyz := func(x, y, z float64) []byte {
		b := []byte("XYZ \x00\x00\x00\x00")
		b = append(b, s15(x)...)
		b = append(b, s15(y)...)
		return append(b, s15(z)...)
	}
	curve := func() []byte {
		b := []byte("curv\x00\x00\x00\x00")
		n := 1024
		b = binary.BigEndian.AppendUint32(b, uint32(n))
		for i := 0; i < n; i++ {
			v := float64(i) / float64(n-1)
			var lin float64
			if v <= 0.04045 {
				lin = v / 12.92
			} else {
				lin = math.Pow((v+0.055)/1.055, 2.4)
			}
			b = binary.BigEndian.AppendUint16(b, uint16(math.Round(lin*65535)))
		}
		return b
	}
	desc := func(s string) []byte {
		b := []byte("desc\x00\x00\x00\x00")
		b = binary.BigEndian.AppendUint32(b, uint32(len(s)+1))
		b = append(b, s...)
		b = append(b, 0)
		b = append(b, make([]byte, 4+4+2+1+67)...) // Unicode et ScriptCode vides
		return b
	}
	text := func(s string) []byte { return append(append([]byte("text\x00\x00\x00\x00"), s...), 0) }
	trc := curve()
	tags := []struct {
		sig  string
		data []byte
	}{
		{"desc", desc("sRGB IEC61966-2.1 (Feuillet)")},
		{"cprt", text("No copyright, use freely")},
		{"wtpt", xyz(0.9642, 1.0, 0.8249)},
		{"rXYZ", xyz(0.4361, 0.2225, 0.0139)},
		{"gXYZ", xyz(0.3851, 0.7169, 0.0971)},
		{"bXYZ", xyz(0.1431, 0.0606, 0.7141)},
		{"rTRC", trc}, {"gTRC", trc}, {"bTRC", trc},
	}
	var data bytes.Buffer
	table := binary.BigEndian.AppendUint32(nil, uint32(len(tags)))
	off := 128 + 4 + 12*len(tags)
	shared := map[string]int{}
	for _, t := range tags {
		key := string(t.data)
		pos, ok := shared[key]
		if !ok {
			for (off+data.Len())%4 != 0 {
				data.WriteByte(0)
			}
			pos = off + data.Len()
			shared[key] = pos
			data.Write(t.data)
		}
		table = append(table, t.sig...)
		table = binary.BigEndian.AppendUint32(table, uint32(pos))
		table = binary.BigEndian.AppendUint32(table, uint32(len(t.data)))
	}
	h := make([]byte, 128)
	copy(h[4:], "lcms")
	h[8], h[9] = 2, 0x10 // version 2.1
	copy(h[12:], "mntr")
	copy(h[16:], "RGB ")
	copy(h[20:], "XYZ ")
	binary.BigEndian.PutUint16(h[24:], 2026)
	h[27], h[29] = 1, 1
	copy(h[36:], "acsp")
	copy(h[40:], "MSFT")
	copy(h[68:], s15(0.9642))
	copy(h[72:], s15(1.0))
	copy(h[76:], s15(0.8249))
	out := append(append(h, table...), data.Bytes()...)
	binary.BigEndian.PutUint32(out, uint32(len(out)))
	return out
}
