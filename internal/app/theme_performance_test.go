package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func TestSettingsTabTransitionStopsRequestingFrames(t *testing.T) {
	a := testApp()
	a.system.ReduceMotion = false
	s := &settingsWindow{app: a, tab: "general"}
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		s.view(c)
	}, settingsWidth, settingsHeight)
	clickRole(t, tt, ui.RoleTab, "外观")
	if s.tab != "appearance" {
		t.Fatal("tab transition did not start")
	}
	tt.Advance(time.Second)
	settled := builds
	tt.Advance(time.Second)
	if tt.FramePending() || builds != settled {
		t.Fatalf("idle settings rebuilt %d times or still have a pending frame", builds-settled)
	}
}

func TestReadingSurfaceTracksPaletteWhileEditing(t *testing.T) {
	a := testApp()
	q := &queryWindow{app: a, mode: translate.Input, page: newPage(1, ""), session: translate.NewSession(nil)}
	defer q.dispose()
	tt := ui.NewTester(q.view, 464, 230)
	tt.Compose("候选文字", 2)
	for _, f := range families {
		a.prefs.ThemeFamily = f.name
		for _, dark := range []bool{true, false} {
			a.systemDark = dark
			tt.Frame()
			tt.Advance(100 * time.Millisecond)
			pixel := tt.Image().RGBAAt(8, 64)
			want := f.version(a.prefs, dark).theme.Surface
			if f.name == "Catppuccin" {
				want = ui.Hex("#f5f6fa")
				if dark {
					want = ui.Hex("#232334")
				}
			}
			if pixel.R != want.R || pixel.G != want.G || pixel.B != want.B {
				t.Fatalf("%s read surface %v want %v", f.name, pixel, want)
			}
			if !tt.Focused("要翻译的文字") || !q.composing {
				t.Fatal("palette switch interrupted IME")
			}
		}
	}
}
