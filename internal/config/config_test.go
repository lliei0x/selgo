package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestInvalidEnabledShortcutsPreserveFileAndOfferRecovery(t *testing.T) {
	for _, keys := range []Shortcuts{
		{Selection: "", Input: ""},
		{Selection: "Shift+Z", Input: "Shift+X"},
		{Selection: "Alt+Z", Input: "Alt+Z"},
		{Selection: "Ctrl+Unknown", Input: "Alt+Unknown"},
		{Selection: "Alt+F25", Input: "Alt+F26"},
	} {
		s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
		p := Defaults()
		keys.OCR = p.Shortcuts.OCR
		p.Shortcuts = keys
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(s.Path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.Load(); err != ErrInvalid {
			t.Fatal("invalid enabled shortcuts were accepted", keys, err)
		}
		if err := s.Save(Defaults(), 1); err != ErrInvalid {
			t.Fatal("invalid file can be overwritten without recovery", err)
		}
		got, err := os.ReadFile(s.Path)
		if err != nil || string(got) != string(data) {
			t.Fatal("invalid source was changed", err)
		}
	}
}

func TestDisabledInvalidShortcutsRemainDormant(t *testing.T) {
	p := Defaults()
	p.SelectionEnabled, p.InputEnabled = false, false
	p.Shortcuts.Selection, p.Shortcuts.Input = "", "Shift+X"
	if err := p.Validate(); err != nil {
		t.Fatal("dormant shortcut prevents disabling", err)
	}
}

func TestSavedThemeFamilyIsPreserved(t *testing.T) {
	for _, family := range []string{"Claude", "ChatGPT", "Catppuccin", "Rosé Pine", "Vercel", "Everforest"} {
		t.Run(family, func(t *testing.T) {
			store := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
			preferences := Defaults()
			preferences.ThemeFamily = family
			preferences.Appearance = "dark"
			if err := store.Save(preferences, 1); err != nil {
				t.Fatal(err)
			}
			loaded, first, err := store.Load()
			if err != nil || first || loaded != preferences {
				t.Fatal("saved theme preferences changed on load", loaded, first, err)
			}
		})
	}
}

func TestOldPreferencesKeepSelectionButtonAndUseNewFamily(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	data := []byte(`{"version":1,"selectionButton":false,"appearance":"dark","accent":"blue","shortcuts":{"selection":"Alt+Z","input":"Alt+X"}}`)
	if err := os.WriteFile(s.Path, data, 0600); err != nil {
		t.Fatal(err)
	}
	p, first, err := s.Load()
	if err != nil || first || !p.SelectionEnabled || !p.InputEnabled || p.SelectionButton || p.ThemeFamily != "Claude" {
		t.Fatal(p, first, err)
	}
	if Defaults().ThemeFamily != "Claude" {
		t.Fatal("new user theme differs from the default")
	}
	p.SelectionEnabled = false
	p.InputEnabled = false
	if err := s.Save(p, 1); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := s.Load()
	if err != nil || loaded.SelectionEnabled || loaded.InputEnabled || loaded.SelectionButton || loaded.Shortcuts != p.Shortcuts {
		t.Fatal(loaded, err)
	}
}

func TestOldPreferencesDefaultOCREvenWhenPreviousShortcutUsesAltC(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	if err := os.WriteFile(s.Path, []byte(`{"version":1,"shortcuts":{"selection":"Alt+C"},"fontSize":"large"}`), 0600); err != nil {
		t.Fatal(err)
	}
	p, first, err := s.Load()
	if err != nil || first || !p.OCREnabled || p.Shortcuts.OCR != "Alt+C" || p.Shortcuts.Selection != "Alt+C" || p.FontSize != "large" {
		t.Fatal(p, first, err)
	}
	p.OCREnabled, p.Shortcuts.OCR = false, "Ctrl+Alt+G"
	if err := s.Save(p, 1); err != nil {
		t.Fatal(err)
	}
	after, _, err := s.Load()
	if err != nil || after != p {
		t.Fatal("OCR switch and custom binding did not round-trip", after, err)
	}
}

func TestOldColorFieldDoesNotRewritePreferencesOnLoad(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	data := []byte(`{"version":1,"appearance":"dark","accent":"teal","selectionButton":false,"font":"Example Font"}`)
	if err := os.WriteFile(s.Path, data, 0600); err != nil {
		t.Fatal(err)
	}
	p, first, err := s.Load()
	if err != nil || first || p.ThemeFamily != "Claude" || p.Appearance != "dark" || p.SelectionButton || p.Font != "Example Font" || p.FontSize != "normal" {
		t.Fatal(p, first, err)
	}
	unchanged, err := os.ReadFile(s.Path)
	if err != nil || string(unchanged) != string(data) {
		t.Fatal("load rewrote the original preferences", err)
	}
	if err := s.Save(p, 1); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := s.Load()
	if err != nil || loaded != p {
		t.Fatal("migrated preferences did not round-trip", loaded, err)
	}
}

func TestFontSizeRoundTripAndInvalidValue(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	p := Defaults()
	for i, size := range []string{"large", "small", "normal"} {
		p.FontSize = size
		if err := s.Save(p, uint64(i+1)); err != nil {
			t.Fatal(err)
		}
		got, _, err := s.Load()
		if err != nil || got != p {
			t.Fatal(size, got, err)
		}
	}
	bad := []byte(`{"version":1,"fontSize":"huge"}`)
	if err := os.WriteFile(s.Path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Load(); err != ErrInvalid {
		t.Fatal("invalid size accepted", err)
	}
	if err := s.Save(p, 4); err != ErrInvalid {
		t.Fatal("invalid source was not protected", err)
	}
	if got, err := os.ReadFile(s.Path); err != nil || string(got) != string(bad) {
		t.Fatal("invalid source changed", err)
	}
}

func TestFamilyChoicesAndDefault(t *testing.T) {
	for _, id := range []string{"Claude", "ChatGPT", "Catppuccin", "Rosé Pine", "Vercel", "Everforest"} {
		p := Defaults()
		p.ThemeFamily = id
		if err := p.Validate(); err != nil {
			t.Errorf("valid accent %q: %v", id, err)
		}
	}
	for _, id := range []string{"teal", "", "unknown"} {
		p := Defaults()
		p.ThemeFamily = id
		if err := p.Validate(); err != ErrInvalid {
			t.Errorf("invalid accent %q accepted: %v", id, err)
		}
	}
	s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	if err := os.WriteFile(s.Path, []byte(`{"version":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	p, first, err := s.Load()
	if err != nil || first || p.ThemeFamily != "Claude" {
		t.Fatal("missing family does not use the default", p, first, err)
	}
}

func TestReadFailureAndSuccessfulReread(t *testing.T) {
	dir := t.TempDir()
	s := &Store{Path: dir}
	if _, _, err := s.Load(); err != ErrLoad {
		t.Fatal("read failure mislabeled", err)
	}
	s.Path = filepath.Join(dir, "config.json")
	data, err := json.Marshal(Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Path, data, 0600); err != nil {
		t.Fatal(err)
	}
	p, _, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Save(p, 1); err != nil {
		t.Fatal("successful reread left settings blocked", err)
	}
}

func TestStorePreservesInvalidAndRestores(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	bad := []byte("{broken")
	if err := os.WriteFile(s.Path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	_, first, err := s.Load()
	if first || err != ErrInvalid {
		t.Fatal(first, err)
	}
	if err = s.Save(Defaults(), 1); err != ErrInvalid {
		t.Fatal("invalid source overwritten", err)
	}
	restored, err := s.Restore()
	if err != nil || restored.ThemeFamily != "Claude" || restored.Appearance != "system" {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(s.Path), "config-invalid-*.json"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	data, _ := os.ReadFile(files[0])
	if string(data) != string(bad) {
		t.Fatal("backup not preserved")
	}
	if loaded, _, err := s.Load(); err != nil || loaded != restored {
		t.Fatal(loaded, err)
	}
}

func TestStoreRejectsNullDocument(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	original := " \nnull\r\n"
	if err := os.WriteFile(s.Path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if _, first, err := s.Load(); first || err != ErrInvalid {
		t.Fatalf("Load reported first=%v, err=%v; want an invalid existing file", first, err)
	}
	if err := s.Save(Defaults(), 1); err != ErrInvalid {
		t.Fatalf("Save error = %v; want ErrInvalid", err)
	}
	if data, err := os.ReadFile(s.Path); err != nil || string(data) != original {
		t.Fatalf("original configuration was not preserved: %q, %v", data, err)
	}
}

func TestSaveOrderingAndFutureVersion(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	p := Defaults()
	p.ThemeFamily = "Rosé Pine"
	if err := s.Save(p, 2); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(Defaults(), 1); err != nil {
		t.Fatal(err)
	}
	loaded, _, _ := s.Load()
	if loaded.ThemeFamily != "Rosé Pine" {
		t.Fatal("stale save won")
	}
	if err := os.WriteFile(s.Path, []byte(`{"version":99}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Load(); err != ErrInvalid {
		t.Fatal("future config accepted")
	}
}

func TestFamilyVersionsRoundTripAndRejectInvalidChoices(t *testing.T) {
	store := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	p := Defaults()
	p.ThemeFamily, p.CatppuccinDark, p.RosePineDark = "Rosé Pine", "Frappé", "Moon"
	if err := store.Save(p, 1); err != nil {
		t.Fatal(err)
	}
	if got, _, err := store.Load(); err != nil || got != p {
		t.Fatal(got, err)
	}
	for _, field := range []string{"catppuccin", "rose"} {
		bad := p
		if field == "catppuccin" {
			bad.CatppuccinDark = "Moon"
		} else {
			bad.RosePineDark = "Mocha"
		}
		if err := store.Save(bad, 2); err != ErrInvalid {
			t.Fatal("invalid family-specific version", err)
		}
	}
}

func TestRetiredThemesLoadWithoutLosingPreferences(t *testing.T) {
	for old, want := range map[string]string{"Absolutely": "Claude", "GitHub": "Vercel"} {
		p := Defaults()
		p.ThemeFamily = old
		p.InputEnabled = false
		p.Appearance = "dark"
		p.Font = "Example Font"
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		store := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
		if err := os.WriteFile(store.Path, data, 0600); err != nil {
			t.Fatal(err)
		}
		got, first, err := store.Load()
		p.ThemeFamily = want
		if err != nil || first || got != p {
			t.Fatal(old, got, err)
		}
		if loaded, err := os.ReadFile(store.Path); err != nil || string(loaded) != string(data) {
			t.Fatal("opening rewrote preferences")
		}
		if err := store.Save(got, 1); err != nil {
			t.Fatal(err)
		}
	}
}
