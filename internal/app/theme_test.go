package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"selgo/internal/config"
)

func colorContrast(a, b ui.Color) float64 {
	luminance := func(c ui.Color) float64 {
		channel := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
	}
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func TestAllThemePalettesMeetContrastTargets(t *testing.T) {
	count := 0
	for _, f := range families {
		for _, v := range append([]themeVersion{f.light}, f.dark...) {
			count++
			tm := v.theme
			for _, surface := range []ui.Theme{v.theme, v.query} {
				bar := surface.ScrollbarStyle
				if bar.Active != surface.Accent || bar.Thumb == bar.Hover || bar.Hover == bar.Active {
					t.Errorf("%s %s scrollbar states do not follow the theme", f.name, v.name)
				}
				for _, ink := range []ui.Color{bar.Thumb, bar.Hover, bar.Active} {
					if colorContrast(ink, surface.Surface) < 3 || colorContrast(ink, surface.Background) < 3 {
						t.Errorf("%s %s unreadable scrollbar %v", f.name, v.name, ink)
					}
				}
			}
			for _, bg := range []ui.Color{tm.Surface, tm.Background, tm.Selection} {
				for _, ink := range []ui.Color{tm.Text, tm.TextMuted, tm.Accent, tm.Success, tm.Danger} {
					if ratio := colorContrast(ink, bg); ratio < 4.5 {
						t.Errorf("%s %s text %v on %v: %.2f", f.name, v.name, ink, bg, ratio)
					}
				}
				for _, edge := range []ui.Color{tm.Border, tm.Focus} {
					if colorContrast(edge, bg) < 3 {
						t.Errorf("%s %s edge %v on %v", f.name, v.name, edge, bg)
					}
				}
			}
		}
	}
	if count != 15 {
		t.Fatalf("got %d palettes", count)
	}
}

func TestDefaultThemeFollowsSystemAppearance(t *testing.T) {
	application := testApp()
	if application.prefs.ThemeFamily != "Claude" || application.prefs.Appearance != "system" {
		t.Fatal("unexpected default appearance", application.prefs)
	}
	for _, dark := range []bool{false, true} {
		application.systemDark = dark
		expectedSurface := ui.Hex("#faf9f5")
		if dark {
			expectedSurface = ui.Hex("#262624")
		}
		ui.NewTester(func(context *ui.Context) {
			settingsTheme := *application.theme(context)
			application.queryTheme(context)
			queryTheme := context.Theme()
			if settingsTheme.Dark != dark || queryTheme.Dark != dark || settingsTheme.Surface != expectedSurface || queryTheme.Surface != expectedSurface {
				t.Fatal("default theme did not follow system appearance", dark, settingsTheme.Surface, queryTheme.Surface)
			}
		}, 200, 100)
	}
}

func TestThemeTypographyAndExplicitFont(t *testing.T) {
	a := testApp()
	a.system.TextScale = 2
	a.prefs.Font = "Example Sans"
	ui.NewTester(func(c *ui.Context) {
		theme := a.theme(c)
		if theme.Font != "Example Sans" || theme.FontSize != 28 {
			t.Fatal("font preference or system text size lost", theme.Font, theme.FontSize)
		}
		for _, size := range []float32{11, 12, 13, 15, 17, 19} {
			if got := textSize(c, size); got != size*2 {
				t.Errorf("text size %v scaled to %v", size, got)
			}
		}
	}, 200, 100)
}

func TestChatGPTUsesClientBlueRoles(t *testing.T) {
	a := testApp()
	a.prefs.ThemeFamily = "ChatGPT"
	for _, dark := range []bool{false, true} {
		a.systemDark = dark
		wantInk := ui.Hex("#0169cc")
		wantMark := ui.Hex("#ffffff")
		if dark {
			wantInk = ui.Hex("#339cff")
			wantMark = ui.Hex("#000000")
		}
		ui.NewTester(func(c *ui.Context) {
			tm := a.theme(c)
			fill, onFill := a.solidAccent(c)

			if fill != ui.Hex("#3a83f7") || onFill != wantMark || tm.Accent != wantInk ||
				colorContrast(fill, onFill) < 3 || colorContrast(tm.Surface, tm.Accent) < 4.5 {
				t.Fatal("client accent roles", dark, fill, onFill, tm.Accent)
			}
			a.queryTheme(c)
			if c.Theme().Accent != wantInk || actionInk(c) != wantInk {
				t.Fatal("popup text accent", dark, c.Theme().Accent, actionInk(c))
			}
		}, 320, 180)
	}
}

func TestThemeHighContrastKeepsPlatformColors(t *testing.T) {
	a := testApp()
	a.prefs.ThemeFamily = "Everforest"
	var expected, got ui.Theme
	var ink, fill, edge, input, separator ui.Color
	tt := ui.NewTester(func(c *ui.Context) {
		expected = *c.Theme()
		got = *a.theme(c)
		ink, fill = accentInk(c), accentSurface(c)
		edge, input = controlBorder(c), inputSurface(c)
		separator = separatorColor(c)
	}, 200, 100)
	tt.SetPreferences(ui.Preferences{HighContrast: true, TextScale: 2, Accent: ui.RGB(210, 140, 40)})
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		for _, size := range []string{"normal", "large", "small"} {
			a.prefs.FontSize = size
			tt.Frame()
			want := expected
			want.FontSize *= a.prefs.FontScale()
			if got != want {
				t.Fatalf("high contrast theme or chosen size lost: got %+v, expected %+v", got, want)
			}
		}
		if ink != expected.Text || fill != expected.Surface || edge != expected.Border || input != expected.Surface || separator != expected.Border {
			t.Fatal("custom helper colors leaked into high contrast mode")
		}
	}
}
func TestThemeReadableTextAndFocus(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, accent := range families {
			a := testApp()
			a.systemDark = dark
			a.prefs.ThemeFamily = accent.name
			var theme *ui.Theme
			ui.NewTester(func(c *ui.Context) { theme = a.theme(c); ui.Text(c, "contrast") }, 200, 100)
			for _, pair := range []struct {
				name   string
				fg, bg ui.Color
				min    float64
			}{
				{"text", theme.Text, theme.Background, 4.5}, {"secondary", theme.TextMuted, theme.Background, 4.5},
				{"secondary on surface", theme.TextMuted, theme.Surface, 4.5}, {"primary", theme.AccentText, theme.Accent, 4.5},
				{"hover", theme.AccentText, theme.AccentHover, 4.5}, {"pressed", theme.AccentText, theme.AccentPressed, 4.5},
				{"focus", theme.Focus, theme.Background, 3}, {"selected text", theme.Text, theme.Selection, 4.5},
			} {
				if ratio := colorContrast(pair.fg, pair.bg); ratio < pair.min {
					t.Errorf("%s dark=%v %s: %.2f < %.1f", accent.name, dark, pair.name, ratio, pair.min)
				}
			}
		}
	}
}

func TestThemeVersionSelectionKeepsEachFamilyAndMode(t *testing.T) {
	a := testApp()
	a.prefs.ThemeFamily = "Catppuccin"
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	choose := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := tt.Access("选择主题版本"); ok || !tt.HasText("Latte") {
		t.Fatal("single version must be a static value")
	}
	choose("深色")
	choose("选择主题版本")
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	if a.prefs.CatppuccinDark != "Macchiato" {
		t.Fatal("keyboard version selection", a.prefs)
	}
	choose("Rosé Pine")
	choose("选择主题版本")
	choose("Moon")
	choose("浅色")
	if !tt.HasText("Dawn") {
		t.Fatal("light family variant")
	}
	choose("深色")
	if !tt.HasText("Moon") {
		t.Fatal("lost Rosé Pine dark version")
	}
	choose("Catppuccin")
	if !tt.HasText("Macchiato") {
		t.Fatal("lost Catppuccin dark version")
	}
	choose("跟随系统")
	a.systemDark = true
	tt.Frame()
	if !tt.HasText("Macchiato") {
		t.Fatal("system dark bypassed saved version")
	}
	a.systemDark = false
	tt.Frame()
	if !tt.HasText("Latte") {
		t.Fatal("system light bypassed family")
	}
}

func TestUnknownThemeUsesFallbackPalette(t *testing.T) {
	for _, name := range []string{"", "unknown"} {
		if familyNamed(name).name != config.Defaults().ThemeFamily {
			t.Fatal("unknown theme did not fall back to Claude", name)
		}
	}
}

func TestCardPartOfSpeechUsesReadingCaption(t *testing.T) {
	a := testApp()
	for _, f := range families {
		a.prefs.ThemeFamily = f.name
		for _, dark := range []bool{false, true} {
			a.systemDark = dark
			q := designQuery(a, "word", "result")
			tt := ui.NewTester(q.view, 320, 160)
			pos, ok := tt.Find("名词")
			meaning, _ := tt.Find(q.page.Result.Dictionary.Groups[0].Meanings[0])
			if !ok || pos.X >= meaning.X || pos.Y+pos.H < meaning.Y || pos.H >= meaning.H {
				t.Fatal(f.name, dark, pos, meaning)
			}
		}
	}
}
