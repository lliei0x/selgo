package platform

import (
	"bytes"
	"context"
	"errors"
	"image"
	"slices"
	"testing"
)

func TestOCRStopShapeDistinguishesTerminalGlyphs(t *testing.T) {
	for _, test := range []struct {
		name         string
		mark         image.Rectangle
		hollow, want bool
	}{
		{"stop", image.Rect(25, 16, 33, 24), true, true},
		{"lowercase o", image.Rect(25, 8, 39, 24), true, false},
		{"solid mark", image.Rect(25, 16, 33, 24), false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			crop := &OCRBitmap{Width: 42, Height: 29, Pixels: make([]byte, 42*29*4)}
			draw := func(r image.Rectangle, hollow bool) {
				for y := r.Min.Y; y < r.Max.Y; y++ {
					for x := r.Min.X; x < r.Max.X; x++ {
						if hollow && x > r.Min.X && x < r.Max.X-1 && y > r.Min.Y && y < r.Max.Y-1 {
							continue
						}
						i := (y*crop.Width + x) * 4
						crop.Pixels[i], crop.Pixels[i+1], crop.Pixels[i+2] = 255, 255, 255
					}
				}
			}
			draw(image.Rect(3, 5, 9, 24), false)
			draw(image.Rect(12, 8, 21, 24), false)
			draw(test.mark, test.hollow)
			if got := hasOCRStopShape(crop, image.Rect(3, 5, test.mark.Max.X, 24)); got != test.want {
				t.Fatal(got)
			}
		})
	}
}

func TestOCRChoosesAvailableRecognizer(t *testing.T) {
	tests := []struct {
		name        string
		chinese     []string
		english     []string
		chineseErr  error
		englishErr  error
		want        []string
		wantErr     error
		wantEnglish bool
	}{
		{name: "Chinese", chinese: []string{"中文"}, want: []string{"中文"}},
		{name: "English", chinese: []string{"Englsh"}, english: []string{"English"}, want: []string{"English"}, wantEnglish: true},
		{name: "English only", chineseErr: ErrOCRLanguage, english: []string{"English"}, want: []string{"English"}, wantEnglish: true},
		{name: "Chinese only", chinese: []string{"English"}, englishErr: ErrOCRLanguage, want: []string{"English"}, wantEnglish: true},
		{name: "English pass failed", chinese: []string{"English"}, englishErr: ErrOCRRead, want: []string{"English"}, wantEnglish: true},
		{name: "blank", english: []string{"123"}, wantEnglish: true},
		{name: "neither installed", chineseErr: ErrOCRLanguage, englishErr: ErrOCRLanguage, wantErr: ErrOCRLanguage, wantEnglish: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ranEnglish := false
			lines, err := recognizeBilingual(context.Background(), func(chinese bool) ([]string, error) {
				if chinese {
					return tt.chinese, tt.chineseErr
				}
				ranEnglish = true
				return tt.english, tt.englishErr
			})
			if ranEnglish != tt.wantEnglish || !errors.Is(err, tt.wantErr) || !slices.Equal(lines, tt.want) {
				t.Fatalf("got %q, %v, English attempted: %t", lines, err, ranEnglish)
			}
		})
	}
}

func TestOCREngineSelectionStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := recognizeBilingual(ctx, func(chinese bool) ([]string, error) {
		if !chinese {
			t.Fatal("English OCR started after cancellation")
		}
		cancel()
		return []string{"text"}, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestOCRCropClampsAndCopiesFrozenPixels(t *testing.T) {
	frame := &OCRBitmap{Width: 3, Height: 2, Pixels: []byte{
		1, 2, 3, 0, 4, 5, 6, 0, 7, 8, 9, 0,
		10, 11, 12, 0, 13, 14, 15, 0, 16, 17, 18, 0,
	}}
	box := regionRect(image.Pt(10, 4), image.Pt(1, 0), image.Rect(0, 0, 3, 2))
	crop := frame.crop(box)
	clear(frame.Pixels)
	if crop.Width != 2 || crop.Height != 2 || !bytes.Equal(crop.Pixels, []byte{4, 5, 6, 0, 7, 8, 9, 0, 13, 14, 15, 0, 16, 17, 18, 0}) {
		t.Fatal("crop did not retain the selected pixels", box, crop)
	}
	if frame.crop(regionRect(image.Pt(1, 1), image.Pt(1, 1), image.Rect(0, 0, 3, 2))) != nil {
		t.Fatal("zero-area click produced a crop")
	}
}
