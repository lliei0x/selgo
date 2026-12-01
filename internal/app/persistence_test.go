package app

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"selgo/internal/config"
	"selgo/internal/platform"
	"selgo/internal/translate"
)

func receiveConfigCallback(t *testing.T, queue <-chan func()) func() {
	t.Helper()
	select {
	case fn := <-queue:
		return fn
	case <-time.After(2 * time.Second):
		t.Fatal("configuration worker did not finish")
		return nil
	}
}

func TestShortcutSaveRemainsLockedAcrossSettingsWindows(t *testing.T) {
	for _, fail := range []bool{false, true} {
		name := "success"
		if fail {
			name = "failure"
		}
		t.Run(name, func(t *testing.T) {
			a, s, b := settingsFixture(t)
			queue := make(chan func(), 4)
			a.dispatch = func(fn func()) { queue <- fn }
			a.store = &config.Store{Path: filepath.Join(t.TempDir(), "config.json")}
			previous := a.prefs
			if err := a.store.Save(previous, 0); err != nil {
				t.Fatal(err)
			}
			originalPath := a.store.Path
			if fail {

				a.store.Path = filepath.Join(originalPath, "config.json")
			}
			a.persistMu.Lock()
			s.draft.Input = "Ctrl+Alt+B"
			s.applyShortcuts()
			a.settings = nil
			reopened := &settingsWindow{app: a, tab: "general", draft: a.prefs.Shortcuts}
			a.settings = reopened
			tt := ui.NewTester(reopened.view, settingsWidth, settingsHeight)
			for _, label := range []string{"更改输入快捷键", "输入翻译"} {
				if control, ok := tt.Access(label); !ok || !control.Disabled {
					t.Fatal("reopened settings bypassed a pending save", label)
				}
			}
			reopened.beginRecording("input")
			if reopened.recording != "" {
				t.Fatal("a second transaction started while saving")
			}
			a.persistMu.Unlock()
			a.finishConfigJobs()
			staleCallback := receiveConfigCallback(t, queue)
			want := previous.Shortcuts.Input
			if !fail {
				want = "Ctrl+Alt+B"
			}
			if a.settingsApplying || a.prefs.Shortcuts.Input != want || reopened.draft.Input != want || !b.keys[want] || a.saveFailed != fail {
				t.Fatal("save completion left preferences, bindings or the new window inconsistent")
			}
			a.store.Path = originalPath
			onDisk, _, err := a.store.Load()
			if err != nil || onDisk.Shortcuts.Input != want {
				t.Fatal("disk and running shortcut disagree", err)
			}
			reopened.draft.Input = "Ctrl+Alt+C"
			reopened.applyShortcuts()
			a.finishConfigJobs()
			receiveConfigCallback(t, queue)()
			staleCallback()
			if a.prefs.Shortcuts.Input != "Ctrl+Alt+C" || !b.keys["Ctrl+Alt+C"] || a.settingsApplying {
				t.Fatal("old completion changed the later successful transaction")
			}
		})
	}
}

type shutdownDesktop struct{ platform.Desktop }

func (shutdownDesktop) Close() {}

func TestShutdownWaitsForPendingConfigurationWithoutUIDelivery(t *testing.T) {
	a, _, _ := settingsFixture(t)
	queue := make(chan func(), 4)
	workers := make(chan struct{}, 4)
	a.dispatch = func(fn func()) {
		ack := make(chan struct{})
		queue <- func() { fn(); close(ack) }
		<-ack
		workers <- struct{}{}
	}
	a.done = make(chan struct{})
	a.desktop = shutdownDesktop{}
	a.service = translate.NewService()
	a.store = &config.Store{Path: filepath.Join(t.TempDir(), "config.json")}
	started, release := make(chan struct{}), make(chan struct{})
	a.runConfigJob(func() { close(started); <-release }, func() {})
	<-started
	a.prefs.ThemeFamily = "Rosé Pine"
	a.persist(nil)
	finished := make(chan struct{})
	go func() { a.shutdown(); close(finished) }()
	select {
	case <-finished:
		t.Fatal("shutdown returned before the pending write could run")
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown depends on a queued UI callback")
	}
	prefs, _, err := a.store.Load()
	if err != nil || prefs.ThemeFamily != "Rosé Pine" || len(a.configJobs) != 0 || !a.quit {
		t.Fatal("shutdown did not persist the latest preferences", err)
	}
	for i := 0; i < 2; i++ {
		receiveConfigCallback(t, queue)()
		select {
		case <-workers:
		case <-time.After(time.Second):
			t.Fatal("finished configuration worker still waits for UI delivery")
		}
	}
	if len(a.configJobs) != 0 {
		t.Fatal("queued completion reintroduced finished work")
	}
}

func TestRestoreFailureReleasesLockAndPreservesPreferences(t *testing.T) {
	a := testApp()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	a.store = &config.Store{Path: filepath.Join(path, "config.json")}
	a.configBlocked = true
	a.prefs.ThemeFamily = "Rosé Pine"
	previous := a.prefs
	queue := make(chan func(), 1)
	a.dispatch = func(fn func()) { queue <- fn }
	s := &settingsWindow{app: a}
	s.restore()
	a.finishConfigJobs()
	receiveConfigCallback(t, queue)()
	if a.settingsApplying || !a.configBlocked || a.configError == "" || a.prefs != previous {
		t.Fatal("failed restoration changed preferences or retained its lock")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "original" {
		t.Fatal("failed restoration changed the original file", err)
	}
}

func TestRestoreCompletionSurvivesSettingsClose(t *testing.T) {
	a := testApp()
	a.store = &config.Store{Path: filepath.Join(t.TempDir(), "config.json")}
	if err := os.WriteFile(a.store.Path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	_, _, _ = a.store.Load()
	a.configBlocked = true
	queue := make(chan func(), 1)
	a.dispatch = func(fn func()) { queue <- fn }
	s := &settingsWindow{app: a}
	s.restore()
	a.settings = &settingsWindow{app: a}
	if !a.settings.locked() {
		t.Fatal("reopened settings bypassed restoration")
	}
	a.finishConfigJobs()
	receiveConfigCallback(t, queue)()
	prefs, _, err := a.store.Load()
	if err != nil || prefs != config.Defaults() || a.configBlocked || a.settingsApplying {
		t.Fatal("restoration did not finish independently of its window", err)
	}
	backups, err := filepath.Glob(filepath.Join(filepath.Dir(a.store.Path), "config-invalid-*.json"))
	if err != nil || len(backups) != 1 {
		t.Fatal("restoration did not preserve exactly one original backup", err)
	}
}

func TestGeneralSaveDoesNotFlashOtherControls(t *testing.T) {
	a, s, _ := settingsFixture(t)
	queue := make(chan func(), 1)
	a.dispatch = func(fn func()) { queue <- fn }
	a.store = &config.Store{Path: filepath.Join(t.TempDir(), "config.json")}
	tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
	other, _ := tt.AccessByRole(ui.RoleSwitch, "输入翻译")
	area := image.Rect(int(other.Bounds.X), int(other.Bounds.Y), int(other.Bounds.X+other.Bounds.W), int(other.Bounds.Y+other.Bounds.H))
	before := tt.Image()
	clickRole(t, tt, ui.RoleSwitch, "划词翻译")
	if !a.featuresApplying || a.prefs.SelectionEnabled {
		t.Fatal("switch was not changed while save was pending")
	}
	pending := tt.Image()
	receiveConfigCallback(t, queue)()
	tt.Frame()
	after := tt.Image()
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if before.RGBAAt(x, y) != pending.RGBAAt(x, y) || before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				t.Fatalf("unrelated input control changed during save at %d,%d", x, y)
			}
		}
	}
}
