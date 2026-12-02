package platform

import (
	"image"
	"slices"
	"strings"
	"unicode"
)

func mixedOCRStopCandidate(text string) bool {
	if len(text) < 2 || !strings.HasSuffix(text, "o") {
		return false
	}
	previous := text[len(text)-2]
	return (previous >= 'a' && previous <= 'z' || previous >= 'A' && previous <= 'Z') &&
		strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}

func hasOCRStopShape(crop *OCRBitmap, word image.Rectangle) bool {
	if word.Empty() {
		return false
	}
	box := word.Inset(-2).Intersect(image.Rect(0, 0, crop.Width, crop.Height))
	if box.Dy() < 12 || box.Dx() < 12 {
		return false
	}
	luma := func(x, y int) int {
		i := (y*crop.Width + x) * 4
		return (int(crop.Pixels[i])*29 + int(crop.Pixels[i+1])*150 + int(crop.Pixels[i+2])*77) / 256
	}
	corners := []int{
		luma(box.Min.X, box.Min.Y), luma(box.Max.X-1, box.Min.Y),
		luma(box.Min.X, box.Max.Y-1), luma(box.Max.X-1, box.Max.Y-1),
	}
	low, high := slices.Min(corners), slices.Max(corners)
	if high-low > 24 {
		return false
	}
	background := (low + high) / 2
	ink := func(x, y int) bool {
		delta := luma(x, y) - background
		return delta >= 96 || delta <= -96
	}

	var runs []image.Rectangle
	var current image.Rectangle
	for x := box.Min.X; x < box.Max.X; x++ {
		minY, maxY := box.Max.Y, box.Min.Y
		for y := box.Min.Y; y < box.Max.Y; y++ {
			if ink(x, y) {
				minY, maxY = min(minY, y), max(maxY, y+1)
			}
		}
		if minY >= maxY {
			if !current.Empty() {
				runs = append(runs, current)
				current = image.Rectangle{}
			}
			continue
		}
		current = current.Union(image.Rect(x, minY, x+1, maxY))
	}

	if !current.Empty() || len(runs) < 3 {
		return false
	}
	last := runs[len(runs)-1]
	w, h := last.Dx(), last.Dy()
	if h < 4 || 3*w < 2*h || 2*w > 3*h {
		return false
	}
	heights := make([]int, 0, len(runs)-1)
	for _, glyph := range runs[:len(runs)-1] {
		heights = append(heights, glyph.Dy())
	}
	slices.Sort(heights)
	if 5*h > 3*heights[len(heights)/2] || last.Min.Y < word.Min.Y+word.Dy()/3 {
		return false
	}
	x, y := last.Min.X+(w-1)/2, last.Min.Y+(h-1)/2
	return !ink(x, y) && ink(x, last.Min.Y) && ink(x, last.Max.Y-1) &&
		ink(last.Min.X, y) && ink(last.Max.X-1, y)
}
