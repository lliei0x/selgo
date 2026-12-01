package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func polishApp() *Application {
	a := testApp()
	for _, family := range ui.FontFamilies() {
		a.fontSet[family.Name] = true
	}
	return a
}

func savePolishFrame(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("SELGO_POLISH_RENDER_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestPolishEvidence(t *testing.T) {
	if os.Getenv("SELGO_POLISH_RENDER_DIR") == "" {
		t.Skip("opt-in visual evidence")
	}
	for _, tab := range []string{"general", "appearance", "about"} {
		a := polishApp()
		s := &settingsWindow{app: a, tab: tab}
		tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
		tt.SetVibrancy(true)
		savePolishFrame(t, tt, "settings-"+tab)
		if tab == "appearance" {
			if err := tt.Click(a.prefs.ThemeFamily); err != nil {
				t.Fatal(err)
			}
			savePolishFrame(t, tt, "accent-menu")
			tt.Key(0, ui.KeyEscape)
			a.prefs.Appearance = "dark"
			tt.Frame()
			savePolishFrame(t, tt, "appearance-dark")
		}
		if tab == "general" {
			if err := tt.Click("更改划词快捷键"); err != nil {
				t.Fatal(err)
			}
			savePolishFrame(t, tt, "shortcut-recording")
			tt.Key(ui.Ctrl, ui.KeyC)
			savePolishFrame(t, tt, "shortcut-error")
			tt.Key(0, ui.KeyEscape)
		}
		a.system.TextScale = 2
		tt.SetSize(600, 520)
		tt.Frame()
		savePolishFrame(t, tt, tab+"-200")
		tt.Scroll(580, 400, 0, 10000)
		savePolishFrame(t, tt, tab+"-200-bottom")
	}
	for _, spec := range []struct {
		name, kind string
		width      int
		scale      float64
	}{
		{"word", "word", 360, 1}, {"word-wide", "word", 500, 1}, {"word-dark", "word", 360, 1},
		{"word-200", "word", 500, 2}, {"details-200", "word", 340, 2}, {"meanings", "meanings", 360, 1},
		{"sentence", "sentence", 380, 1}, {"input", "input", 380, 1}, {"input-empty", "input", 380, 1},
		{"input-200", "input", 520, 2}, {"input-error", "input", 380, 1}, {"selection-error", "word", 360, 1},
	} {
		a := polishApp()
		a.system.TextScale = spec.scale
		if spec.name == "word-dark" {
			a.prefs.Appearance = "dark"
		}
		q := &queryWindow{app: a, mode: translate.Selection, page: settingsPreviewPage(spec.kind)}
		if spec.kind == "input" {
			q.mode = translate.Input
			q.text = "请把会议改到周五上午。"
			q.lastInput = q.text
			q.page = newPage(1, q.text)
			q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: "Please reschedule the meeting for Friday morning."}
			if spec.name == "input-empty" {
				q.text = ""
				q.lastInput = ""
				q.page = newPage(1, "")
			}
			if spec.name == "input-error" {
				q.errorText = translate.ErrNetwork.Error()
				q.errorKind = "network"
			}
		}
		if spec.name == "selection-error" {
			q.page = newPage(1, "")
			q.errorKind = "selection"
			q.errorText = "无法读取这个应用中选中的文字。"
		}
		height := measuredQueryHeight(q, spec.width)
		height = min(height, 620)
		tt := ui.NewTester(q.view, spec.width, height)
		tt.SetVibrancy(true)
		savePolishFrame(t, tt, spec.name)
		if spec.name == "meanings" {
			tt.SetScale(1.5)
			savePolishFrame(t, tt, "meanings-150dpi")
		}
		if spec.name == "details-200" {
			tt.Scroll(320, float32(height-30), 0, 10000)
			savePolishFrame(t, tt, "details-200-bottom")
		}
		if spec.name == "word" {
			q.copyWith(func(string) error { return nil })
			tt.Frame()
			savePolishFrame(t, tt, "copied")
		}
	}
}

func TestTransparencyChangePreservesInputComposition(t *testing.T) {
	a := testApp()
	q := &queryWindow{app: a, mode: translate.Input, page: newPage(1, ""), session: translate.NewSession(journeyTranslator{})}
	defer q.dispose()
	tt := ui.NewTester(q.view, 380, 240)
	tt.Compose("候选文字", 2)
	tt.SetVibrancy(true)
	before := q.text
	for _, opaque := range []bool{true, false, true} {
		tt.SetPreferences(ui.Preferences{ReduceTransparency: opaque, TextScale: 1, ReduceMotion: true})
		input, ok := tt.Access("要翻译的文字")
		if !ok || !input.Focused || !q.composing || q.text != before {
			t.Fatal("material change lost composition", input, q.text)
		}
	}
}

func TestSettingsAndQuerySurfacesStayOpaque(t *testing.T) {
	a := testApp()
	s := &settingsWindow{app: a, tab: "general"}
	q := &queryWindow{app: a, mode: translate.Selection, page: previewPage()}
	for _, tc := range []struct {
		name         string
		view         func(*ui.Context)
		x, y         int
		bodyX, bodyY int
	}{
		{"settings", s.view, 12, 220, 400, 220},
		{"dictionary", q.view, 230, 6, 10, 200},
		{"input", (&queryWindow{app: a, mode: translate.Input, page: newPage(1, "")}).view, 230, 6, 10, 68},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := ui.NewTester(tc.view, 600, 240)
			alpha := func(x, y int) uint8 { return tt.Image().RGBAAt(x, y).A }
			if alpha(tc.x, tc.y) != 255 {
				t.Fatal("fallback exposed the desktop without a native material")
			}
			tt.SetVibrancy(true)
			if chrome, body := alpha(tc.x, tc.y), alpha(tc.bodyX, tc.bodyY); chrome != 255 || body != 255 {
				t.Fatal("solid window must stay opaque even if the OS supplies a backdrop", chrome, body)
			}
			for _, pref := range []ui.Preferences{{ReduceTransparency: true}, {HighContrast: true}} {
				tt.SetPreferences(pref)
				if alpha(tc.x, tc.y) != 255 {
					t.Fatal("opaque preference left the chrome translucent", pref)
				}
			}
		})
	}
}

func TestSettingsTabsKeepKeyboardSelection(t *testing.T) {
	a := testApp()
	a.system.ReduceMotion = false
	s := &settingsWindow{app: a, tab: "general"}
	tt := ui.NewTester(s.view, 720, 600)
	clickRole(t, tt, ui.RoleTab, "常规")
	for _, tc := range []struct {
		key  ui.Key
		want string
	}{{ui.KeyRight, "appearance"}, {ui.KeyEnd, "about"}, {ui.KeyHome, "general"}} {
		tt.Key(0, tc.key)
		if s.tab != tc.want {
			t.Fatal("tab keyboard navigation lost", s.tab)
		}
	}
}

func TestAppearanceSwitchKeepsControlsReadableDuringTransition(t *testing.T) {
	a := testApp()
	a.system.ReduceMotion = false
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, 720, 600)
	for _, mode := range []string{"dark", "light", "dark"} {
		a.prefs.Appearance = mode
		tt.Frame()
		for _, elapsed := range []time.Duration{0, 30 * time.Millisecond, 90 * time.Millisecond} {
			tt.Advance(elapsed)
			im := tt.Image()
			for _, label := range []string{"选择字体", "Rosé Pine"} {
				control, ok := tt.Access(label)
				if !ok {
					t.Fatal("missing appearance control", label)
				}
				x, y := int(control.Bounds.X+3), int(control.Bounds.Y+control.Bounds.H/2)
				r, g, b, _ := im.At(x, y).RGBA()
				background := ui.RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))
				ink := ui.Hex("#5D594F")
				if mode == "dark" {
					ink = ui.Hex("#CBC6BA")
				}
				if ratio := contrastRatio(ink, background); ratio < 4.5 {
					t.Fatalf("%s %s after %v: contrast %.2f against painted %v", mode, label, elapsed, ratio, background)
				}
			}
		}
	}
}

func TestLargeMeaningKeepsClausesAndCopySource(t *testing.T) {
	a := testApp()
	a.system.TextScale = 2
	page := previewPage()
	original := page.Result.CopyText()
	q := &queryWindow{app: a, mode: translate.Selection, page: page}
	tt := ui.NewTester(q.view, 500, 620)
	if !tt.HasText("意外发现美好事物的运气；\n机缘巧合") {
		t.Fatal("large definition did not break at its clause boundary", tt.Texts())
	}
	if page.Result.CopyText() != original {
		t.Fatal("reading layout modified the copied response")
	}
	a.system.TextScale = 1
	tt.Frame()
	if !tt.HasText(strings.ReplaceAll("意外发现美好事物的运气；\n机缘巧合", "\n", "")) {
		t.Fatal("normal text size no longer uses continuous reading")
	}
}

func BenchmarkSettingsPaint(b *testing.B) {
	a := testApp()
	s := &settingsWindow{app: a, tab: "general"}
	tt := ui.NewTesterWith(s.view, 720, 600, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	b.ReportAllocs()
	for b.Loop() {
		tt.Frame()
	}
}
