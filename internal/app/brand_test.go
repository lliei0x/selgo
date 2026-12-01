package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"selgo/icon"

	"github.com/egoist/mygo/ui"
)

var testBrand = func() struct {
	tray      []byte
	selection *ui.SVG
	logo      *ui.SVG
} {
	return struct {
		tray      []byte
		selection *ui.SVG
		logo      *ui.SVG
	}{icon.Tray, ui.MustParseSVG(icon.SelectionLogo), ui.MustParseSVG(icon.AppLogo)}
}()

func assertBrandColors(t *testing.T, img *image.RGBA) {
	t.Helper()
	green, cream := 0, 0
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			p := img.RGBAAt(x, y)
			if p.A > 240 && p.G > p.R+20 && p.G > p.B+8 && p.G < 140 {
				green++
			}
			if p.A > 240 && p.R > 230 && p.G > 215 && p.B > 170 && p.B < 235 && p.R > p.B+15 {
				cream++
			}
		}
	}
	if green < 60 || cream < 60 {
		t.Fatalf("brand image is missing or tinted: green=%d cream=%d", green, cream)
	}
}

func saveBrandRender(t *testing.T, name string, img image.Image) {
	t.Helper()
	if dir := os.Getenv("SELGO_BRAND_RENDER_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, img)
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			t.Fatal(err, closeErr)
		}
	}
}

func TestBrandInSelectionButtonAndAbout(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, scale := range []float32{1, 2} {
			t.Run(fmt.Sprintf("dark-%v-scale-%g", dark, scale), func(t *testing.T) {
				a := testApp()
				a.systemDark = dark

				a.prefs.ThemeFamily = "Rosé Pine"
				button := ui.NewTester(a.selectionButtonView, selectionButtonWidth, selectionButtonHeight)
				button.SetScale(scale)
				assertBrandColors(t, button.Image())
				saveBrandRender(t, fmt.Sprintf("button-dark-%v-%gx", dark, scale), button.Image())
				button.Move(selectionButtonWidth/2, selectionButtonHeight/2)
				button.Frame()
				assertBrandColors(t, button.Image())
				control, ok := button.AccessByRole(ui.RoleButton, "翻译所选文字")
				if !ok || control.Disabled || control.Bounds != (ui.Rect{W: selectionButtonWidth, H: selectionButtonHeight}) {
					t.Fatal("selection action lost its accessible hit area", control)
				}

				a.prefs.SelectionEnabled = false
				if err := button.Click("翻译所选文字"); err != nil {
					t.Fatal(err)
				}
				if a.query != nil {
					t.Fatal("disabled selection opened a query")
				}
				s := &settingsWindow{app: a, tab: "about"}
				about := ui.NewTester(s.view, settingsWidth, settingsHeight)
				about.SetScale(scale)
				assertBrandColors(t, about.Image())
				saveBrandRender(t, fmt.Sprintf("about-dark-%v-%gx", dark, scale), about.Image())
				for _, tab := range []string{"常规", "关于", "外观", "关于"} {
					if err := about.Click(tab); err != nil {
						t.Fatal(err)
					}
				}
				assertBrandColors(t, about.Image())
				if !about.HasText("版本 v0.1.0-test") {
					t.Fatal("about logo displaced version information")
				}
			})
		}
	}
}

func TestAboutBrandHeaderAtMinimumWidthAndLargeText(t *testing.T) {
	a := testApp()
	a.system.TextScale = 2
	a.repository = "https://github.com/example/selgo"
	s := &settingsWindow{app: a, tab: "about"}
	tt := ui.NewTester(s.view, settingsMinWidth, settingsMinHeight)
	assertBrandColors(t, tt.Image())
	for _, label := range []string{"划词查词，输入翻译。", "版本 v0.1.0-test", "MIT 开源许可证", "查看源代码"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > settingsMinWidth || r.Y+r.H > settingsMinHeight {
			t.Fatal("about brand header is clipped at minimum width", label, r)
		}
	}
	saveBrandRender(t, "about-large-text-minimum", tt.Image())
}

func TestRunRejectsInvalidBrandAssetsBeforeStartup(t *testing.T) {
	if err := run("0.1.0-test", nil, []byte("invalid SVG")); err == nil {
		t.Fatal("invalid selection logo was accepted")
	}
	if err := run("0.1.0-test", []byte("invalid SVG"), icon.SelectionLogo); err == nil {
		t.Fatal("invalid about logo was accepted")
	}
}
