package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"selgo/internal/config"
	"selgo/internal/hotkey"
)

type settingsBindings struct {
	keys    map[string]bool
	blocked string
}

func (b *settingsBindings) Register(key string, _ func()) error {
	if key == b.blocked || b.keys[key] {
		return errors.New("occupied")
	}
	b.keys[key] = true
	return nil
}
func (b *settingsBindings) Unregister(key string) { delete(b.keys, key) }
func settingsFixture(t *testing.T) (*Application, *settingsWindow, *settingsBindings) {
	t.Helper()
	a := testApp()
	b := &settingsBindings{keys: map[string]bool{}}
	a.hotkeys = &hotkey.Manager{Backend: b}
	if err := a.hotkeys.Apply(a.prefs.Shortcuts); err != nil {
		t.Fatal(err)
	}
	s := &settingsWindow{app: a, tab: "general", draft: a.prefs.Shortcuts}
	return a, s, b
}
func TestSettingsFeatureSwitchesPreserveShortcuts(t *testing.T) {
	a, s, b := settingsFixture(t)
	before := a.prefs.Shortcuts
	tt := ui.NewTester(s.view, 860, 680)
	if tt.HasText("开始使用") || tt.HasText("应用快捷键") {
		t.Fatal("setup controls still occupy general page")
	}
	for _, label := range []string{"划词翻译", "输入翻译"} {
		clickRole(t, tt, ui.RoleSwitch, label)
	}
	if a.prefs.SelectionEnabled || a.prefs.InputEnabled || len(b.keys) != 0 || a.prefs.Shortcuts != before {
		t.Fatal("disabled feature retains bindings or loses preference")
	}
	clickRole(t, tt, ui.RoleSwitch, "划词翻译")
	if !b.keys[before.Selection] || len(b.keys) != 1 {
		t.Fatal("enabling selection did not restore only its shortcut")
	}
}

func TestDisabledFeatureCanReplaceConflictingShortcut(t *testing.T) {
	a, s, b := settingsFixture(t)
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	clickRole(t, tt, ui.RoleSwitch, "输入翻译")
	b.blocked = a.prefs.Shortcuts.Input
	clickRole(t, tt, ui.RoleSwitch, "输入翻译")
	if a.prefs.InputEnabled || a.shortcutError == "" {
		t.Fatal("occupied shortcut did not reject re-enabling input")
	}
	if err := tt.Click("更改输入快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyB)
	if a.prefs.Shortcuts.Input != "Ctrl+Alt+B" || a.prefs.InputEnabled || b.keys["Ctrl+Alt+B"] {
		t.Fatal("disabled shortcut edit was lost or registered prematurely")
	}
	clickRole(t, tt, ui.RoleSwitch, "输入翻译")
	if !a.prefs.InputEnabled || !b.keys["Ctrl+Alt+B"] || a.shortcutError != "" {
		t.Fatal("replacement shortcut did not recover input")
	}
}
func TestSettingsShortcutRecordingSaveCancelAndConflict(t *testing.T) {
	a, s, b := settingsFixture(t)
	tt := ui.NewTester(s.view, 860, 680)
	if err := tt.Click("更改划词快捷键"); err != nil {
		t.Fatal(err)
	}
	if s.recording != "selection" || len(b.keys) != 0 {
		t.Fatal("recorder did not release system bindings")
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyA)
	if a.prefs.Shortcuts.Selection != "Ctrl+Alt+A" || !b.keys["Ctrl+Alt+A"] || s.recording != "" {
		t.Fatal("recorded shortcut was not saved")
	}
	if err := tt.Click("更改输入快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if s.recording != "" || !b.keys[a.prefs.Shortcuts.Selection] || !b.keys[a.prefs.Shortcuts.Input] {
		t.Fatal("cancel did not restore bindings")
	}
	before := a.prefs.Shortcuts
	b.blocked = "Ctrl+Alt+B"
	if err := tt.Click("更改输入快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyB)
	if a.prefs.Shortcuts != before || len(b.keys) != 2 || !b.keys[before.Input] || a.shortcutError == "" {
		t.Fatal("conflicting recording lost original bindings")
	}
}
func TestSettingsRecordingRejectsEditingShortcut(t *testing.T) {
	a, s, _ := settingsFixture(t)
	tt := ui.NewTester(s.view, 860, 680)
	before := a.prefs.Shortcuts
	if err := tt.Click("更改划词快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl, ui.KeyC)
	if a.prefs.Shortcuts != before || s.recording != "selection" || s.message == "" {
		t.Fatal("reserved editing shortcut accepted")
	}
	tt.Key(0, ui.KeyEscape)
}
func TestSettingsScrollDoesNotCarryAcrossTabs(t *testing.T) {
	_, s, _ := settingsFixture(t)
	tt := ui.NewTester(s.view, 600, 300)
	tt.Scroll(350, 220, 0, 180)
	first := s.scrollState("general").Y
	if first <= 0 {
		t.Fatal("general scroll did not move")
	}
	if err := tt.Click("外观"); err != nil {
		t.Fatal(err)
	}
	if s.scrollState("appearance").Y != 0 {
		t.Fatal("appearance inherited scroll")
	}
	tt.Scroll(350, 220, 0, 220)
	if err := tt.Click("关于"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("常规"); err != nil {
		t.Fatal(err)
	}
	if s.scrollState("general").Y != first {
		t.Fatal("return lost general scroll")
	}
}
func TestSettingsSaveErrorOffersRetry(t *testing.T) {
	a, s, _ := settingsFixture(t)
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	for _, tab := range []string{"常规", "外观", "关于"} {
		if err := tt.Click(tab); err != nil {
			t.Fatal(err)
		}
		a.saveFailed = true
		a.saveStatus = config.ErrSave.Error()
		tt.Frame()
		if info, ok := tt.AccessByRole(ui.RoleButton, "重试保存"); !ok || info.Disabled || !tt.HasText(a.saveStatus) {
			t.Fatal("save error has no local recovery action", tab, info)
		}
		a.saveStatus, a.saveFailed = "", false
		tt.Frame()
		if tt.HasText("重试保存") || tt.HasText("更改会自动保存") {
			t.Fatal("healthy settings retained save feedback", tab)
		}
	}
}
