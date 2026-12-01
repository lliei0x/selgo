package app

import (
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"selgo/internal/translate"

	"github.com/egoist/mygo/ui"
)

func TestSettingsSwitchLabelIsAnEqualClickTarget(t *testing.T) {
	a := testApp()
	s := &settingsWindow{app: a}
	on, clicks := true, 0
	disabled := false
	tt := ui.NewTester(func(c *ui.Context) {
		a.theme(c)
		s.settingsSwitch(c, &on, "划词翻译", "").Disabled(disabled).OnClick(func() { clicks++ })
	}, 600, 100)
	control, _ := tt.Access("划词翻译")
	tt.ClickAt(12, control.Bounds.Y+control.Bounds.H/2)
	if on || clicks != 1 {
		t.Fatal("clicking the visible label did not toggle once", on, clicks)
	}
	tt.Key(0, ui.KeySpace)
	if !on || clicks != 2 {
		t.Fatal("whole-row switch lost keyboard activation", on, clicks)
	}
	disabled = true
	tt.Frame()
	tt.ClickAt(12, control.Bounds.Y+control.Bounds.H/2)
	if !on || clicks != 2 {
		t.Fatal("disabled label still toggled")
	}
}

func TestShortcutExposesCurrentAndRecordingValues(t *testing.T) {
	_, s, _ := settingsFixture(t)
	tt := ui.NewTester(s.view, 720, 600)
	check := func(want string) {
		t.Helper()
		info, ok := tt.Access("更改划词快捷键")
		if !ok || info.Value != want {
			t.Fatal("screen reader cannot identify the shortcut", info.Value, want)
		}
	}
	check(platformShortcut("Alt+Z"))
	if err := tt.Click("更改划词快捷键"); err != nil {
		t.Fatal(err)
	}
	check("按下新快捷键…")
	tt.Key(0, ui.KeyEscape)
	check(platformShortcut("Alt+Z"))
}

func TestQueryReportsCompletionOnceWithoutMovingInputFocus(t *testing.T) {
	q := &queryWindow{app: testApp(), mode: translate.Input, text: "你好", lastInput: "你好", page: newPage(1, "你好")}
	tt := ui.NewTester(q.view, 380, 260)
	tt.UseScreenReader()
	q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: "Hello"}
	tt.Frame()
	if got := tt.Announcements(); !slices.Contains(got, "翻译完成") {
		t.Fatal("completion was silent", got)
	}
	if input, _ := tt.Access("要翻译的文字"); !input.Focused {
		t.Fatal("completion stole editing focus")
	}
	tt.Frame()
	if got := tt.Announcements(); len(got) != 0 {
		t.Fatal("unchanged result was announced again", got)
	}
	q.errorText = translate.ErrNetwork.Error()
	q.errorKind = "network"
	tt.Frame()
	if got := tt.Announcements(); !slices.Contains(got, q.errorText) {
		t.Fatal("failure was silent", got)
	}
}

func TestInputResultSharesTheEditorReadingEdge(t *testing.T) {
	q := &queryWindow{app: testApp(), mode: translate.Input, text: "你好", lastInput: "你好", page: newPage(1, "你好")}
	q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: "Hello"}
	tt := ui.NewTester(q.view, 380, 260)
	input, _ := tt.Access("要翻译的文字")
	result, _ := tt.Find("Hello")
	if math.Abs(float64(result.X-input.Bounds.X)) > 1 {
		t.Fatal("translation shifts away from the original reading edge", input.Bounds, result)
	}
	copy, _ := tt.Access("复制译文")
	pin, _ := tt.Access("置顶窗口")
	if copy.Bounds.X != pin.Bounds.X || copy.Bounds.Y <= pin.Bounds.Y || copy.Bounds.X < result.X+result.W {
		t.Fatal("copy left its rail", copy.Bounds, result)
	}
}

func TestPreviewKeepsActualActionColorsWithoutSideEffects(t *testing.T) {
	a := testApp()
	p := previewPage()
	preview, actions := false, 0
	view := func(c *ui.Context) {
		a.theme(c)
		ui.Column(c).Fill().Background(c.Theme().Surface).Disabled(preview).DimDisabled(false).Children(func() {
			testCard(c, p, cardActions{Audio: func(string, string) { actions++ }}, func() { actions++ })
		})
	}
	live := ui.NewTester(view, 360, 320)
	preview = true
	sample := ui.NewTester(view, 360, 320)
	aImage, bImage := live.Image(), sample.Image()
	for _, label := range []string{"复制全部释义", "播放美式发音"} {
		info, ok := sample.Access(label)
		if !ok || !info.Disabled {
			t.Fatal("preview exposes an active action", label)
		}
		for y := int(info.Bounds.Y); y < int(info.Bounds.Y+info.Bounds.H); y++ {
			for x := int(info.Bounds.X); x < int(info.Bounds.X+info.Bounds.W); x++ {
				if aImage.RGBAAt(x, y) != bImage.RGBAAt(x, y) {
					t.Fatalf("preview changes %s colors at %d,%d", label, x, y)
				}
			}
		}
		_ = sample.Click(label)
	}
	if actions != 0 {
		t.Fatal("preview invoked a business action")
	}
}

func TestPhoneticsReadIndependentlyOfAvailableAudio(t *testing.T) {
	a := testApp()
	p := previewPage()
	p.Result.Dictionary.USAudio = ""
	plays := 0
	actions := cardActions{Audio: func(voice, url string) {
		if voice != "美式" || url != "american" {
			t.Fatal("unexpected pronunciation", voice, url)
		}
		plays++
	}}
	tt := ui.NewTester(func(c *ui.Context) {
		a.theme(c)
		ui.Column(c).Fill().Children(func() { testCard(c, p, actions, nil) })
	}, 360, 300)
	if !tt.HasText("/"+p.Result.Dictionary.US+"/") || !tt.HasText("名词") {
		t.Fatal("unexpected phonetic or missing part of speech")
	}
	for _, label := range []string{"播放英式发音", "播放美式发音"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, label); ok {
			t.Fatal("unavailable pronunciation promises playback", label)
		}
	}
	p.Result.Dictionary.USAudio = "american"
	tt.Frame()
	if err := tt.Click("播放美式发音"); err != nil {
		t.Fatal(err)
	}
	if plays != 1 {
		t.Fatal("available American voice did not play once", plays)
	}
}

func TestLargeTextEnlargesCopyGlyphWithoutMovingItsTarget(t *testing.T) {
	widths := []int{}
	for _, scale := range []float64{1, 2} {
		a := testApp()
		a.system.TextScale = scale
		tt := ui.NewTester(func(c *ui.Context) {
			a.theme(c)
			queryIcon(c, "复制", popupCopy, 14, true, func() {})
		}, 60, 60)
		control, _ := tt.Access("复制")
		if control.Bounds.W != 32 || control.Bounds.H != 32 {
			t.Fatal("text scaling moved the copy target", control.Bounds)
		}
		im := tt.Image()
		left, right := 32, -1
		for y := int(control.Bounds.Y) + 6; y < int(control.Bounds.Y+control.Bounds.H)-6; y++ {
			for x := int(control.Bounds.X) + 6; x < int(control.Bounds.X+control.Bounds.W)-6; x++ {
				pixel := im.RGBAAt(x, y)
				if contrastRatio(ui.RGB(pixel.R, pixel.G, pixel.B), familyNamed(a.prefs.ThemeFamily).light.theme.Selection) > 2.2 {
					left, right = min(left, x), max(right, x)
				}
			}
		}
		widths = append(widths, right-left+1)
	}
	if widths[0] <= 0 || float64(widths[1])/float64(widths[0]) < 1.3 {
		t.Fatal("large text still has a tiny copy glyph", widths)
	}
}

func TestAccentChoicesKeepAppearanceControlsStationary(t *testing.T) {
	s := &settingsWindow{app: testApp(), tab: "appearance"}
	tt := ui.NewTester(s.view, 720, 600)
	before, _ := tt.Access("选择字体")
	for _, color := range families {
		clickRole(t, tt, ui.RoleRadio, color.name)
		after, _ := tt.Access("选择字体")
		if before.Bounds != after.Bounds {
			t.Fatal("selecting an accent moved the font control", before.Bounds, after.Bounds)
		}
	}
}

func TestFinishSupplementalEvidence(t *testing.T) {
	if os.Getenv("SELGO_POLISH_RENDER_DIR") == "" {
		t.Skip("opt-in visual evidence")
	}
	a := polishApp()
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, 720, 600)
	savePolishFrame(t, tt, "input-preview")
	a.system.TextScale = 2
	tt.SetSize(600, 520)
	tt.Frame()
	tt.Scroll(570, 410, 0, 10000)
	savePolishFrame(t, tt, "input-preview-200")

	a, s, _ = settingsFixture(t)
	a.system.ReduceMotion = false
	tt = ui.NewTester(s.view, 720, 600)
	control, _ := tt.Access("划词翻译")
	tt.ClickAt(control.Bounds.X+12, control.Bounds.Y+control.Bounds.H/2)
	for i, delta := range []time.Duration{0, 45 * time.Millisecond, 45 * time.Millisecond, 90 * time.Millisecond} {
		tt.Advance(delta)
		savePolishFrame(t, tt, []string{"switch-0", "switch-45", "switch-90", "switch-180"}[i])
	}
	if tt.FramePending() {
		t.Fatal("switch animation failed to settle")
	}
}
