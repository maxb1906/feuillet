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
	{".", "feuillet", "Feuillet — boîte à outils PDF hors ligne", color.NRGBA{0, 121, 128, 255}, drawPage},
}

func main() {
	ver := flag.String("version", "0.0.0", "version")
	preview := flag.String("preview", "", "dossier où écrire les icônes en PNG (contrôle visuel)")
	flag.Parse()
	fv := fileVersion(*ver)
	for _, t := range tools {
		dirs, _ := filepath.Glob(filepath.Join(t.pkg, "cmd", "*"))
		if len(dirs) == 0 {
			continue
		}
		rs := &winres.ResourceSet{}
		rs.SetManifest(winres.AppManifest{
			Identity:       winres.AssemblyIdentity{Name: "feuillet"},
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
			version.ProductName: "Feuillet", version.FileDescription: t.desc, version.OriginalFilename: t.exe + ".exe",
			version.InternalName: t.exe, version.LegalCopyright: "Feuillet — GPL-3.0", version.ProductVersion: *ver,
			version.FileVersion: *ver, version.CompanyName: "Feuillet (suites Casse et Établi)",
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

var white = color.NRGBA{255, 255, 255, 255}
var shade = color.NRGBA{255, 255, 255, 140}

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
