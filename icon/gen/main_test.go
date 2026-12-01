package main

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestSpriteOutlineHasSmoothJoins(t *testing.T) {
	for i, p := range body.parts {
		next := body.parts[(i+1)%len(body.parts)]
		ax, ay := p[4]-p[2], p[5]-p[3]
		bx, by := next[0]-p[4], next[1]-p[5]
		cosine := (ax*bx + ay*by) / (math.Hypot(ax, ay) * math.Hypot(bx, by))
		if math.IsNaN(cosine) || cosine < .999 {
			t.Errorf("join %d changes direction sharply: cosine=%g", i, cosine)
		}
	}
}

func TestSavedAssetsMatchGenerator(t *testing.T) {
	out := t.TempDir()
	if err := generate(out); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		generated, err := os.ReadFile(filepath.Join(out, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		saved, err := os.ReadFile(filepath.Join("..", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(generated, saved) {
			t.Errorf("%s is stale; run go generate ./icon", entry.Name())
		}
	}
}

func TestGenerationReportsUnwritableDestination(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(destination, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := generate(destination); err == nil {
		t.Fatal("generation into a regular file must fail")
	}
	got, err := os.ReadFile(destination)
	if err != nil || string(got) != "keep" {
		t.Fatalf("existing file changed: %q, %v", got, err)
	}
}

func TestSmallIconFeaturesAndTransparency(t *testing.T) {
	luminance := func(c color.Color) float64 {
		n := color.NRGBAModel.Convert(c).(color.NRGBA)
		linear := func(v uint8) float64 {
			s := float64(v) / 255
			if s <= .04045 {
				return s / 12.92
			}
			return math.Pow((s+.055)/1.055, 2.4)
		}
		return .2126*linear(n.R) + .7152*linear(n.G) + .0722*linear(n.B)
	}
	for _, size := range []int{16, 24, 32} {
		im := render(size, true)
		for _, p := range []image.Point{{0, 0}, {size - 1, 0}, {0, size - 1}, {size - 1, size - 1}} {
			if im.NRGBAAt(p.X, p.Y).A != 0 {
				t.Errorf("%dpx corner %v is not transparent", size, p)
			}
		}
		coord := func(v float64) int { return int((v - 60) * float64(size) / 904) }
		paper := luminance(im.At(coord(600), coord(480)))
		for _, feature := range []point{{498, 604}, {724, 593}, {614, 730}} {
			x, y := coord(feature.x), coord(feature.y)
			ink := 1.0
			for yy := y - 1; yy <= y+1; yy++ {
				for xx := x - 1; xx <= x+1; xx++ {
					ink = min(ink, luminance(im.At(xx, yy)))
				}
			}
			if contrast := (paper + .05) / (ink + .05); contrast < 3 {
				t.Errorf("%dpx facial feature %v has insufficient contrast: %.2f", size, feature, contrast)
			}
		}
	}
}
