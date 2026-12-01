package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAppearanceChoicesReportSelectionAndAcceptKeyboard(t *testing.T) {
	a := testApp()
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	if info, ok := tt.AccessByRole(ui.RoleRadio, "Claude"); !ok || !info.Focusable || !info.Checked {
		t.Fatal("accent grid does not expose selection", info)
	}
	clickRole(t, tt, ui.RoleRadio, "Claude")
	tt.Key(0, ui.KeyEnd)
	if a.prefs.ThemeFamily != "Everforest" {
		t.Fatal("accent keyboard selection did not reach the last choice")
	}
	if info, ok := tt.AccessByRole(ui.RoleRadio, "Everforest"); !ok || !info.Checked || !info.Focused {
		t.Fatal("accent selection lost focus", info)
	}
	if err := tt.Click("选择字体"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("搜索字体") {
		t.Fatal("opening the font list did not focus search")
	}
	tt.Key(0, ui.KeyTab)
	if info, ok := tt.AccessByRole(ui.RoleRadio, "系统默认"); !ok || !info.Focused || !info.Checked {
		t.Fatal("system font is not reachable from search with Tab", info)
	}
	tt.Key(0, ui.KeyTab)
	if info, ok := tt.AccessByRole(ui.RoleRadio, "Example Sans"); !ok || !info.Focused || info.Checked {
		t.Fatal("font choice is not reachable from search with Tab", info)
	}
	tt.Key(0, ui.KeyEnter)
	if a.prefs.Font != "Example Sans" || s.showFonts || !tt.Focused("选择字体") {
		t.Fatal("font choice did not return focus to its opener")
	}
	if err := tt.Click("选择字体"); err != nil {
		t.Fatal(err)
	}
	if info, ok := tt.AccessByRole(ui.RoleRadio, "Example Sans"); !ok || !info.Checked {
		t.Fatal("selected font has no radio state", info)
	}
	tt.Key(0, ui.KeyEscape)
	if s.showFonts || !tt.Focused("选择字体") {
		t.Fatal("Escape did not close the font popup and restore focus")
	}
}

func TestOpenFontListRespectsEverySettingsLock(t *testing.T) {
	for _, lock := range []string{"configuration", "feature", "shortcut"} {
		t.Run(lock, func(t *testing.T) {
			a := testApp()
			s := &settingsWindow{app: a, tab: "appearance", showFonts: true}
			switch lock {
			case "configuration":
				a.configBlocked = true
			case "feature":
				a.featuresApplying = true
			case "shortcut":
				a.settingsApplying = true
			}
			tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
			for _, name := range []string{"搜索字体", "Example Sans", "系统默认", "Claude", "Catppuccin", "Rosé Pine", "选择字体", "大", "正常", "小"} {
				if info, ok := tt.Access(name); !ok || !info.Disabled {
					t.Fatal("appearance control bypassed settings lock", name, info)
				}
			}
			_ = tt.Click("Example Sans")
			if a.prefs.Font != "" || a.prefs.ThemeFamily != "Claude" || !s.showFonts {
				t.Fatal("locked appearance control changed preferences")
			}
		})
	}
}

func TestFontSizeSelectionReflowsOpenViews(t *testing.T) {
	a := testApp()
	a.system.TextScale = 1.5
	s := &settingsWindow{app: a, tab: "appearance", search: "字号"}
	var settingsSize, querySize float32
	tt := ui.NewTester(func(c *ui.Context) { s.view(c); settingsSize = c.Theme().FontSize }, settingsWidth, settingsHeight)
	q := designQuery(a, "word", "result")
	card := ui.NewTester(func(c *ui.Context) { q.view(c); querySize = c.Theme().FontSize }, 320, 250)
	check := func(label, value string, scale float32) {
		t.Helper()
		card.Frame()
		r, ok := tt.AccessByRole(ui.RoleRadio, label)
		want := float32(baseFontSize) * float32(a.system.TextScale) * scale
		if !ok || !r.Checked || a.prefs.FontSize != value || math.Abs(float64(settingsSize-want)) > 0.001 || math.Abs(float64(querySize-want)) > 0.001 {
			t.Fatalf("%s selection=%v pref=%s settings=%g query=%g expected=%g", label, r.Checked, a.prefs.FontSize, settingsSize, querySize, want)
		}
	}
	check("正常", "normal", 1)
	clickRole(t, tt, ui.RoleRadio, "大")
	check("大", "large", 1.2)
	tt.Key(0, ui.KeyEnd)
	check("小", "small", 0.9)
	s.app.configBlocked = true
	tt.Frame()
	_ = tt.Click("大")
	check("小", "small", 0.9)
}

func TestLargeFontSizeOnSmallSettingsWindow(t *testing.T) {
	a := testApp()
	a.system.TextScale = 2
	a.prefs.FontSize = "large"
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, settingsMinWidth, settingsMinHeight)
	tt.Scroll(470, 320, 0, 10000)
	for _, label := range []string{"大", "正常", "小"} {
		r, ok := tt.AccessByRole(ui.RoleRadio, label)
		if !ok || r.Bounds.X < settingsRailWidth || r.Bounds.X+r.Bounds.W > settingsMinWidth || r.Bounds.Y < 0 || r.Bounds.Y+r.Bounds.H > settingsMinHeight {
			t.Fatalf("%s not reachable at system 200%% and large size: %+v", label, r.Bounds)
		}
	}
	savePolishFrame(t, tt, "appearance-zoomed")
	clickRole(t, tt, ui.RoleRadio, "小")
	if a.prefs.FontSize != "small" {
		t.Fatal("size control cannot reduce text at the smallest supported window")
	}
}

func TestFontSearchIgnoresSurroundingWhitespace(t *testing.T) {
	a := testApp()
	a.fontNames = []string{"Example Sans", "Another Font"}
	s := &settingsWindow{app: a, tab: "appearance", showFonts: true, fontSearch: "   "}
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	if !tt.HasText("Example Sans") || !tt.HasText("Another Font") || tt.HasText("没有找到此字体") {
		t.Fatal("whitespace search hid installed fonts")
	}
	s.fontSearch = "  eXaMpLe  "
	tt.Frame()
	if !tt.HasText("Example Sans") || tt.HasText("Another Font") || tt.HasText("没有找到此字体") {
		t.Fatal("surrounding whitespace or case changed the search result")
	}
	s.fontSearch = "  默认  "
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleRadio, "系统默认"); !ok || tt.HasText("没有找到此字体") {
		t.Fatal("case-insensitive search hid the default Inter option")
	}
}

func TestSearchSettingsFindsLiveRowsAndRestoresPage(t *testing.T) {
	a, s, _ := settingsFixture(t)
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	tt.Key(ui.Cmd, ui.KeyF)
	if !tt.Focused("搜索设置") {
		t.Fatal("search shortcut did not focus the field")
	}
	tt.Type("claude")
	if _, ok := tt.AccessByRole(ui.RoleRadio, "Claude"); !ok || !tt.HasText("搜索结果") {
		t.Fatal("missing theme match", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleSwitch, "输入翻译"); ok {
		t.Fatal("unrelated row in results")
	}
	clickRole(t, tt, ui.RoleRadio, "Claude")
	if a.prefs.ThemeFamily != "Claude" {
		t.Fatal("search returned inactive settings")
	}
	clickRole(t, tt, ui.RoleTab, "常规")
	if s.search != "" || !tt.HasText("划词翻译") {
		t.Fatal("same-page tab did not exit search")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("不存在的项目")
	if !tt.HasText("没有找到匹配的设置") {
		t.Fatal("empty search state")
	}
	tt.Key(0, ui.KeyEscape)
	if s.search != "" || !tt.HasText("输入翻译") {
		t.Fatal("Escape did not restore the page")
	}
}
