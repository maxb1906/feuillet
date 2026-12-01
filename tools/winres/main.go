// Commande winres génère, pour chaque exe, un fichier .syso contenant le
// manifeste (asInvoker, DPI PerMonitorV2, chemins longs, styles visuels),
// une icône dessinée et les informations de version. Outil de construction
// uniquement : rien de ce paquet n'est lié dans les exe.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

type tool struct {
	pkg, exe, desc string
	bg             color.NRGBA
	draw           func(c *canvas)
}

var tools = []tool{
	{"console", "Casse", "Casse — console de la suite", color.NRGBA{44, 93, 143, 255}, drawCase},
	{"presse", "Presse", "Presse — diagnostic d'impression", color.NRGBA{176, 58, 46, 255}, drawPrinter},
	{"trame", "Trame", "Trame — inspecteur USB et série", color.NRGBA{30, 125, 50, 255}, drawUSB},
	{"mire", "Mire", "Mire — audit d'écrans", color.NRGBA{88, 50, 140, 255}, drawMonitor},
	{"feuillet", "Feuillet", "Feuillet — boîte à outils PDF hors ligne", color.NRGBA{0, 121, 128, 255}, drawPage},
}

func main() {
	ver := flag.String("version", "0.0.0", "version")
	preview := flag.String("preview", "", "dossier où écrire les icônes en PNG (contrôle visuel)")
	flag.Parse()
	fv := fileVersion(*ver)
	for _, t := range tools {
		dirs, _ := filepath.Glob(filepath.Join("casse", t.pkg, "cmd", "*"))
		if len(dirs) == 0 {
			continue
		}
		rs := &winres.ResourceSet{}
		rs.SetManifest(winres.AppManifest{
			Identity:       winres.AssemblyIdentity{Name: "suites.casse." + t.pkg},
			Description:    t.desc,
			Compatibility:  winres.Win10AndAbove,
			ExecutionLevel: winres.AsInvoker,
			DPIAwareness:   winres.DPIPerMonitorV2,
			LongPathAware:  true,
		})
		c := newCanvas(256, t.bg)
		t.draw(c)
		if *preview != "" {
			f, _ := os.Create(filepath.Join(*preview, t.exe+".png"))
			_ = png.Encode(f, c.img)
			f.Close()
		}
		icon, err := winres.NewIconFromResizedImage(c.img, []int{256, 64, 48, 32, 16})
		if err != nil {
			fail(err)
		}
		if err := rs.SetIcon(winres.Name("APPICON"), icon); err != nil {
			fail(err)
		}
		vi := version.Info{}
		vi.SetFileVersion(fv)
		vi.SetProductVersion(fv)
		for k, v := range map[string]string{
			version.ProductName: "Casse", version.FileDescription: t.desc, version.OriginalFilename: t.exe + ".exe",
			version.InternalName: t.exe, version.LegalCopyright: "Suite Casse", version.ProductVersion: *ver,
			version.FileVersion: *ver, version.CompanyName: "Suite Casse",
		} {
			_ = vi.Set(0x040C, k, v) // fr-FR
		}
		rs.SetVersionInfo(vi)
		for _, d := range dirs {
			for _, arch := range []winres.Arch{winres.ArchAMD64, winres.ArchARM64} {
				p := filepath.Join(d, fmt.Sprintf("rsrc_windows_%s.syso", arch))
				f, err := os.Create(p)
				if err != nil {
					fail(err)
				}
				if err := rs.WriteObject(f, arch); err != nil {
					fail(err)
				}
				f.Close()
			}
		}
	}
}

func fileVersion(v string) string {
	m := regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)`).FindStringSubmatch(v)
	if m == nil {
		return "0.0.0.0"
	}
	return m[1] + "." + m[2] + "." + m[3] + ".0"
}

func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }

// --- dessin minimal (anticrénelage par suréchantillonnage 4×4) ---

type canvas struct {
	img *image.NRGBA
	n   int
}

func newCanvas(n int, bg color.NRGBA) *canvas {
	c := &canvas{img: image.NewNRGBA(image.Rect(0, 0, n, n)), n: n}
	c.fill(func(x, y float64) bool { return inRoundRect(x, y, 8, 8, 248, 248, 44) }, bg)
	return c
}

func (c *canvas) fill(in func(x, y float64) bool, col color.NRGBA) {
	for y := 0; y < c.n; y++ {
		for x := 0; x < c.n; x++ {
			hit := 0
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					if in(float64(x)+(float64(sx)+.5)/4, float64(y)+(float64(sy)+.5)/4) {
						hit++
					}
				}
			}
			if hit == 0 {
				continue
			}
			a := float64(hit) / 16 * float64(col.A) / 255
			o := c.img.NRGBAAt(x, y)
			oa := float64(o.A) / 255
			na := a + oa*(1-a)
			mix := func(cv, ov uint8) uint8 {
				if na == 0 {
					return 0
				}
				return uint8((float64(cv)*a + float64(ov)*oa*(1-a)) / na)
			}
			c.img.SetNRGBA(x, y, color.NRGBA{mix(col.R, o.R), mix(col.G, o.G), mix(col.B, o.B), uint8(na * 255)})
		}
	}
}

func inRoundRect(x, y, x0, y0, x1, y1, r float64) bool {
	if x < x0 || x > x1 || y < y0 || y > y1 {
		return false
	}
	cx := math.Max(x0+r, math.Min(x, x1-r))
	cy := math.Max(y0+r, math.Min(y, y1-r))
	return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r
}

func (c *canvas) rect(x0, y0, x1, y1, r float64, col color.NRGBA) {
	c.fill(func(x, y float64) bool { return inRoundRect(x, y, x0, y0, x1, y1, r) }, col)
}

func (c *canvas) circle(cx, cy, r float64, col color.NRGBA) {
	c.fill(func(x, y float64) bool { return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r }, col)
}

var white = color.NRGBA{255, 255, 255, 255}
var shade = color.NRGBA{255, 255, 255, 140}

func drawCase(c *canvas) { // casse typographique : casiers
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			w := 52.0
			if j == 1 && i == 1 {
				w = 52
			}
			c.rect(48+float64(j)*56, 52+float64(i)*52, 48+float64(j)*56+w-8, 52+float64(i)*52+44, 6, map[bool]color.NRGBA{true: white, false: shade}[(i+j)%2 == 0])
		}
	}
	c.rect(40, 208, 216, 216, 3, white)
}

func drawPrinter(c *canvas) {
	c.rect(78, 40, 178, 104, 4, white)  // papier entrant
	c.rect(40, 96, 216, 176, 14, shade) // corps
	c.rect(40, 96, 216, 176, 14, shade) //
	c.rect(70, 150, 186, 220, 4, white) // papier sortant
	c.rect(84, 170, 172, 178, 2, shade) // lignes
	c.rect(84, 190, 150, 198, 2, shade) //
	c.circle(190, 120, 8, color.NRGBA{120, 255, 120, 255})
}

func drawUSB(c *canvas) {
	c.rect(122, 52, 134, 200, 4, white)
	c.circle(128, 206, 22, white)
	c.fill(func(x, y float64) bool { return y > 34 && y < 64 && math.Abs(x-128) < (y-34)*0.7 }, white)
	c.rect(76, 110, 88, 150, 3, white)
	c.rect(76, 140, 128, 152, 3, white)
	c.circle(82, 104, 14, white)
	c.rect(168, 92, 196, 120, 2, white)
	c.rect(176, 110, 188, 168, 3, white)
	c.rect(128, 158, 188, 170, 3, white)
}

func drawMonitor(c *canvas) {
	c.rect(30, 46, 226, 176, 10, white)
	bars := []color.NRGBA{{255, 255, 255, 255}, {255, 230, 0, 255}, {0, 220, 230, 255}, {0, 200, 60, 255}, {220, 0, 200, 255}, {230, 30, 30, 255}, {30, 40, 220, 255}}
	w := 180.0 / float64(len(bars))
	for i, b := range bars {
		c.rect(38+float64(i)*w, 54, 38+float64(i+1)*w, 168, 0, b)
	}
	c.rect(116, 176, 140, 206, 0, white)
	c.rect(80, 204, 176, 216, 5, white)
}

func drawPage(c *canvas) {
	c.fill(func(x, y float64) bool {
		return inRoundRect(x, y, 64, 32, 192, 224, 8) && !(x+y > 192+32+44-0 && x > 148 && y < 76)
	}, white)
	c.fill(func(x, y float64) bool {
		return x > 148 && y < 76 && x+y <= 148+76+0 && y > 32 && x < 192 && x+y > 192+32
	}, shade)
	for i := 0; i < 5; i++ {
		c.rect(84, 96+float64(i)*24, 172-float64(i%2)*28, 104+float64(i)*24, 3, color.NRGBA{0, 121, 128, 200})
	}
}
