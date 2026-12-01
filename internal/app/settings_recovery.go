package app

import (
	"strings"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"selgo/internal/config"
)

func (s *settingsWindow) recovery(c *ui.Context) {
	a := s.app
	if a.configError == "" {
		return
	}
	section(c, "设置暂不可用", func() {
		note(c, a.configError)
		if a.store != nil {
			recoveryPath(c, a.store.Path, s.fieldWidth(c))
		}
		locked := a.settingsApplying || a.featuresApplying
		ui.PrimaryButton(c.Key("reload-preferences"), "重新读取").AlignSelf(ui.Start).Disabled(locked).OnClick(s.reload)
		ui.Column(c).FillWidth().Gap(3).Children(func() {
			note(c, "恢复默认设置时，原文件会另存为备份。")
			settingsTextButton(c, "恢复默认设置").AlignSelf(ui.Start).Disabled(locked).OnClick(s.restore)
		})
	})
}
func (s *settingsWindow) reload() {
	a := s.app
	if a.quit || a.store == nil || a.settingsApplying || a.featuresApplying {
		return
	}
	a.settingsApplying = true
	var prefs config.Preferences
	var err error
	a.runConfigJob(func() { prefs, _, err = a.store.Load() }, func() { a.finishReload(prefs, err, false) })
}
func (s *settingsWindow) restore() {
	a := s.app
	if a.quit || a.store == nil || a.settingsApplying || a.featuresApplying {
		return
	}
	a.settingsApplying = true
	var prefs config.Preferences
	var err error
	a.runConfigJob(func() { prefs, err = a.store.Restore() }, func() { a.finishReload(prefs, err, true) })
}
func (a *Application) finishReload(prefs config.Preferences, err error, restored bool) {
	if a.quit {
		return
	}
	a.settingsApplying = false
	if err != nil {
		a.configError = err.Error()
		a.configBlocked = true
		a.redraw()
		return
	}

	a.configError, a.configBlocked, a.saveFailed = "", false, false
	if a.hotkeys != nil {
		if err := a.hotkeys.ApplyEnabled(prefs.Shortcuts, prefs.SelectionEnabled, prefs.InputEnabled); err != nil {
			a.shortcutError = err.Error()
			expected := config.Shortcuts{}
			if a.prefs.SelectionEnabled {
				expected.Selection = config.NormalizeShortcut(a.prefs.Shortcuts.Selection)
			}
			if a.prefs.InputEnabled {
				expected.Input = config.NormalizeShortcut(a.prefs.Shortcuts.Input)
			}
			if a.hotkeys.Active != expected {
				a.shortcutError = "快捷键无法设置，原组合也无法恢复，请换一个组合"
			}
			a.saveStatus = "新设置未应用：" + a.shortcutError
			if restored {
				a.saveStatus = "默认设置已写入，但运行设置未应用：" + a.shortcutError
			}
			a.refreshTray()
			a.redraw()
			return
		}
	}
	a.prefs = prefs
	if a.settings != nil {
		a.settings.draft = prefs.Shortcuts
	}
	a.saveStatus = ""
	a.applySystemTheme()
	a.shortcutError = ""
	a.stopDisabledFeatures()
	a.refreshTray()
	a.redraw()
}

func recoveryPath(c *ui.Context, path string, width float32) {
	ui.Row(c.Key("config-path")).FillWidth().Wrap().AlignItems(ui.Baseline).Selectable().CopyData(pathCopyData).Children(func() {
		start := 0
		separator := func(ch byte) bool { return ch == '/' || ch == '\\' }
		draw := func(end int) {
			ui.Text(c, path[start:end]).MaxWidth(width).MinWidth(0).Font("monospace").FontSize(textSize(c, 13))
			start = end
		}
		for i := 1; i < len(path); i++ {
			if separator(path[i-1]) && !separator(path[i]) {
				draw(i)
			}
		}
		if start < len(path) {
			draw(len(path))
		}
	})
}

func pathCopyData(selection []ui.SelectedText) transfer.Data {
	var text strings.Builder
	for _, part := range selection {
		text.WriteString(string([]rune(part.Text)[part.Start:part.End]))
	}
	return transfer.TextData(text.String())
}
