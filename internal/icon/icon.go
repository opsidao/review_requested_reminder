// Package icon renders the tray icons at runtime so no binary assets are
// needed. The glyph is a "pull request" symbol; variants add a badge.
package icon

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

type Variant int

const (
	Idle Variant = iota
	Pending
	Warning
)

const (
	size    = 64
	samples = 4 // supersampling per axis for anti-aliasing
	stroke  = 3.2
)

var (
	glyphColor   = color.NRGBA{0xd0, 0xd0, 0xd0, 0xff}
	pendingColor = color.NRGBA{0xf0, 0x88, 0x3e, 0xff}
	warningColor = color.NRGBA{0xe5, 0x53, 0x4b, 0xff}
	black        = color.NRGBA{0, 0, 0, 0xff}
)

// Template returns a black-on-transparent icon for macOS template rendering.
func Template(v Variant) []byte { return render(v, true) }

// Colored returns an icon suitable for Linux status notifier hosts.
func Colored(v Variant) []byte { return render(v, false) }

type point struct{ x, y float64 }

func dist(a, b point) float64 { return math.Hypot(a.x-b.x, a.y-b.y) }

func segDist(p, a, b point) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	t := ((p.x-a.x)*dx + (p.y-a.y)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return dist(p, point{a.x + t*dx, a.y + t*dy})
}

func ring(p, c point, r float64) bool { return math.Abs(dist(p, c)-r) <= stroke }
func line(p, a, b point) bool         { return segDist(p, a, b) <= stroke }

func glyph(p point) bool {
	arcC := point{40, 22}
	onArc := p.x >= arcC.x && p.y <= arcC.y && math.Abs(dist(p, arcC)-6) <= stroke
	return ring(p, point{14, 13}, 6) ||
		ring(p, point{14, 51}, 6) ||
		line(p, point{14, 19}, point{14, 45}) ||
		ring(p, point{46, 51}, 6) ||
		line(p, point{46, 45}, point{46, 22}) ||
		onArc ||
		line(p, point{40, 16}, point{30, 16}) ||
		line(p, point{30, 16}, point{36, 10}) ||
		line(p, point{30, 16}, point{36, 22})
}

var badgeCenter = point{54, 10}

const badgeR = 9.5

func badge(p point, v Variant) bool {
	if dist(p, badgeCenter) > badgeR {
		return false
	}
	if v == Warning {
		// Cut an exclamation mark out of the disc.
		bang := segDist(p, point{54, 4}, point{54, 11}) <= 1.7 || dist(p, point{54, 15}) <= 1.9
		return !bang
	}
	return true
}

func render(v Variant, template bool) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var glyphHits, badgeHits int
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					p := point{float64(x) + (float64(sx)+0.5)/samples, float64(y) + (float64(sy)+0.5)/samples}
					switch {
					case v != Idle && badge(p, v):
						badgeHits++
					case v != Idle && dist(p, badgeCenter) <= badgeR+2.5:
						// Clearance ring keeps the badge visually separate.
					case glyph(p):
						glyphHits++
					}
				}
			}
			total := float64(samples * samples)
			if glyphHits+badgeHits == 0 {
				continue
			}
			c := glyphColor
			if badgeHits > glyphHits {
				c = pendingColor
				if v == Warning {
					c = warningColor
				}
			}
			if template {
				c = black
			}
			c.A = uint8(math.Round(255 * float64(glyphHits+badgeHits) / total))
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
