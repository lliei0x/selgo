package app

import (
	"errors"
	"strings"
	"testing"

	"selgo/internal/config"
)

type stolenRollbackBinding struct {
	*settingsBindings
	stolen       string
	oldSelection string
}

func (b *stolenRollbackBinding) Register(key string, fn func()) error {
	if key == b.stolen {
		return errors.New("old binding was claimed")
	}
	return b.settingsBindings.Register(key, fn)
}
func (b *stolenRollbackBinding) Unregister(key string) {
	b.settingsBindings.Unregister(key)
	if key == b.oldSelection {
		b.stolen = key
	}
}

func TestReloadRollbackFailureReportsActualBindings(t *testing.T) {
	a, s, b := settingsFixture(t)
	a.settings = s
	previous := a.prefs
	a.hotkeys.Backend = &stolenRollbackBinding{settingsBindings: b, oldSelection: previous.Shortcuts.Selection}
	next := previous
	next.Shortcuts.Selection = "Ctrl+Alt+B"
	next.InputEnabled = false
	b.blocked = next.Shortcuts.Selection
	a.finishReload(next, nil, false)
	if a.prefs != previous || s.draft != previous.Shortcuts || a.hotkeys.Active != (config.Shortcuts{Input: previous.Shortcuts.Input}) || !strings.Contains(a.shortcutError, "原组合也无法恢复") {
		t.Fatal("failed rollback pretended all old bindings were restored")
	}
}

func TestReloadBindingFailurePreservesRunningPreferences(t *testing.T) {
	for _, restored := range []bool{false, true} {
		a, s, b := settingsFixture(t)
		a.settings = s
		a.configBlocked, a.configError, a.settingsApplying = true, "invalid", true
		previous := a.prefs
		next := previous
		next.InputEnabled = false
		next.Shortcuts.Selection = "Ctrl+Alt+B"
		next.ThemeFamily = "Rosé Pine"
		b.blocked = next.Shortcuts.Selection
		a.finishReload(next, nil, restored)
		if a.prefs != previous || s.draft != previous.Shortcuts || a.hotkeys.Active != a.expectedBindings(previous) || len(b.keys) != 2 {
			t.Fatal("reload conflict changed running preferences or bindings")
		}
		if a.settingsApplying || a.configBlocked || a.configError != "" || a.shortcutError == "" || strings.Contains(a.saveStatus, "已读取") || strings.Contains(a.saveStatus, "已恢复") {
			t.Fatal("valid file with a binding conflict lacks an editable failure state")
		}
	}
}

func TestReloadSuccessReleasesDisabledShortcut(t *testing.T) {
	a, s, b := settingsFixture(t)
	a.settings = s
	next := a.prefs
	next.InputEnabled = false
	next.Shortcuts.Selection = "Ctrl+Alt+B"
	a.finishReload(next, nil, false)
	if a.prefs != next || s.draft != next.Shortcuts || a.hotkeys.Active != (config.Shortcuts{Selection: "Ctrl+Alt+B"}) || len(b.keys) != 1 || !b.keys["Ctrl+Alt+B"] || a.shortcutError != "" {
		t.Fatal("successful reload retained a disabled binding")
	}
}

func TestDisabledInvalidShortcutsCanBeRepairedIndividually(t *testing.T) {
	a, s, b := settingsFixture(t)
	a.prefs.SelectionEnabled, a.prefs.InputEnabled = false, false
	a.prefs.Shortcuts.Selection, a.prefs.Shortcuts.Input = "", "Shift+X"
	a.hotkeys.Close()
	s.draft = a.prefs.Shortcuts
	s.draft.Selection = "Ctrl+Alt+B"
	s.applyShortcuts()
	if a.prefs.Shortcuts != (config.Shortcuts{Selection: "Ctrl+Alt+B", Input: "Shift+X", OCR: config.Defaults().Shortcuts.OCR}) || len(b.keys) != 0 {
		t.Fatal("repair of one dormant shortcut requires repairing the other first")
	}
	s.draft = a.prefs.Shortcuts
	s.draft.Input = "Ctrl+Alt+N"
	s.applyShortcuts()
	if a.prefs.Shortcuts.Input != "Ctrl+Alt+N" || len(b.keys) != 0 {
		t.Fatal("second dormant shortcut could not be repaired")
	}
}
