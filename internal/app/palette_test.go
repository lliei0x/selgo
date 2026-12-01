package app

import (
	"image/color"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func paletteApp() *Application {
	a := polishApp()
	a.prefs.ThemeFamily = "Catppuccin"
	a.system.Accent = color.NRGBA{R: 79, G: 118, B: 153, A: 255}
	return a
}

func TestSurfacesFollowAccentAsOnePalette(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := paletteApp()
		a.systemDark = dark
		var previous []ui.Color
		tt := ui.NewTester(func(c *ui.Context) {
			theme := a.theme(c)
			current := []ui.Color{theme.Surface, theme.SurfaceHover, theme.SurfacePressed, inputSurface(c), separatorColor(c)}
			if previous != nil {
				for i := range current {
					if current[i] == previous[i] {
						t.Errorf("dark=%v surface %d retained another palette", dark, i)
					}
				}
			}
			previous = current
		}, 100, 100)
		a.prefs.ThemeFamily = "Rosé Pine"
		tt.Frame()
	}
}

func TestAccentChangeSnapsHoveredControlToCurrentPalette(t *testing.T) {
	a := paletteApp()
	a.system.ReduceMotion = false
	s := &settingsWindow{app: a, tab: "appearance"}
	var expected ui.Color
	tt := ui.NewTester(func(c *ui.Context) { s.view(c); expected = c.Theme().SurfaceHover }, 720, 600)
	control, _ := tt.Access("选择字体")
	tt.Move(control.Bounds.X+5, control.Bounds.Y+control.Bounds.H/2)
	tt.Advance(time.Second)
	a.prefs.ThemeFamily = "Rosé Pine"
	tt.Frame()
	pixel := tt.Image().RGBAAt(int(control.Bounds.X+4), int(control.Bounds.Y+control.Bounds.H/2))
	if pixel.R != expected.R || pixel.G != expected.G || pixel.B != expected.B {
		t.Fatal("hover surface kept the old accent during palette change", pixel, expected)
	}
}

func TestCardTypographyStaysCompactAndFollowsTextScale(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		a := paletteApp()
		a.system.TextScale = scale
		q := &queryWindow{app: a, mode: translate.Selection, page: previewPage()}
		tt := ui.NewTester(q.view, 500, 620)
		title, ok := tt.Find("serendipity")
		if !ok || title.H > float32(cardHeadingSize*1.5*scale)+1 {
			t.Fatal("headword no longer uses the compact scale", scale, title)
		}
		copy, _ := tt.Access("播放美式发音")
		if copy.Bounds.W != 32 || copy.Bounds.H != 32 {
			t.Fatal("compact type shrank the action target")
		}
	}
}

func TestLargeAccentGridCanReachEveryOptionWithinWindow(t *testing.T) {
	a := paletteApp()
	a.system.TextScale = 2
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, 600, 520)
	for _, color := range families {
		tt.Scroll(540, 350, 0, 10000)
		option, ok := tt.AccessByRole(ui.RoleRadio, color.name)
		if !ok {
			t.Fatal("missing accent", color.name)
		}
		tt.Scroll(540, 350, 0, -10000)
		for i := 0; i < 10; i++ {
			option, _ = tt.AccessByRole(ui.RoleRadio, color.name)
			if option.Bounds.Y >= 42 && option.Bounds.Y+option.Bounds.H <= 484 {
				break
			}
			tt.Scroll(540, 350, 0, 70)
		}
		option, _ = tt.AccessByRole(ui.RoleRadio, color.name)
		if option.Bounds.X < 200 || option.Bounds.X+option.Bounds.W > 600 || option.Bounds.Y < 42 || option.Bounds.Y+option.Bounds.H > 484 {
			t.Fatal("accent leaves viewport", color.name, option.Bounds)
		}
		clickRole(t, tt, ui.RoleRadio, color.name)
		if a.prefs.ThemeFamily != color.name {
			t.Fatal("accent is not operable", color.name)
		}
	}
}

func TestAccentGridScrollsInSmallWorkArea(t *testing.T) {
	a := paletteApp()
	a.system.TextScale = 2
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, 600, 320)
	tt.Scroll(540, 200, 0, 10000)
	tt.Scroll(540, 200, 0, -10000)
	for i := 0; i < 12; i++ {
		last, ok := tt.AccessByRole(ui.RoleRadio, "Everforest")
		if ok && last.Bounds.Y >= 42 && last.Bounds.Y+last.Bounds.H <= 284 {
			break
		}
		tt.Scroll(540, 200, 0, 60)
	}
	last, ok := tt.AccessByRole(ui.RoleRadio, "Everforest")
	if !ok || last.Bounds.Y < 42 || last.Bounds.Y+last.Bounds.H > 284 {
		t.Fatal("small work area hides the last accent", last.Bounds)
	}
	clickRole(t, tt, ui.RoleRadio, "Everforest")
	if a.prefs.ThemeFamily != "Everforest" {
		t.Fatal("last accent cannot be selected")
	}
	savePolishFrame(t, tt, "small-workarea-accent-end")
}

func TestPaletteEvidence(t *testing.T) {
	if os.Getenv("SELGO_POLISH_RENDER_DIR") == "" {
		t.Skip("opt-in visual evidence")
	}
	for _, dark := range []bool{false, true} {
		for _, family := range families {
			accent := family.name
			a := paletteApp()
			a.systemDark = dark
			a.prefs.ThemeFamily = accent
			prefix := accent
			if dark {
				prefix += "-dark"
			}
			s := &settingsWindow{app: a, tab: "appearance"}
			tt := ui.NewTester(s.view, 720, 600)
			savePolishFrame(t, tt, prefix+"-appearance")
			if accent != "Claude" {
				continue
			}
			for _, spec := range []struct{ label, name string }{{"常规", "tab-hover"}, {"选择字体", "font-hover"}, {"Rosé Pine", "accent-hover"}} {
				control, _ := tt.Access(spec.label)
				tt.Move(control.Bounds.X+5, control.Bounds.Y+control.Bounds.H/2)
				tt.Advance(time.Second)
				savePolishFrame(t, tt, prefix+"-"+spec.name)
			}
			for _, spec := range []struct{ label, name string }{{"选择字体", "font-menu"}} {
				if err := tt.Click(spec.label); err != nil {
					t.Fatal(err)
				}
				tt.Advance(time.Second)
				savePolishFrame(t, tt, prefix+"-"+spec.name)
				tt.Key(0, ui.KeyEscape)
			}
			p := previewPage()
			p.Result.Dictionary.Forms = nil
			p.Result.Dictionary.Tags = []string{"GRE", "SAT"}
			q := &queryWindow{app: a, mode: translate.Selection, page: p}
			height := measuredQueryHeight(q, 360)
			card := ui.NewTester(q.view, 360, height)
			savePolishFrame(t, card, prefix+"-card")
			row, _ := card.Access("相关词")
			card.Move(row.Bounds.X+5, row.Bounds.Y+row.Bounds.H/2)
			card.Advance(time.Second)
			savePolishFrame(t, card, prefix+"-card-hover")
			if !dark {
				tt.Key(0, ui.KeyEscape)
				font, _ := tt.Access("选择字体")
				tt.Move(font.Bounds.X+5, font.Bounds.Y+font.Bounds.H/2)
				tt.Advance(time.Second)
				tt.SetScale(1.5)
				savePolishFrame(t, tt, "system-font-hover-150dpi")
				card.SetScale(1.5)
				savePolishFrame(t, card, "system-card-hover-150dpi")
			}
		}
	}
}
