package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

type point struct{ x, y float64 }
type curve struct {
	start point
	parts [][6]float64
}

var tile = curve{point{310, 100}, [][6]float64{
	{444, 100, 578, 100, 714, 100}, {850, 100, 924, 174, 924, 310},
	{924, 444, 924, 578, 924, 714}, {924, 850, 850, 924, 714, 924},
	{578, 924, 444, 924, 310, 924}, {174, 924, 100, 850, 100, 714},
	{100, 578, 100, 444, 100, 310}, {100, 174, 174, 100, 310, 100},
}}

var body = curve{point{601, 286}, [][6]float64{
	{799, 276, 963, 427, 968, 624},
	{973, 823, 828, 966, 628, 966},
	{551, 966, 489, 947, 443, 919},
	{420, 905, 411, 899, 393, 902},
	{365, 907, 339, 914, 314, 904},
	{289, 894, 286, 875, 299, 855},
	{314, 832, 330, 808, 329, 785},
	{328, 762, 307, 741, 294, 710},
	{277, 670, 268, 626, 271, 587},
	{282, 415, 422, 298, 601, 286},
}}

func ellipse(x, y, rx, ry float64) curve {
	const k = 0.55228475
	rkx, rky := float64(rx*k), float64(ry*k)
	return curve{point{x, y - ry}, [][6]float64{
		{x + rkx, y - ry, x + rx, y - rky, x + rx, y},
		{x + rx, y + rky, x + rkx, y + ry, x, y + ry},
		{x - rkx, y + ry, x - rx, y + rky, x - rx, y},
		{x - rx, y - rky, x - rkx, y - ry, x, y - ry},
	}}
}

func expression(small bool) []curve {
	if small {
		return []curve{ellipse(498, 604, 32, 38), ellipse(724, 593, 32, 38),
			{point{566, 691}, [][6]float64{
				{553, 681, 539, 695, 548, 710}, {577, 776, 647, 776, 679, 711},
				{690, 696, 676, 682, 663, 692}, {631, 718, 596, 718, 566, 691},
			}}}
	}
	return []curve{ellipse(502, 605, 23, 28), ellipse(718, 592, 23, 28),
		{point{569, 680}, [][6]float64{
			{560, 672, 548, 683, 555, 694}, {581, 732, 638, 733, 667, 696},
			{676, 685, 664, 673, 654, 681}, {628, 706, 594, 706, 569, 680},
		}}}
}

func (c curve) svg() string {
	var b strings.Builder
	fmt.Fprintf(&b, "M%g %g", c.start.x, c.start.y)
	for _, p := range c.parts {
		fmt.Fprintf(&b, "C%g %g %g %g %g %g", p[0], p[1], p[2], p[3], p[4], p[5])
	}
	return b.String() + "Z"
}

func viewport(small bool) (offset, span float64) {
	if small {
		return 60, 904
	}
	return 0, 1024
}

func (c curve) mask(size int, small bool) *image.Alpha {
	offset, span := viewport(small)
	coord := func(n float64) float32 { return float32((n - offset) * float64(size) / span) }
	first := rasterPoint{coord(c.start.x), coord(c.start.y)}
	outline := []rasterPoint{first}
	for _, p := range c.parts {
		end := rasterPoint{coord(p[4]), coord(p[5])}
		start := outline[len(outline)-1]
		outline = appendCubic(outline, [4]rasterPoint{start, {coord(p[0]), coord(p[1])}, {coord(p[2]), coord(p[3])}, end})
	}

	const rasterLimit = 512
	m := image.NewAlpha(image.Rect(0, 0, size, size))
	white := image.NewUniform(color.White)
	for y := 0; y < size; y += rasterLimit {
		for x := 0; x < size; x += rasterLimit {
			origin := image.Pt(x, y)
			rect := image.Rect(x, y, x+rasterLimit, y+rasterLimit).Intersect(m.Bounds())
			mask := image.NewAlpha(rect.Sub(origin))
			r := vector.NewRasterizer(mask.Bounds().Dx(), mask.Bounds().Dy())
			r.MoveTo(first.x-float32(x), first.y-float32(y))
			for _, p := range outline[1:] {
				r.LineTo(p.x-float32(x), p.y-float32(y))
			}
			r.ClosePath()
			r.Draw(mask, mask.Bounds(), white, image.Point{})
			draw.Draw(m, rect, mask, image.Point{}, draw.Src)
		}
	}
	return m
}

type rasterPoint struct{ x, y float32 }

func appendCubic(outline []rasterPoint, p [4]rasterPoint) []rasterPoint {
	deviation := func(control rasterPoint) float32 {
		dx := p[0].x - float32(2*control.x) + p[3].x
		dy := p[0].y - float32(2*control.y) + p[3].y
		return float32(dx*dx) + float32(dy*dy)
	}
	if curvature := max(deviation(p[1]), deviation(p[2])); curvature >= 0.333 {
		segments := 1 + int(math.Sqrt(math.Sqrt(3*float64(curvature))))
		step := 1 / float32(segments)
		var t float32
		for i := 1; i < segments; i++ {
			t += step
			points := p
			for remaining := 3; remaining > 0; remaining-- {
				for j := range remaining {
					a, b := points[j], points[j+1]
					points[j] = rasterPoint{a.x + float32(t*(b.x-a.x)), a.y + float32(t*(b.y-a.y))}
				}
			}
			outline = append(outline, points[0])
		}
	}
	return append(outline, p[3])
}

var (
	forestTop    = color.NRGBA{0x39, 0x73, 0x61, 255}
	forestBottom = color.NRGBA{0x28, 0x57, 0x47, 255}
	creamTop     = color.NRGBA{0xFF, 0xF8, 0xE8, 255}
	creamBottom  = color.NRGBA{0xF3, 0xE4, 0xC6, 255}
	faceColor    = color.NRGBA{0x24, 0x4B, 0x3E, 255}
	trayForest   = color.NRGBA{0x31, 0x64, 0x50, 255}
	trayCream    = color.NRGBA{0xFA, 0xEF, 0xD7, 255}
)

type gradient struct {
	rect        image.Rectangle
	top, bottom color.NRGBA
	y0, y1      float64
}

func (g gradient) ColorModel() color.Model { return color.NRGBAModel }
func (g gradient) Bounds() image.Rectangle { return g.rect }
func (g gradient) At(x, y int) color.Color {
	t := min(max((float64(y)+0.5-g.y0)/(g.y1-g.y0), 0), 1)
	mix := func(a, b uint8) uint8 { return uint8(float64(float64(a)*(1-t)) + float64(float64(b)*t) + .5) }
	return color.NRGBA{mix(g.top.R, g.bottom.R), mix(g.top.G, g.bottom.G), mix(g.top.B, g.bottom.B), 255}
}

func render(size int, small bool) *image.NRGBA {
	work := max(size, 512)
	dst := image.NewNRGBA(image.Rect(0, 0, work, work))
	var background, foreground image.Image
	if small {
		background, foreground = image.NewUniform(trayForest), image.NewUniform(trayCream)
	} else {
		scale := float64(work) / 1024
		background = gradient{dst.Bounds(), forestTop, forestBottom, 100 * scale, 924 * scale}
		foreground = gradient{dst.Bounds(), creamTop, creamBottom, 286 * scale, 966 * scale}
	}
	draw.Draw(dst, dst.Bounds(), background, image.Point{}, draw.Src)
	draw.DrawMask(dst, dst.Bounds(), foreground, image.Point{}, body.mask(work, small), image.Point{}, draw.Over)
	for _, c := range expression(small) {
		draw.DrawMask(dst, dst.Bounds(), image.NewUniform(faceColor), image.Point{}, c.mask(work, small), image.Point{}, draw.Over)
	}

	clip := tile.mask(work, small)
	for y := range work {
		for x := range work {
			i := dst.PixOffset(x, y)
			a := clip.AlphaAt(x, y).A
			dst.Pix[i+3] = a
			if a == 0 {
				dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2] = 0, 0, 0
			}
		}
	}
	if work == size {
		return dst
	}
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(out, out.Bounds(), dst, dst.Bounds(), draw.Src, nil)
	return out
}

func hex(c color.NRGBA) string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }

func svg(small bool) []byte {
	offset, span := viewport(small)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="%g %g %g %g" role="img" aria-labelledby="title"><title id="title">selgo — 边注精灵</title>`, offset, offset, span, span)
	fmt.Fprintf(&b, `<defs><clipPath id="tile"><path d="%s"/></clipPath>`, tile.svg())
	bg, fg := hex(trayForest), hex(trayCream)
	if !small {
		fmt.Fprintf(&b, `<linearGradient id="forest" gradientUnits="userSpaceOnUse" x1="0" y1="100" x2="0" y2="924"><stop stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient>`, hex(forestTop), hex(forestBottom))
		fmt.Fprintf(&b, `<linearGradient id="cream" gradientUnits="userSpaceOnUse" x1="0" y1="286" x2="0" y2="966"><stop stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient>`, hex(creamTop), hex(creamBottom))
		bg, fg = "url(#forest)", "url(#cream)"
	}
	b.WriteString(`</defs><g clip-path="url(#tile)">`)
	fmt.Fprintf(&b, `<path id="background" d="%s" fill="%s"/><path id="sprite" d="%s" fill="%s"/>`, tile.svg(), bg, body.svg(), fg)
	fmt.Fprintf(&b, `<g id="expression" fill="%s">`, hex(faceColor))
	for _, c := range expression(small) {
		fmt.Fprintf(&b, `<path d="%s"/>`, c.svg())
	}
	b.WriteString("</g></g></svg>\n")
	return []byte(b.String())
}

func pngBytes(size int, small bool) ([]byte, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, render(size, small)); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func generate(out string) error {
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	for _, item := range []struct {
		name  string
		size  int
		small bool
	}{{"icon.png", 1024, false}, {"tray.png", 32, true}, {"icon-16.png", 16, true},
		{"icon-24.png", 24, true}, {"icon-48.png", 48, false}, {"icon-64.png", 64, false},
		{"icon-128.png", 128, false}, {"icon-256.png", 256, false}, {"icon-512.png", 512, false}} {
		data, err := pngBytes(item.size, item.small)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, item.name), data, 0644); err != nil {
			return err
		}
	}
	for _, item := range []struct {
		name  string
		small bool
	}{{"icon.svg", false}, {"tray.svg", true}} {
		if err := os.WriteFile(filepath.Join(out, item.name), svg(item.small), 0644); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	out := flag.String("out", "icon", "output directory, relative to the working directory")
	flag.Parse()
	if err := generate(*out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Generated selgo icon assets in", *out)
}
