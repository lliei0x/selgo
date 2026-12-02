package platform

import (
	"context"
	"errors"
	"image"
	"slices"
	"strings"
	"unicode"
)

var ErrOCRLanguage = errors.New("本机缺少所需的 OCR 识别能力")
var ErrOCRCapture = errors.New("无法截取屏幕，请重新框选")
var ErrOCRRead = errors.New("无法识别选区，请重新框选")

func HasOCRText(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool {
		return unicode.Is(unicode.Han, r) || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z'
	})
}

func recognizeBilingual(ctx context.Context, recognize func(chinese bool) ([]string, error)) ([]string, error) {
	first, firstErr := recognize(true)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if firstErr == nil && slices.ContainsFunc(first, func(line string) bool {
		return strings.ContainsFunc(line, func(r rune) bool { return unicode.Is(unicode.Han, r) })
	}) {
		return first, nil
	}
	english, englishErr := recognize(false)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if englishErr == nil && slices.ContainsFunc(english, HasOCRText) {
		return english, nil
	}
	if firstErr == nil && (errors.Is(englishErr, ErrOCRLanguage) || slices.ContainsFunc(first, HasOCRText)) {
		return first, nil
	}
	if englishErr == nil {
		return nil, nil
	}
	if errors.Is(englishErr, ErrOCRLanguage) && !errors.Is(firstErr, ErrOCRLanguage) {
		return nil, firstErr
	}
	return english, englishErr
}

type RegionOCR interface {
	Monitor() (image.Rectangle, int64, error)
	Freeze(context.Context, image.Rectangle) (*OCRBitmap, error)
	Show(image.Rectangle, *OCRBitmap, func(image.Rectangle, *OCRBitmap, error)) (cancel func(), err error)
	Recognize(context.Context, *OCRBitmap) ([]string, error)
}

type OCRBitmap struct {
	Pixels        []byte
	Width, Height int
	release       func()
}

func (b *OCRBitmap) Close() {
	if b == nil || b.release == nil {
		return
	}
	release := b.release
	b.release, b.Pixels = nil, nil
	release()
}

func (b *OCRBitmap) crop(r image.Rectangle) *OCRBitmap {
	if r.Empty() {
		return nil
	}
	stride := r.Dx() * 4
	crop := &OCRBitmap{Pixels: make([]byte, stride*r.Dy()), Width: r.Dx(), Height: r.Dy()}
	for y := range r.Dy() {
		start := ((r.Min.Y+y)*b.Width + r.Min.X) * 4
		copy(crop.Pixels[y*stride:], b.Pixels[start:start+stride])
	}
	return crop
}

func regionRect(start, end image.Point, size image.Rectangle) image.Rectangle {
	return image.Rectangle{Min: start, Max: end}.Canon().Intersect(size)
}
