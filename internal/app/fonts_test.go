package app

import (
	"bytes"
	"image"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPaletteNamesFollowSelectedFont(t *testing.T) {
	a := polishApp()
	var chosen string
	for _, name := range []string{"Consolas", "Menlo", "DejaVu Sans Mono"} {
		if a.fontSet[name] {
			chosen = name
			break
		}
	}
	if chosen == "" {
		t.Skip("requires an installed monospace comparison font")
	}
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, 920, 620)
	labels := func() map[string][]byte {
		t.Helper()
		tt.Frame()
		tt.Advance(time.Second)
		pixels := map[string][]byte{}
		for _, f := range families {
			r, ok := tt.AccessByRole(ui.RoleRadio, f.name)
			if !ok {
				t.Fatal("missing theme", f.name)
			}

			box := ui.Rect{X: r.Bounds.X + 5, Y: r.Bounds.Y + r.Bounds.H/2 - 13, W: 94, H: 26}
			pixels[f.name] = controlPixels(tt, box)
		}
		return pixels
	}
	original := labels()
	a.prefs.Font = chosen
	changed := labels()
	savePolishFrame(t, tt, "default-custom-font")
	a.prefs.Font = "missing test font"
	fallback := labels()
	for _, f := range families {
		if bytes.Equal(original[f.name], changed[f.name]) || !bytes.Equal(original[f.name], fallback[f.name]) {
			t.Errorf("%s did not redraw with %s and return to the system font", f.name, chosen)
		}
	}
}

func TestSystemFontUsesInstalledChineseFallback(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows Chinese fallback rendering")
	}
	a := polishApp()
	if !a.fontSet["Microsoft YaHei UI"] {
		t.Skip("Microsoft YaHei UI is unavailable")
	}
	render := func(font string) *ui.Tester {
		return ui.NewTester(func(c *ui.Context) {
			a.theme(c)
			ui.Column(c).Fill().Font(font).Background(c.Theme().Surface).Children(func() {
				ui.Text(c, "设置文字名词复数").Font(font).FontSize(24).LineHeight(1.5)
			})
		}, 400, 70)
	}
	want := render("Microsoft YaHei UI").Image()
	got := render(systemFont()).Image()
	if bytes.Equal(want.Pix, render("SimSun").Image().Pix) {
		t.Skip("system font replacement prevents font verification, run the compiled tester as selgo.exe")
	}
	savePolishFrame(t, render("Microsoft YaHei UI"), "chinese-yahei")
	savePolishFrame(t, render(systemFont()), "chinese-system-fallback")
	savePolishFrame(t, render("SimSun"), "chinese-simsun")

	bounds := func(img *image.RGBA) image.Rectangle {
		var ink image.Rectangle
		background := img.RGBAAt(img.Rect.Max.X-1, img.Rect.Max.Y-1)
		for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
			for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
				if img.RGBAAt(x, y) != background {
					ink = ink.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		return ink
	}
	actual, expected := bounds(got), bounds(want)
	dy := actual.Min.Y - expected.Min.Y
	if actual.Empty() || actual.Size() != expected.Size() || actual.Min.X != expected.Min.X || dy < -1 || dy > 1 {
		t.Fatal("unexpected Chinese glyph dimensions or placement", actual, expected)
	}
	for y := expected.Min.Y; y < expected.Max.Y; y++ {
		for x := expected.Min.X; x < expected.Max.X; x++ {
			if got.RGBAAt(x, y+dy) != want.RGBAAt(x, y) {
				t.Fatalf("Chinese fallback glyph differs at %d,%d", x, y)
			}
		}
	}
}
