package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"selgo/internal/config"
	"selgo/internal/hotkey"
)

func (s *settingsWindow) shortcut(c *ui.Context, kind, title, binding string) {
	label := displayBinding(binding)
	if s.recording == kind {
		label = "按下新快捷键…"
	}
	ui.Column(c).FillWidth().MinHeight(48).Padding(12, 16).Gap(3).Children(func() {
		name := "更改划词快捷键"
		switch kind {
		case "input":
			name = "更改输入快捷键"
		case "ocr":
			name = "更改框选快捷键"
		}
		var button ui.Element
		ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
			s.matchText(c, title).Grow(1).MinWidth(0).FontSize(textSize(c, 13.5)).FontWeight(500)
			button = ui.ButtonBase(c.Key("shortcut-" + kind)).Label(name).Value(label).Tooltip("按下新的组合键").Disabled(s.locked()).DimDisabled(s.app.configBlocked).
				MinHeight(24).MaxWidth(max(1, s.fieldWidth(c)-32)).Wrap().AlignItems(ui.Center).Padding(4).Gap(4).Radius(6)
			if button.Hovered() {
				button.Background(c.Theme().SurfaceHover)
			}
			if s.recording == kind {
				button.Border(1, accentInk(c)).Background(accentSurface(c))
			}
			button.Children(func() {
				if s.recording == kind {
					ui.Text(c, label).LineHeight(1.5)
					return
				}
				spans := matchSpans(label, s.search)
				offset := 0
				for i, key := range strings.Split(label, "+") {
					if i > 0 {
						shortcutPart(c, "+", offset, spans).FontSize(textSize(c, 12)).TextColor(c.Theme().TextMuted)
						offset++
					}
					ui.Box(c).MinWidth(22).MinHeight(22).Center().Padding(0, 4).Radius(4).Border(1, separatorColor(c)).Background(c.Theme().Surface).Children(func() {
						shortcutPart(c, key, offset, spans).FontSize(textSize(c, 12))
					})
					offset += len(key)
				}
				ui.Text(c, "更改").FontSize(textSize(c, 12)).TextColor(accentInk(c))
			})
		})
		button.OnClick(func() { s.beginRecording(kind) }).HandleInput(func(ev ui.InputEvent) bool {
			if s.recording != kind || ev.Kind != ui.InputKeyDown {
				return false
			}
			if ev.Key == ui.KeyTab {
				return false
			}
			if ev.Repeat {
				return true
			}
			if ev.Key == ui.KeyEscape {
				s.cancelRecording()
				return true
			}
			key := recordedShortcut(ev)
			if key == "" {
				if ev.Key != ui.KeyUnknown {
					s.message = "请使用组合键，例如 " + platformShortcut("Alt+Z") + "。"
				}
				return true
			}
			s.draft = s.app.prefs.Shortcuts
			switch kind {
			case "selection":
				s.draft.Selection = key
			case "input":
				s.draft.Input = key
			case "ocr":
				s.draft.OCR = key
			}
			s.applyShortcuts()
			return true
		})
		if s.recording == kind && button.FocusLeft() {
			s.cancelRecording()
		}
	})
	if s.message != "" && s.messageKind == kind {
		note(c, s.message)
	} else if s.recording == kind {
		note(c, "按 Esc 取消。")
	}
}

func shortcutPart(c *ui.Context, text string, offset int, spans []ui.Span) ui.Element {
	var part []ui.Span
	pos := 0
	for _, span := range spans {
		end := pos + len(span.Text)
		if lo, hi := max(offset, pos), min(offset+len(text), end); lo < hi {
			span.Text = text[lo-offset : hi-offset]
			part = append(part, span)
		}
		if end >= offset+len(text) {
			break
		}
		pos = end
	}
	if len(part) == 0 || len(part) == 1 && part[0].Weight == 0 {
		return ui.Text(c, text)
	}
	return ui.RichText(c, part...)
}

func recordedShortcut(ev ui.InputEvent) string {
	var key string
	switch {
	case ev.Key >= ui.KeyA && ev.Key <= ui.KeyZ:
		key = string(rune('A' + ev.Key - ui.KeyA))
	case ev.Key >= ui.Key0 && ev.Key <= ui.Key9:
		key = string(rune('0' + ev.Key - ui.Key0))
	case ev.Key >= ui.KeyF1 && ev.Key <= ui.KeyF12:
		key = fmt.Sprintf("F%d", ev.Key-ui.KeyF1+1)
	case ev.Key == ui.KeySpace:
		key = "Space"
	default:
		return ""
	}
	var parts []string
	for _, m := range []struct {
		flag ui.Modifiers
		name string
	}{{ui.Ctrl, "Ctrl"}, {ui.Alt, "Alt"}, {ui.Shift, "Shift"}, {ui.Super, "Super"}} {
		if ev.Mods&m.flag != 0 {
			parts = append(parts, m.name)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(append(parts, key), "+")
}

func (s *settingsWindow) beginRecording(kind string) {
	if s.locked() {
		return
	}
	if s.recording == kind {
		s.cancelRecording()
		return
	}

	if s.app.hotkeys != nil {
		s.app.hotkeys.Close()
		s.app.refreshTray()
	}
	s.recording = kind
	s.messageKind = kind
	s.message = ""
	s.draft = s.app.prefs.Shortcuts
}
func (s *settingsWindow) cancelRecording() {
	if s.recording == "" {
		return
	}
	s.recording = ""
	s.message, s.messageKind = "", ""
	s.draft = s.app.prefs.Shortcuts
	a := s.app
	if a.hotkeys != nil && !a.quit {
		if err := a.restoreBindings(); err != nil {
			a.shortcutError = err.Error()
		}
	}
	a.refreshTray()
}
func (s *settingsWindow) applyShortcuts() {
	a := s.app
	kind := s.recording
	if s.locked() {
		return
	}
	old := a.prefs.Shortcuts
	next := s.draft
	selection, input, ocr := hotkey.Normalize(next.Selection), hotkey.Normalize(next.Input), hotkey.Normalize(next.OCR)

	if selection != "" && selection == input {
		s.message = conflictingShortcut(kind, a.prefs)

		return
	}
	if a.regionOCR != nil && ocr != "" && (kind == "ocr" && (ocr == selection || ocr == input) ||
		kind == "selection" && next.Selection != old.Selection && selection == ocr ||
		kind == "input" && next.Input != old.Input && input == ocr) {
		if kind == "ocr" && ocr == selection {
			s.message = conflictingShortcut("input", a.prefs)
		} else if kind == "ocr" {
			s.message = conflictingShortcut("selection", a.prefs)
		} else {
			s.message = "这组快捷键已设为框选查译的快捷键，请换一个组合。"
		}
		return
	}
	if next.Selection != old.Selection && selection == "" || next.Input != old.Input && input == "" || next.OCR != old.OCR && ocr == "" {
		s.message = hotkey.ErrInvalid.Error()
		return
	}
	if selection != "" {
		next.Selection = selection
	}
	if input != "" {
		next.Input = input
	}
	if ocr != "" {
		next.OCR = ocr
	}
	candidate := a.prefs
	candidate.Shortcuts = next
	if candidate.Validate() != nil {
		s.message = hotkey.ErrInvalid.Error()
		return
	}
	if a.hotkeys != nil {
		if err := a.applyBindings(candidate, kind == "ocr"); err != nil {
			s.cancelRecording()
			a.shortcutError = err.Error()
			expected := a.expectedBindings(a.prefs)
			if a.hotkeys.Active.Selection != expected.Selection || a.hotkeys.Active.Input != expected.Input {
				a.shortcutError = "快捷键无法设置，原组合也无法恢复，请换一个组合"
			}
			s.message, s.messageKind = a.shortcutError, kind
			a.refreshTray()
			return
		}
	}
	s.recording = ""
	s.message = ""
	a.settingsApplying = true
	a.prefs.Shortcuts = next
	a.refreshTray()
	s.draft = next
	a.persist(func(err error) {
		a.settingsApplying = false
		if err != nil {
			a.prefs.Shortcuts = old
			a.shortcutError = "快捷键未保存，已恢复原组合"
			if a.hotkeys != nil && a.restoreBindings() != nil {
				a.shortcutError = "快捷键未保存，原组合也无法恢复，请换一个组合"
			}
		} else {
			a.shortcutError = ""
		}
		if current := a.settings; current != nil {
			current.draft = a.prefs.Shortcuts
			current.messageKind = kind
			if err == nil {
				current.message = ""
			} else {
				current.message = a.shortcutError
			}
		}
		a.refreshTray()
	})
}

func conflictingShortcut(edited string, p config.Preferences) string {
	name, enabled := "划词翻译", p.SelectionEnabled
	if edited == "selection" {
		name, enabled = "输入翻译", p.InputEnabled
	}
	if !enabled {
		return "这组快捷键已设为" + name + "的快捷键（该功能已关闭），请换一个组合。"
	}
	return "这组快捷键已用于" + name + "，请换一个组合。"
}
