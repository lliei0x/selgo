package hotkey

import (
	"errors"

	"selgo/internal/config"
)

var ErrBinding = errors.New("这个快捷键无法使用，请换一个组合")
var ErrInvalid = errors.New("请使用含 Ctrl、Alt 或系统键的组合，避开复制、粘贴等常用快捷键")

type Backend interface {
	Register(string, func()) error
	Unregister(string)
}
type Manager struct {
	Backend          Backend
	Active           config.Shortcuts
	Selection, Input func()
}

func Normalize(text string) string {
	return config.NormalizeShortcut(text)
}
func Validate(keys config.Shortcuts) (config.Shortcuts, error) {
	keys.Selection = Normalize(keys.Selection)
	keys.Input = Normalize(keys.Input)
	if keys.Selection == "" || keys.Input == "" || keys.Selection == keys.Input {
		return keys, ErrInvalid
	}
	return keys, nil
}
func (m *Manager) clear() {
	if m.Active.Selection != "" {
		m.Backend.Unregister(m.Active.Selection)
	}
	if m.Active.Input != "" {
		m.Backend.Unregister(m.Active.Input)
	}
	m.Active = config.Shortcuts{}
}
func (m *Manager) bind(keys config.Shortcuts) bool {
	good := true
	if keys.Selection != "" && keys.Selection != m.Active.Selection {
		if err := m.Backend.Register(keys.Selection, m.Selection); err != nil {
			good = false
		} else {
			m.Active.Selection = keys.Selection
		}
	}
	if keys.Input != "" && keys.Input != m.Active.Input {
		if err := m.Backend.Register(keys.Input, m.Input); err != nil {
			good = false
		} else {
			m.Active.Input = keys.Input
		}
	}
	return good
}

func (m *Manager) releaseChanged(next config.Shortcuts) {
	if m.Active.Selection != "" && m.Active.Selection != next.Selection {
		m.Backend.Unregister(m.Active.Selection)
		m.Active.Selection = ""
	}
	if m.Active.Input != "" && m.Active.Input != next.Input {
		m.Backend.Unregister(m.Active.Input)
		m.Active.Input = ""
	}
}

func (m *Manager) Apply(keys config.Shortcuts) error {
	return m.ApplyEnabled(keys, true, true)
}

func (m *Manager) ApplyEnabled(keys config.Shortcuts, selection, input bool) error {
	next := config.Shortcuts{}
	if selection {
		next.Selection = Normalize(keys.Selection)
		if next.Selection == "" {
			return ErrInvalid
		}
	}
	if input {
		next.Input = Normalize(keys.Input)
		if next.Input == "" {
			return ErrInvalid
		}
	}
	if selection && input && next.Selection == next.Input {
		return ErrInvalid
	}
	if next == m.Active {
		return nil
	}
	old := m.Active
	m.releaseChanged(next)
	if m.bind(next) {
		return nil
	}
	m.releaseChanged(old)
	m.bind(old)
	return ErrBinding
}
func (m *Manager) Close() { m.clear() }
