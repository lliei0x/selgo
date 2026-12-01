package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"selgo/internal/config"
	"selgo/internal/translate"
)

func testApp() *Application {
	return &Application{prefs: config.Defaults(), icon: testBrand.tray, selectionLogo: testBrand.selection, logo: testBrand.logo, fontSet: map[string]bool{"Example Sans": true}, fontNames: []string{"Example Sans"}, fontsReady: true, version: "0.1.0-test", system: mygo.ThemePreferences{TextScale: 1, ReduceMotion: true}}
}

func clickRole(t *testing.T, tt *ui.Tester, role ui.Role, label string) {
	t.Helper()
	control, ok := tt.AccessByRole(role, label)
	if !ok {
		t.Fatalf("missing %v control %q", role, label)
	}
	tt.ClickAt(control.Bounds.X+control.Bounds.W/2, control.Bounds.Y+control.Bounds.H/2)
}

func TestSettingsNavigationAndPreferences(t *testing.T) {
	a := testApp()
	s := &settingsWindow{app: a, tab: "general", draft: a.prefs.Shortcuts}
	tt := ui.NewTester(s.view, 920, 730)
	clickRole(t, tt, ui.RoleSwitch, "显示浮动翻译按钮")
	if a.prefs.SelectionButton {
		t.Fatal("toggle did not update preferences")
	}
	if err := tt.Click("外观"); err != nil {
		t.Fatal(err)
	}
	if s.tab != "appearance" {
		t.Fatal(s.tab)
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	if a.prefs.Appearance != "dark" {
		t.Fatal("appearance lost bound edit")
	}
	if err := tt.Click("Catppuccin"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Rosé Pine"); err != nil {
		t.Fatal(err)
	}
	if a.prefs.ThemeFamily != "Rosé Pine" {
		t.Fatal("accent lost")
	}
	if err := tt.Click("关于"); err != nil {
		t.Fatal(err)
	}

	if !tt.HasText("版本 v0.1.0-test") {
		t.Fatal("about did not show the release-tag version")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("v0.1.0-test")
	if !tt.HasText("版本 v0.1.0-test") {
		t.Fatal("search did not find the displayed version")
	}
}
func TestCardCopyAllAndPreviewIsolation(t *testing.T) {
	page := previewPage()
	page.Result.Dictionary.Groups[0].Meanings = append(page.Result.Dictionary.Groups[0].Meanings, strings.Repeat("长释义", 100))
	copyCount, audioCount := 0, 0
	copied := ""
	preview := false
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Disabled(preview).DimDisabled(false).Children(func() {
			testCard(c, page, cardActions{Audio: func(string, string) { audioCount++ }}, func() { copyCount++; copied = page.Result.CopyText() })
		})
	}
	tt := ui.NewTester(view, 460, 540)
	before, ok := tt.Find("复制全部释义")
	if !ok {
		t.Fatal("copy missing")
	}
	voice, _ := tt.Find("播放美式发音")
	pin, _ := tt.Find("置顶窗口")
	if before.W != 32 || before.H != 32 || before.Y <= pin.Y || before.X != pin.X || voice.X+voice.W > pin.X {
		t.Fatal("copy must sit below pin, separate from pronunciation", voice, before, pin)
	}
	if err := tt.Click("复制全部释义"); err != nil {
		t.Fatal(err)
	}
	if copied != page.Result.CopyText() || !strings.Contains(copied, strings.Repeat("长释义", 100)) {
		t.Fatal("copy omitted collapsed text")
	}
	tt.Scroll(250, 240, 0, 500)
	after, _ := tt.Find("复制全部释义")
	if before.Y != after.Y {
		t.Fatal("header scrolled with body")
	}
	preview = true
	tt.Frame()
	_ = tt.Click("复制全部释义")
	if copyCount != 1 || audioCount != 0 {
		t.Fatal("preview invoked business action")
	}
	if info, ok := tt.Access("复制全部释义"); !ok || !info.Disabled {
		t.Fatal("preview copy not disabled")
	}
}
func TestHistoryStateAndCloseClears(t *testing.T) {
	first := previewPage()
	first.Original = true
	first.Scroll.Y = 83
	q := &queryWindow{session: translate.NewSession(nil), page: newPage(2, "next"), history: []*cardPage{first}}
	q.back()
	if q.page != first || q.page.Scroll.Y != 83 || !q.page.Original {
		t.Fatal("history state lost")
	}
	q.text = "private draft"
	q.lastInput = q.text
	q.dispose()
	if q.text != "" || q.lastInput != "" || q.page != nil || q.history != nil {
		t.Fatal("closed session retained view state")
	}
}
func TestRenderViews(t *testing.T) {
	dir := os.Getenv("SELGO_RENDER_DIR")
	for _, name := range []string{"general", "appearance", "about", "appearance-dark", "appearance-large", "dictionary"} {
		t.Run(name, func(t *testing.T) {
			a := testApp()
			tab := strings.Split(name, "-")[0]
			s := &settingsWindow{app: a, tab: tab, draft: a.prefs.Shortcuts}
			if strings.Contains(name, "dark") {
				a.prefs.Appearance = "dark"
			}
			if strings.Contains(name, "large") {
				a.system.TextScale = 2
				a.prefs.Font = strings.Repeat("Long missing font name ", 6)
			}
			view := s.view
			w, h := 920, 730
			if name == "dictionary" {
				w, h = 460, 540
				page := previewPage()
				view = func(c *ui.Context) {
					a.theme(c)
					ui.Column(c).Fill().Background(c.Theme().Background).Children(func() {
						testCard(c, page, cardActions{}, func() {})
					})
				}
			}
			tt := ui.NewTester(view, w, h)
			if len(tt.Texts()) == 0 {
				t.Fatal("empty view")
			}
			if dir != "" {
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				f, err := os.Create(filepath.Join(dir, name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
