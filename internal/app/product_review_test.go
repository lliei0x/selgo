package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func TestShortcutRecorderRejectsShiftOnly(t *testing.T) {
	a, s, _ := settingsFixture(t)
	tt := ui.NewTester(s.view, 600, 440)
	if err := tt.Click("更改划词快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Shift, ui.KeyZ)
	if a.prefs.Shortcuts.Selection == "Shift+Z" || s.recording != "selection" {
		t.Fatal("normal uppercase typing was accepted as a global shortcut")
	}
	message, ok := tt.Find(s.message)
	if s.message == "" || !ok || message.H == 0 || message.Y+message.H > 440 {
		t.Fatal("shortcut error is not visible next to the recorder", message)
	}
}

func TestAppearanceModeLabelsWrapAndKeepKeyboardSelection(t *testing.T) {
	a := testApp()
	a.system.TextScale = 2
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, 600, 440)
	info, _ := tt.AccessByRole(ui.RoleRadio, "跟随系统")
	tt.Scroll(490, 300, 0, info.Bounds.Y-200)
	label, ok := tt.Find("跟随系统")
	if !ok || label.W < 1 || label.H < 1 {
		t.Fatal("appearance label disappeared", label)
	}
	var want float32
	ui.NewTester(func(c *ui.Context) {
		a.theme(c)
		want = popupTextHeight(c, "跟随系统", label.W, textSize(c, 13), 1.5)
	}, 600, 440)
	if label.H+1 < want {
		t.Fatal("appearance label is clipped instead of wrapping", label, want)
	}
	clickRole(t, tt, ui.RoleRadio, "跟随系统")
	tt.Key(0, ui.KeyRight)
	if a.prefs.Appearance != "light" {
		t.Fatal("custom appearance control lost arrow-key selection")
	}
}

func TestOccupiedShortcutErrorStaysWithItsControl(t *testing.T) {
	a, s, b := settingsFixture(t)
	a.system.TextScale = 2
	b.blocked = "Ctrl+Alt+B"
	tt := ui.NewTester(s.view, 600, 440)
	if err := tt.Click("更改划词快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyB)
	if s.recording != "" || a.shortcutError == "" || s.message != a.shortcutError {
		t.Fatal("occupied shortcut lost its local failure reason")
	}
	message, ok := tt.Find(s.message)
	control, _ := tt.Find("更改划词快捷键")
	if !ok || message.Y < control.Y+control.H || message.Y > control.Y+control.H+20 {
		t.Fatal("registration error is detached from its control", control, message)
	}
	tt.Scroll(400, 330, 0, 160)
	message, ok = tt.Find(s.message)
	if !ok || message.H <= 0 || message.Y+message.H > 440 {
		t.Fatal("local shortcut error cannot be read at the user's text size", message)
	}
}

func TestSelectionFailureOffersManualInputWhenEnabled(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		a := testApp()
		a.prefs.InputEnabled = enabled
		q := &queryWindow{app: a, mode: translate.Selection, page: newPage(1, ""), errorKind: "selection", errorText: "无法读取这个应用中选中的文字。"}
		tt := ui.NewTester(q.view, 340, 240)
		_, ok := tt.AccessByRole(ui.RoleButton, "打开输入翻译")
		if ok != enabled {
			t.Fatal("manual recovery does not follow the input feature", enabled, ok)
		}
		if _, ok := tt.AccessByRole(ui.RoleRegion, "划词翻译"); !ok || !tt.HasText(q.errorText) || tt.HasText("译文") {
			t.Fatal("capture failure is labelled as a translation result")
		}
	}
}

func TestOversizedInputClearsPreviousResult(t *testing.T) {
	q := &queryWindow{app: testApp(), mode: translate.Input, page: newPage(1, "old query"), session: translate.NewSession(journeyTranslator{})}
	defer q.dispose()
	q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: "old result"}
	q.copied = true
	tt := ui.NewTester(q.view, 340, 300)
	tt.Type(strings.Repeat("界", 3000) + "😀")
	if q.errorKind != "validation" || q.loading || q.copied || q.page.Result.Text != "" {
		t.Fatal("oversized input left a stale result or started a lookup")
	}
}

func TestRelatedNavigationBoundsRetentionAndClearsPoppedSlots(t *testing.T) {
	q := &queryWindow{session: translate.NewSession(nil)}
	defer q.dispose()
	for i := range 70 {
		q.page = newPage(uint64(i+1), "public sample")
		q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: "sample"}
		q.rememberPage()
	}
	if len(q.history) != 64 || q.history[0].ID != 7 {
		t.Fatal("navigation retained an unbounded number of pages")
	}
	retained := q.history
	q.back()
	if retained[len(retained)-1] != nil || q.page.ID != 70 {
		t.Fatal("back retained a hidden page or lost the last page")
	}
	for range 3 {
		q.page = newPage(100, "large sample")
		q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: strings.Repeat("x", 2<<20)}
		q.rememberPage()
	}
	if len(q.history) != 1 || q.historyBytes > 4<<20 {
		t.Fatal("large pages bypassed the navigation memory budget", len(q.history), q.historyBytes)
	}

	previous := q.history[0]
	q.page = newPage(101, "oversized")
	q.page.Result.Text = strings.Repeat("x", 4<<20)
	q.rememberPage()
	q.back()
	if q.page != previous || q.historyBytes != 0 {
		t.Fatal("an oversized page discarded earlier navigation")
	}
}
