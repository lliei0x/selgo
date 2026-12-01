package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSettingsOpenAtLogin(t *testing.T) {
	a, s, _ := settingsFixture(t)
	var enabled, reject bool
	var writes int
	a.login.read = func() bool { return enabled }
	a.login.write = func(requested bool) error {
		writes++
		if reject {
			return errors.New("registration denied")
		}
		enabled = requested
		return nil
	}
	tt := ui.NewTester(s.view, 860, 680)
	requireSwitch := func(checked bool) {
		t.Helper()
		if control, ok := tt.AccessByRole(ui.RoleSwitch, "开机自启"); !ok || control.Checked != checked {
			t.Fatalf("开机自启 checked=%v, want %v", control.Checked, checked)
		}
	}
	requireSwitch(false)
	loginSwitch, _ := tt.AccessByRole(ui.RoleSwitch, "开机自启")
	translationSwitch, ok := tt.AccessByRole(ui.RoleSwitch, "划词翻译")
	if !ok || loginSwitch.Bounds.Y >= translationSwitch.Bounds.Y {
		t.Fatal("开机自启 is not at the top of General")
	}
	if writes != 0 {
		t.Fatal("opening settings wrote a login item")
	}

	clickRole(t, tt, ui.RoleSwitch, "开机自启")
	requireSwitch(true)
	if !enabled || writes != 1 {
		t.Fatal("switch did not enable the system login item")
	}
	reject = true
	clickRole(t, tt, ui.RoleSwitch, "开机自启")
	requireSwitch(true)
	if !enabled || writes != 2 || !tt.HasText(a.login.status) || a.login.status == "" {
		t.Fatal("failed write did not retain the system setting and show an error")
	}
	reject = false
	clickRole(t, tt, ui.RoleSwitch, "开机自启")
	requireSwitch(false)
	if enabled || writes != 3 || a.login.status != "" {
		t.Fatal("retry did not disable the system login item and clear the error")
	}
}

func TestLoginSettingRefreshesExternalChange(t *testing.T) {
	s := loginSetting{enabled: true, read: func() bool { return false }}
	if !s.refresh() || s.enabled {
		t.Fatal("system disabled the item but selgo still shows it enabled")
	}
}

func TestLoginLaunchStaysInTray(t *testing.T) {
	a := &Application{configBlocked: true}
	if a.shouldOpenSettingsOnStart(true, true) || a.shouldOpenSettingsOnStart(false, true) {
		t.Fatal("a login launch would open settings")
	}
	if !a.shouldOpenSettingsOnStart(false, false) {
		t.Fatal("a manual launch would hide the configuration problem")
	}
	if !isForwardedLogin([]string{forwardedLoginArg}) || isForwardedLogin(nil) {
		t.Fatal("login and manual launches must remain distinct when forwarded")
	}
}
