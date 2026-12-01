package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestThemeCardSelectionStaysInSettings(t *testing.T) {
	a := testApp()
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	for _, color := range families {
		option, ok := tt.AccessByRole(ui.RoleRadio, color.name)
		if !ok || option.Disabled || option.Bounds.X < 148 || option.Bounds.X+option.Bounds.W > settingsWidth || option.Bounds.Y+option.Bounds.H > settingsHeight {
			t.Fatal("accent card is not reachable", color.name, option)
		}
		clickRole(t, tt, ui.RoleRadio, color.name)
		option, _ = tt.AccessByRole(ui.RoleRadio, color.name)
		if a.prefs.ThemeFamily != color.name || !option.Checked || a.query != nil {
			t.Fatal("accent selection did not stay in settings", color.name, option)
		}
	}
}

func TestAboutRepositoryActionRequiresURL(t *testing.T) {
	a := testApp()
	s := &settingsWindow{app: a, tab: "about"}
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	if _, ok := tt.AccessByRole(ui.RoleButton, "查看源代码"); ok {
		t.Fatal("unpublished repository exposes an unusable action")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("查看源代码")
	if !tt.HasText("没有找到匹配的设置") {
		t.Fatal("search matched an unavailable repository action")
	}
	a.repository = "https://github.com/example/selgo"
	tt.Frame()
	if github, ok := tt.AccessByRole(ui.RoleButton, "查看源代码"); !ok || github.Disabled {
		t.Fatal("published repository link remains disabled")
	}
}

func TestSettingsCustomTitleBarKeepsNavigationClear(t *testing.T) {
	s := &settingsWindow{app: testApp(), tab: "general"}
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	tt.SetTitleBar(ui.TitleBar{Height: 40, Left: 80})
	nav, ok := tt.AccessByRole(ui.RoleTab, "常规")
	if !ok || nav.Bounds.Y < 40 || nav.Bounds.Y > 80 {
		t.Fatal("custom title bar overlaps navigation", nav.Bounds)
	}
	tt.SetTitleBar(ui.TitleBar{Height: 40, Right: 138})
	nav, ok = tt.AccessByRole(ui.RoleTab, "常规")
	if !ok || nav.Bounds.Y < 40 || nav.Bounds.Y > 80 {
		t.Fatal("system title metrics displaced the custom title bar", nav.Bounds)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "关闭设置"); !ok {
		t.Fatal("custom title bar has no close action")
	}
	for _, label := range []string{"最小化", "最大化"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, label); ok {
			t.Fatal("custom title bar retained a system action", label)
		}
	}
}

func TestSettingsWindowAllowsEdgeResizeWithCloseOnlyTitleBar(t *testing.T) {
	options := settingsWindowOptions()
	if options.Width != settingsWidth || options.Height != settingsHeight || options.DisableResize || !options.DisableMinimize || !options.DisableMaximize {
		t.Fatal("settings window resize or title bar options changed", options)
	}
	if options.TitleBarStyle != mygo.TitleBarHidden || !options.HideWindowButtons || options.DisableClose {
		t.Fatal("settings window does not use the close-only custom title bar", options)
	}
}

func TestSettingsFontDropdownRetainsCompleteNames(t *testing.T) {
	a := testApp()
	a.fontNames = make([]string, 120)
	for i := range a.fontNames {
		a.fontNames[i] = fmt.Sprintf("Installed Font %03d", i)
	}
	longName := "Installed Font 119 " + strings.Repeat("Extended Family ", 5)
	a.fontNames[119] = longName
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	if err := tt.Click("选择字体"); err != nil {
		t.Fatal(err)
	}
	s.fontSearch = "  119  "
	tt.Frame()
	if err := tt.Click(longName); err != nil {
		t.Fatal(err)
	}
	if a.prefs.Font != longName {
		t.Fatal("font search omitted an installed font or truncated its value")
	}
	r, ok := tt.Find(longName)
	if !ok || r.X < 0 || r.X+r.W > settingsWidth || r.H <= 30 {
		t.Fatal("long current font name was clipped instead of wrapping", r)
	}
}

func TestRenderDefaultAppearance(t *testing.T) {
	for _, sample := range []struct {
		name, font string
		dark       bool
	}{
		{"appearance", "", false},
		{"appearance-dark", "", true},
		{"appearance-font", "Consolas", false},
		{"appearance-font-dark", "Consolas", true},
	} {
		t.Run(sample.name, func(t *testing.T) {
			application := polishApp()
			application.systemDark = sample.dark
			if sample.font != "" && !application.fontSet[sample.font] {
				t.Skip("comparison font is unavailable")
			}
			application.prefs.Font = sample.font
			settings := &settingsWindow{app: application, tab: "appearance"}
			tester := ui.NewTester(settings.view, settingsWidth, settingsHeight)
			tester.SetScale(1.5)
			selected, ok := tester.AccessByRole(ui.RoleRadio, "Claude")
			if !ok || !selected.Checked || application.prefs.Appearance != "system" {
				t.Fatal("appearance sample does not use the default theme", application.prefs)
			}
			savePolishFrame(t, tester, "default-"+sample.name)
		})
	}
}

func TestRenderSettingsDesign(t *testing.T) {
	dir := os.Getenv("SELGO_RENDER_DIR")
	for _, state := range []struct {
		name, tab, popup string
		width, height    int
		scale            float64
	}{
		{"settings-general", "general", "", settingsWidth, settingsHeight, 1},
		{"settings-appearance", "appearance", "", settingsWidth, settingsHeight, 1},
		{"settings-about", "about", "", settingsWidth, settingsHeight, 1},
		{"settings-accent-grid", "appearance", "", settingsWidth, settingsHeight, 1},
		{"settings-font-menu", "appearance", "选择字体", settingsWidth, settingsHeight, 1},
		{"settings-minimum", "general", "", settingsMinWidth, settingsMinHeight, 1},
		{"appearance-minimum", "appearance", "", settingsMinWidth, settingsMinHeight, 1},
		{"about-minimum", "about", "", settingsMinWidth, settingsMinHeight, 1},
		{"settings-large-text", "appearance", "", settingsMinWidth, settingsMinHeight, 2},
	} {
		t.Run(state.name, func(t *testing.T) {
			a := testApp()
			a.system.TextScale = state.scale
			a.login.read = func() bool { return false }
			s := &settingsWindow{app: a, tab: state.tab}
			tt := ui.NewTester(s.view, state.width, state.height)
			if state.popup != "" {
				if err := tt.Click(state.popup); err != nil {
					t.Fatal(err)
				}
			}
			if len(tt.Texts()) == 0 {
				t.Fatal("empty settings view")
			}
			if dir == "" {
				return
			}
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(dir, state.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		})
	}
}
