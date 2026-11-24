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

// trayShader returns the colour of the tray icon at p (in 64x64 design space).
func trayShader(v Variant, template bool) func(point) (color.NRGBA, bool) {
	badgeColor := pendingColor
	if v == Warning {
		badgeColor = warningColor
	}
	return func(p point) (color.NRGBA, bool) {
		c, ok := color.NRGBA{}, false
		switch {
		case v != Idle && badge(p, v):
			c, ok = badgeColor, true
		case v != Idle && dist(p, badgeCenter) <= badgeR+2.5:
			// Clearance ring keeps the badge visually separate.
		case glyph(p):
			c, ok = glyphColor, true
		}
		if ok && template {
			c = black
		}
		return c, ok
	}
}

var (
	appBackground = color.NRGBA{0x24, 0x29, 0x2f, 0xff}
	appGlyph      = color.NRGBA{0xf6, 0xf8, 0xfa, 0xff}
)

// App renders the application icon (for the macOS .app bundle) at size px:
// the PR glyph with a pending badge on a dark rounded square, inset like
// Apple's icon template.
func App(size int) []byte {
	const (
		margin = 6.25 // 100/1024 of the canvas, per Apple's grid
		radius = 11.5
		scale  = 0.58 // glyph size relative to the tray glyph
	)
	glyphCenter := point{32, 32}
	return rasterize(size, func(p point) (color.NRGBA, bool) {
		if !inRoundedRect(p, margin, 64-margin, radius) {
			return color.NRGBA{}, false
		}
		q := point{glyphCenter.x + (p.x-32)/scale, glyphCenter.y + (p.y-32)/scale}
		switch {
		case badge(q, Pending):
			return pendingColor, true
		case dist(q, badgeCenter) <= badgeR+2.5:
		case glyph(q):
			return appGlyph, true
		}
		return appBackground, true
	})
}

func inRoundedRect(p point, lo, hi, r float64) bool {
	if p.x < lo || p.x > hi || p.y < lo || p.y > hi {
		return false
	}
	cx := math.Max(lo+r, math.Min(hi-r, p.x))
	cy := math.Max(lo+r, math.Min(hi-r, p.y))
	return dist(p, point{cx, cy}) <= r
}

func render(v Variant, template bool) []byte { return rasterize(size, trayShader(v, template)) }

// rasterize renders a shader defined over 64x64 design space into a
// px-by-px anti-aliased PNG.
func rasterize(px int, shade func(point) (color.NRGBA, bool)) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, px, px))
	k := float64(size) / float64(px)
	for y := 0; y < px; y++ {
		for x := 0; x < px; x++ {
			// Accumulate premultiplied colour so edges blend correctly.
			var r, g, b, a float64
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					p := point{(float64(x) + (float64(sx)+0.5)/samples) * k, (float64(y) + (float64(sy)+0.5)/samples) * k}
					if c, ok := shade(p); ok {
						ca := float64(c.A) / 255
						r += float64(c.R) * ca
						g += float64(c.G) * ca
						b += float64(c.B) * ca
						a += ca
					}
				}
			}
			if a == 0 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(r / a)),
				G: uint8(math.Round(g / a)),
				B: uint8(math.Round(b / a)),
				A: uint8(math.Round(255 * a / (samples * samples))),
			})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
