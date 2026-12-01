package app

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSettingsSidebarAlignmentAndKeyboardNavigation(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		a := testApp()
		a.system.TextScale = scale
		s := &settingsWindow{app: a, tab: "general"}
		tt := ui.NewTester(s.view, settingsMinWidth, settingsMinHeight)
		var previous ui.Rect
		for i, label := range []string{"常规", "外观", "关于"} {
			control, ok := tt.AccessByRole(ui.RoleTab, label)
			if !ok || control.Bounds.X != 12 || control.Bounds.W != 176 || control.Bounds.H < 32 {
				t.Fatal("sidebar tab does not fit", scale, label, control)
			}
			if scale == 1 && control.Bounds.H != 32 {
				t.Fatal("reference tab height changed", scale, control.Bounds)
			}
			if i > 0 && (control.Bounds.X != previous.X || control.Bounds.W != previous.W || control.Bounds.Y < previous.Y+previous.H) {
				t.Fatal("sidebar tabs do not share a left edge or overlap", control.Bounds, previous)
			}
			previous = control.Bounds
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
		}
		tt.Key(0, ui.KeyHome)
		if s.tab != "general" {
			t.Fatal("Home did not choose general")
		}
		tt.Key(0, ui.KeyDown)
		if s.tab != "appearance" {
			t.Fatal("Down did not follow the vertical navigation")
		}
		tt.Key(0, ui.KeyEnd)
		if s.tab != "about" {
			t.Fatal("End did not choose about")
		}
	}
}

func TestAboutGroupsAndBrandShareReadingAxis(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		a := testApp()
		a.system.TextScale = scale
		s := &settingsWindow{app: a, tab: "about"}
		tt := ui.NewTester(s.view, 600, 620)
		name, _ := tt.Find("selgo")
		tagline, _ := tt.Find("划词查词，输入翻译。")
		sources, _ := tt.Find("翻译来源")
		privacy, _ := tt.Find("隐私")
		if name.X != tagline.X || sources.X != privacy.X || name.X <= sources.X {
			t.Fatal("brand or group alignment", name, tagline, sources, privacy)
		}
	}
}

func TestFixedRailAndResponsiveThemeCards(t *testing.T) {
	s := &settingsWindow{app: testApp(), tab: "appearance"}
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	check := func() {
		t.Helper()
		rail, ok := tt.AccessByRole(ui.RoleGroup, "设置导航")
		if !ok || rail.Bounds.X != 0 || rail.Bounds.W != 200 {
			t.Fatal("navigation width", rail)
		}
		if _, ok := tt.AccessByRole(ui.RoleSplitter, ""); ok {
			t.Fatal("fixed boundary accepts focus")
		}
	}
	check()
	tt.Press(200, 150)
	tt.Move(260, 150)
	tt.Release(260, 150)
	check()
	for _, w := range []int{600, 780, 1120} {
		tt.SetSize(w, 532)
		check()
		first, _ := tt.Access("Claude")
		last, _ := tt.Access("Everforest")
		if first.Bounds.X < 200 || last.Bounds.X+last.Bounds.W > float32(w) || (w == 600 && first.Bounds.Y >= last.Bounds.Y) || (w == 1120 && first.Bounds.Y != last.Bounds.Y) {
			t.Fatal("theme reflow", w, first.Bounds, last.Bounds)
		}
		clickRole(t, tt, ui.RoleTab, "常规")
		check()
		clickRole(t, tt, ui.RoleTab, "外观")
		check()
	}
}

func TestAlignmentEvidence(t *testing.T) {
	if os.Getenv("SELGO_POLISH_RENDER_DIR") == "" {
		t.Skip("opt-in visual evidence")
	}
	for _, appearance := range []string{"light", "dark"} {
		for _, tab := range []string{"general", "appearance", "about"} {
			a := polishApp()
			a.prefs.Appearance = appearance
			s := &settingsWindow{app: a, tab: tab}
			tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
			tt.SetVibrancy(true)
			target, _ := tt.AccessByRole(ui.RoleTab, "常规")
			tt.Move(target.Bounds.X+4, target.Bounds.Y+target.Bounds.H/2)
			tt.Advance(time.Second)
			savePolishFrame(t, tt, appearance+"-"+tab)
			a.system.TextScale = 2
			tt.SetSize(settingsMinWidth, settingsMinHeight)
			tt.Frame()
			savePolishFrame(t, tt, appearance+"-"+tab+"-200text")
		}
	}
}
