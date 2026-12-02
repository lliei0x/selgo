package platform

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

func TestWindowsOCRCreatesSoftwareBitmap(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr, _, _ := winRT.NewProc("RoInitialize").Call(1); !ok(hr) {
		t.Fatalf("RoInitialize: %08x", uint32(hr))
	}
	defer winRT.NewProc("RoUninitialize").Call()
	crop := &OCRBitmap{Pixels: []byte{4, 5, 6, 0, 7, 8, 9, 0}, Width: 2, Height: 1}
	bitmap := ocrSoftwareBitmap(crop)
	if bitmap == 0 {
		t.Fatal("WinRT could not create a bitmap from the BGRA crop")
	}
	release(bitmap)
}

func TestWindowsOCRRecognizesSyntheticText(t *testing.T) {
	if os.Getenv("SELGO_OCR_TESTS") != "1" {
		t.Skip("set SELGO_OCR_TESTS=1 on Windows 11 with Simplified Chinese and English OCR")
	}
	tests := []struct {
		name, fontName, text string
		chinese              bool
		rows                 int
	}{
		{"Chinese", "msyh.ttc", "中文识别测试", true, 1},
		{"English sentence", "arial.ttf", "The quick brown fox.", false, 1},
		{"English word", "arial.ttf", "machine", false, 1},
		{"Mixed terminal stop", "msyh.ttc", "请在周五前 review this pull request。", true, 1},
		{"Mixed terminal letter", "msyh.ttc", "请发一首 piano", true, 1},
		{"Large English", "arial.ttf", "The train leaves at eight tomorrow morning.", false, 10},
		{"Large mixed", "msyh.ttc", "请把 API 文档发给我", true, 16},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			lines, err := (windowsRegionOCR{}).Recognize(ctx, syntheticOCRBitmap(t, tt.fontName, tt.text, tt.rows))
			if err != nil || len(lines) != tt.rows {
				t.Fatalf("Windows OCR returned %q, %v", lines, err)
			}
			for _, got := range lines {
				want := tt.text
				if tt.chinese {
					got = strings.Join(strings.Fields(got), "")
					want = strings.Join(strings.Fields(want), "")
				}
				if !strings.EqualFold(got, want) {
					t.Fatalf("Windows OCR returned %q, want %q", got, want)
				}
			}
		})
	}
}

func syntheticOCRBitmap(t *testing.T, fontName, want string, rows int) *OCRBitmap {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(os.Getenv("WINDIR"), "Fonts", fontName))
	if err != nil {
		t.Fatal(err)
	}
	collection, err := opentype.ParseCollection(data)
	if err != nil {
		t.Fatal(err)
	}
	fontData, err := collection.Font(0)
	if err != nil {
		t.Fatal(err)
	}
	face, err := opentype.NewFace(fontData, &opentype.FaceOptions{Size: 44, DPI: 72})
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	mask := image.NewAlpha(image.Rect(0, 0, font.MeasureString(face, want).Ceil()+28, rows*60+28))
	d := font.Drawer{Dst: mask, Src: image.NewUniform(color.Opaque), Face: face}
	for row := range rows {
		d.Dot = fixed.P(14, row*60+60)
		d.DrawString(want)
	}
	crop := &OCRBitmap{Width: mask.Rect.Dx(), Height: mask.Rect.Dy()}
	crop.Pixels = make([]byte, crop.Width*crop.Height*4)
	for y := range crop.Height {
		for x := range crop.Width {
			gray := 255 - mask.AlphaAt(x, y).A
			i := (y*crop.Width + x) * 4
			crop.Pixels[i], crop.Pixels[i+1], crop.Pixels[i+2] = gray, gray, gray
		}
	}
	return crop
}
