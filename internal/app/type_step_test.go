package app

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSidebarHoverComesFromCurrentSidebar(t *testing.T) {
	a := testApp()
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, 780, 640)
	tab, _ := tt.AccessByRole(ui.RoleTab, "常规")
	x, y := int(tab.Bounds.X+6), int(tab.Bounds.Y+tab.Bounds.H/2)
	tt.Move(float32(x), float32(y))
	for _, f := range families {
		a.prefs.ThemeFamily = f.name
		for _, dark := range []bool{true, false} {
			a.systemDark = dark
			tt.Frame()
			tt.Advance(time.Second)
			tm := f.version(a.prefs, dark).theme
			want := tm.Background.Mix(tm.Text, 0.05)
			got := tt.Image().RGBAAt(x, y)
			if got.R != want.R || got.G != want.G || got.B != want.B || s.tab != "appearance" {
				t.Fatal(f.name, dark, got, want, s.tab)
			}
		}
	}
}

func TestTypeStepEvidence(t *testing.T) {
	if os.Getenv("SELGO_POLISH_RENDER_DIR") == "" {
		t.Skip("opt-in visual evidence")
	}
	for _, appearance := range []string{"light", "dark"} {
		a := paletteApp()
		a.prefs.ThemeFamily = "Claude"
		a.prefs.Appearance = appearance
		s := &settingsWindow{app: a, tab: "appearance"}
		tt := ui.NewTester(s.view, 720, 600)
		tab, _ := tt.AccessByRole(ui.RoleTab, "常规")
		tt.Move(tab.Bounds.X+5, tab.Bounds.Y+tab.Bounds.H/2)
		tt.Advance(time.Second)
		savePolishFrame(t, tt, appearance+"-settings")
		tt.SetScale(1.5)
		savePolishFrame(t, tt, appearance+"-settings-150dpi")
		tt.SetScale(1)
		a.system.TextScale = 2
		tt.SetSize(600, 520)
		tt.Frame()
		savePolishFrame(t, tt, appearance+"-settings-200text")
	}
}
