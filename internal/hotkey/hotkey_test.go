package hotkey

import (
	"errors"
	"strings"
	"testing"

	"selgo/internal/config"
)

type fake struct {
	registered          map[string]bool
	blocked             string
	claimedAfterRelease string
}

func TestOCRConflictKeepsEstablishedBindings(t *testing.T) {
	for _, occupied := range []bool{false, true} {
		b := &fake{registered: map[string]bool{}}
		keys := config.Defaults().Shortcuts
		if occupied {
			b.blocked = keys.OCR
		} else {
			keys.Selection = keys.OCR
		}
		manager := Manager{Backend: b}
		warning, err := manager.ApplyOptionalOCR(keys, true, true, true)
		if err != nil || !errors.Is(warning, ErrOCRBinding) || !strings.Contains(warning.Error(), keys.OCR) {
			t.Fatal("missing conflict hint", warning, err)
		}
		if manager.Active != EnabledKeys(keys, true, true, false) || len(b.registered) != 2 {
			t.Fatal("OCR conflict changed other bindings", manager.Active)
		}
		keys.OCR = "Ctrl+Alt+G"
		if err := manager.ApplyFeatures(keys, true, true, true); err != nil || !b.registered[keys.OCR] {
			t.Fatal("OCR rebind failed", err, b.registered)
		}
		if err := manager.ApplyFeatures(keys, true, true, false); err != nil || b.registered[keys.OCR] || len(b.registered) != 2 {
			t.Fatal("disabling OCR did not release its key", err, b.registered)
		}
	}
}

func (f *fake) Register(k string, _ func()) error {
	if k == f.blocked || f.registered[k] {
		return errors.New("occupied")
	}
	f.registered[k] = true
	return nil
}
func (f *fake) Unregister(k string) {
	delete(f.registered, k)
	if k == f.claimedAfterRelease {
		f.registered[k] = true
	}
}
func TestApplyRollsBack(t *testing.T) {
	b := &fake{registered: map[string]bool{}}
	m := Manager{Backend: b}
	old := config.Defaults().Shortcuts
	if err := m.Apply(old); err != nil {
		t.Fatal(err)
	}
	b.blocked = "Ctrl+Alt+B"
	if err := m.Apply(config.Shortcuts{Selection: "Ctrl+Alt+A", Input: b.blocked}); err != ErrBinding {
		t.Fatal(err)
	}
	if m.Active != EnabledKeys(old, true, true, false) || len(b.registered) != 2 {
		t.Fatal(m.Active, b.registered)
	}
	if err := m.Apply(config.Shortcuts{Selection: old.Input, Input: old.Selection}); err != nil {
		t.Fatal("swap failed", err)
	}
}
func TestReservedAndAliases(t *testing.T) {
	if Normalize(" option + z ") != "Alt+Z" {
		t.Fatal("alias")
	}
	if Normalize(" win + j ") != "Super+J" || Normalize("Windows+K") != "Super+K" {
		t.Fatal("Windows key aliases")
	}
	for _, bad := range []string{"Z", "Ctrl+C", "Command+V", "Alt+", "Alt+X+Y", "Shift+Z", "Shift+1", "Shift+Space"} {
		if Normalize(bad) != "" {
			t.Fatal(bad)
		}
	}
	if _, err := Validate(config.Shortcuts{Selection: "Option+Z", Input: "Alt+Z"}); err == nil {
		t.Fatal("duplicate accepted")
	}
}

func TestNamedKeyAliasesConflict(t *testing.T) {
	for _, alias := range []struct{ short, canonical string }{
		{"Esc", "Escape"}, {"Del", "Delete"}, {"Ins", "Insert"}, {"Return", "Enter"},
	} {
		t.Run(alias.short, func(t *testing.T) {
			keys := config.Shortcuts{Selection: "Alt+" + alias.short, Input: "Alt+" + alias.canonical}
			prefs := config.Defaults()
			prefs.Shortcuts = keys
			if err := prefs.Validate(); err != config.ErrInvalid {
				t.Errorf("config validation = %v, want ErrInvalid", err)
			}
			backend := &fake{registered: map[string]bool{}}
			manager := Manager{Backend: backend}
			if err := manager.Apply(keys); err != ErrInvalid || len(backend.registered) != 0 {
				t.Errorf("Apply = %v, registered = %v, want rejection before registration", err, backend.registered)
			}
			if err := manager.ApplyEnabled(keys, true, false); err != nil {
				t.Errorf("a single enabled alias must remain usable: %v", err)
			}
		})
	}
}

func TestRejectsJoinedNamedKeys(t *testing.T) {
	if got := Normalize("Alt+Space|Tab"); got != "" {
		t.Errorf("Normalize accepted a joined key: %q", got)
	}
}

func TestEnabledFeaturesReleaseDormantBindings(t *testing.T) {
	for _, enabled := range []struct{ selection, input bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
		b := &fake{registered: map[string]bool{}}
		m := Manager{Backend: b}
		keys := config.Defaults().Shortcuts
		if err := m.Apply(keys); err != nil {
			t.Fatal(err)
		}
		if err := m.ApplyEnabled(keys, enabled.selection, enabled.input); err != nil {
			t.Fatal(err)
		}
		if b.registered[keys.Selection] != enabled.selection || b.registered[keys.Input] != enabled.input {
			t.Fatal(enabled, b.registered)
		}
		if (m.Active.Selection != "") != enabled.selection || (m.Active.Input != "") != enabled.input {
			t.Fatal(enabled, m.Active)
		}
		if err := m.Apply(keys); err != nil || m.Active != EnabledKeys(keys, true, true, false) || len(b.registered) != 2 {
			t.Fatal("could not restore saved bindings", err, m.Active)
		}
	}
}

func TestEnableFailureRestoresOnlyPreviouslyEnabledFeature(t *testing.T) {
	b := &fake{registered: map[string]bool{}}
	m := Manager{Backend: b}
	keys := config.Defaults().Shortcuts
	if err := m.ApplyEnabled(keys, true, false); err != nil {
		t.Fatal(err)
	}
	b.blocked = keys.Input
	if err := m.ApplyEnabled(keys, true, true); err != ErrBinding {
		t.Fatal(err)
	}
	if m.Active.Selection != keys.Selection || m.Active.Input != "" || len(b.registered) != 1 {
		t.Fatal("failed enable changed existing binding", m.Active, b.registered)
	}
	if err := m.ApplyEnabled(config.Shortcuts{}, false, false); err != nil || len(b.registered) != 0 {
		t.Fatal("bad saved bindings prevented disabling all", err, b.registered)
	}
}

func TestDormantShortcutCanBeChangedWithoutRegistration(t *testing.T) {
	b := &fake{registered: map[string]bool{}, blocked: "Ctrl+Alt+B"}
	m := Manager{Backend: b}
	keys := config.Shortcuts{Selection: "Ctrl+Alt+A", Input: b.blocked}
	if _, err := Validate(keys); err != nil {
		t.Fatal(err)
	}
	if err := m.ApplyEnabled(keys, true, false); err != nil || m.Active.Input != "" {
		t.Fatal("editing a disabled feature tried to claim its key", err, m.Active)
	}
	if err := m.ApplyEnabled(keys, true, true); err != ErrBinding {
		t.Fatal("enabling did not detect the occupied key", err)
	}
}

func TestFailedRollbackReportsOnlyActualBindings(t *testing.T) {
	b := &fake{registered: map[string]bool{}}
	m := Manager{Backend: b}
	keys := config.Defaults().Shortcuts
	if err := m.Apply(keys); err != nil {
		t.Fatal(err)
	}
	b.claimedAfterRelease = keys.Selection
	b.blocked = "Ctrl+Alt+B"
	if err := m.Apply(config.Shortcuts{Selection: "Ctrl+Alt+A", Input: b.blocked}); err != ErrBinding {
		t.Fatal(err)
	}
	if m.Active.Selection != "" || m.Active.Input != keys.Input {
		t.Fatal("reported a shortcut another process claimed", m.Active)
	}
}

func TestDisableDoesNotReleaseUnchangedFeatureBinding(t *testing.T) {
	b := &fake{registered: map[string]bool{}}
	m := Manager{Backend: b}
	keys := config.Defaults().Shortcuts
	if err := m.Apply(keys); err != nil {
		t.Fatal(err)
	}

	b.claimedAfterRelease = keys.Selection
	if err := m.ApplyEnabled(keys, true, false); err != nil {
		t.Fatal("disabling input released the unrelated selection key", err)
	}
	if m.Active.Selection != keys.Selection || m.Active.Input != "" || !b.registered[keys.Selection] {
		t.Fatal("unchanged selection binding was lost", m.Active)
	}
}
