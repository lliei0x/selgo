package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"selgo/internal/config"
	"selgo/internal/hotkey"
	"selgo/internal/platform"
	"selgo/internal/translate"
)

type featureBackend struct {
	registered map[string]bool
	blocked    string
}

func (b *featureBackend) Register(key string, _ func()) error {
	if key == b.blocked || b.registered[key] {
		return errors.New("occupied")
	}
	b.registered[key] = true
	return nil
}
func (b *featureBackend) Unregister(key string) { delete(b.registered, key) }

func featureApp(t *testing.T) (*Application, *featureBackend) {
	t.Helper()
	b := &featureBackend{registered: map[string]bool{}}
	a := &Application{prefs: config.Defaults(), hotkeys: &hotkey.Manager{Backend: b}}
	if err := a.hotkeys.Apply(a.prefs.Shortcuts); err != nil {
		t.Fatal(err)
	}
	return a, b
}

func TestFeatureSwitchReleasesAndRestoresSavedShortcut(t *testing.T) {
	a, b := featureApp(t)
	previous := a.prefs
	a.prefs.InputEnabled = false
	a.updateFeatures(previous)
	if a.prefs.InputEnabled || a.hotkeys.Active.Input != "" || b.registered[previous.Shortcuts.Input] || a.prefs.Shortcuts != previous.Shortcuts {
		t.Fatal("disabled input retained its key or lost the saved preference", a.prefs, a.hotkeys.Active)
	}
	previous = a.prefs
	a.prefs.InputEnabled = true
	a.updateFeatures(previous)
	if !a.prefs.InputEnabled || a.hotkeys.Active != a.expectedBindings(a.prefs) || len(b.registered) != 2 || a.featuresApplying {
		t.Fatal("re-enable failed", a.prefs, a.hotkeys.Active)
	}
}

func TestFeatureEnableConflictRestoresSwitchAndExistingShortcut(t *testing.T) {
	a, b := featureApp(t)
	previous := a.prefs
	a.prefs.InputEnabled = false
	a.updateFeatures(previous)
	previous = a.prefs
	b.blocked = previous.Shortcuts.Input
	a.prefs.InputEnabled = true
	a.updateFeatures(previous)
	if a.prefs.InputEnabled || a.hotkeys.Active.Input != "" || a.hotkeys.Active.Selection != previous.Shortcuts.Selection || a.shortcutError == "" || a.featuresApplying {
		t.Fatal("enable conflict changed runtime state", a.prefs, a.hotkeys.Active, a.shortcutError)
	}
}

func TestFeatureSaveFailureRestoresSwitchAndBindings(t *testing.T) {
	a, b := featureApp(t)
	previous := a.prefs
	a.prefs.InputEnabled = false
	a.featuresApplying = true
	if err := a.hotkeys.ApplyEnabled(a.prefs.Shortcuts, true, false); err != nil {
		t.Fatal(err)
	}
	a.finishFeatureUpdate(previous, config.ErrSave)
	if a.prefs != previous || a.hotkeys.Active != a.expectedBindings(previous) || len(b.registered) != 2 || a.featuresApplying || a.shortcutError == "" {
		t.Fatal("save failure left UI and shortcuts inconsistent", a.prefs, a.hotkeys.Active, a.shortcutError)
	}
}

func TestFailedEnableClosesQueryOpenedBeforeSave(t *testing.T) {
	a, _ := featureApp(t)
	previous := a.prefs
	previous.InputEnabled = false
	a.featuresApplying = true
	q := &queryWindow{mode: translate.Input, text: "private draft", session: translate.NewSession(nil), page: newPage(1, "draft")}
	a.query = q
	a.finishFeatureUpdate(previous, config.ErrSave)
	if a.prefs.InputEnabled || a.query != nil || !q.closed || q.text != "" {
		t.Fatal("failed enable left the restored, disabled feature running")
	}
}

func TestDisabledFeaturesRejectEveryEntry(t *testing.T) {
	a, _ := featureApp(t)
	a.prefs.SelectionEnabled = false
	a.prefs.InputEnabled = false
	a.selectionAction()
	a.scheduleSelection()
	a.openInput("")
	a.openCard(platform.Snapshot{Text: "hello"})
	a.openSelectionError("cannot capture")
	a.showButton(platform.Snapshot{Text: "hello"})
	if a.query != nil || a.button != nil || a.captureCancel != nil || a.selectionCancel != nil {
		t.Fatal("disabled feature launched a window or captured text")
	}
}

func TestRecordingDoesNotTriggerGlobalFeatureCallbacks(t *testing.T) {
	a, _ := featureApp(t)
	a.settings = &settingsWindow{recording: "selection"}
	if a.selectionAvailable() || a.inputAvailable() || a.automaticSelectionAvailable() {
		t.Fatal("global shortcut remained active while recording")
	}
	a.selectionAction()
	a.scheduleSelection()
	a.openInput("")
	if a.query != nil || a.captureCancel != nil || a.selectionCancel != nil {
		t.Fatal("recording a combination triggered a feature")
	}
}

func TestButtonPreferenceKeepsKeyboardSelectionAvailable(t *testing.T) {
	a, _ := featureApp(t)
	a.prefs.SelectionButton = false
	if !a.selectionAvailable() || a.automaticSelectionAvailable() || !a.inputAvailable() {
		t.Fatal("old button preference changed the feature's meaning")
	}
}

func TestSelectionOffDoesNotDisableInputEscapeHandling(t *testing.T) {
	a, _ := featureApp(t)
	a.prefs.SelectionEnabled = false
	q := &queryWindow{mode: translate.Input, text: "private draft", session: translate.NewSession(nil), page: newPage(1, "draft")}
	a.query = q
	a.desktopEvent(platform.Event{Kind: platform.Escape})
	if a.query != nil || !q.closed || q.text != "" || q.page != nil {
		t.Fatal("turning selection off broke shared escape handling")
	}
}

func TestClosingFeatureClearsItsSessionAndPendingCapture(t *testing.T) {
	a, _ := featureApp(t)
	q := &queryWindow{mode: translate.Selection, text: "private draft", session: translate.NewSession(nil), page: newPage(1, "hello")}
	a.query = q
	ctx, cancel := context.WithCancel(context.Background())
	a.selectionCancel = cancel
	a.prefs.SelectionEnabled = false
	a.stopDisabledFeatures()
	if a.query != nil || !q.closed || q.page != nil || q.text != "" || ctx.Err() == nil || a.selectionCancel != nil {
		t.Fatal("disabled feature retained its session or pending capture")
	}
}

type featureCapture struct {
	platform.Desktop
	calls    atomic.Int32
	started  chan struct{}
	finished chan struct{}
}

func (d *featureCapture) Capture(ctx context.Context) (platform.Snapshot, error) {
	d.calls.Add(1)
	if d.started != nil {
		close(d.started)
		<-ctx.Done()
		close(d.finished)
	}
	return platform.Snapshot{}, ctx.Err()
}

func TestDisableCancelsCaptureBeforeDebounce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &featureCapture{}
		a := &Application{prefs: config.Defaults(), desktop: d}
		a.scheduleSelection()
		defer a.captureCancel()
		synctest.Wait()
		time.Sleep(99 * time.Millisecond)
		if d.calls.Load() != 0 {
			t.Fatal("selection captured before its debounce")
		}
		a.prefs.SelectionEnabled = false
		a.stopDisabledFeatures()
		time.Sleep(time.Second)
		synctest.Wait()
		if d.calls.Load() != 0 {
			t.Fatal("disabled feature captured text after its debounce")
		}
	})
}

func TestDisableCancelsInFlightCapture(t *testing.T) {
	d := &featureCapture{started: make(chan struct{}), finished: make(chan struct{})}
	a := &Application{prefs: config.Defaults(), desktop: d}
	a.scheduleSelection()
	select {
	case <-d.started:
	case <-time.After(time.Second):
		t.Fatal("capture never started")
	}
	a.prefs.SelectionEnabled = false
	a.stopDisabledFeatures()
	select {
	case <-d.finished:
	case <-time.After(time.Second):
		t.Fatal("disabling did not cancel the captured text request")
	}
}

type delayedSelection struct {
	platform.Desktop
	started chan struct{}
	release chan struct{}
}

func (d *delayedSelection) Capture(context.Context) (platform.Snapshot, error) {
	close(d.started)
	<-d.release
	return platform.Snapshot{Text: "late result"}, nil
}

func TestEscapeRejectsManualSelectionAlreadyQueuedForDelivery(t *testing.T) {
	d := &delayedSelection{started: make(chan struct{}), release: make(chan struct{})}
	queued := make(chan func(), 1)
	a := &Application{prefs: config.Defaults(), desktop: d, dispatch: func(fn func()) { queued <- fn }}
	a.selectionAction()
	select {
	case <-d.started:
	case <-time.After(time.Second):
		t.Fatal("manual selection did not start")
	}
	close(d.release)
	var deliver func()
	select {
	case deliver = <-queued:
	case <-time.After(time.Second):
		t.Fatal("selection did not reach UI delivery")
	}
	version := a.selectionVersion
	a.desktopEvent(platform.Event{Kind: platform.Escape})
	if a.selectionCancel != nil || a.selectionVersion == version {
		t.Fatal("Escape left the manual request valid")
	}
	deliver()
	if a.query != nil {
		t.Fatal("late selection reopened a dismissed card")
	}
}
