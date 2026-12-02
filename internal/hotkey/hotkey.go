package hotkey

import (
	"errors"
	"fmt"

	"selgo/internal/config"
)

var ErrBinding = errors.New("这个快捷键无法使用，请换一个组合")
var ErrInvalid = errors.New("请使用含 Ctrl、Alt 或系统键的组合，避开复制、粘贴等常用快捷键")
var ErrOCRBinding = errors.New("框选查译快捷键无法注册")

type Backend interface {
	Register(string, func()) error
	Unregister(string)
}
type Manager struct {
	Backend               Backend
	Active                config.Shortcuts
	Selection, Input, OCR func()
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
	m.releaseChanged(config.Shortcuts{})
}
func (m *Manager) bind(keys config.Shortcuts) error {
	var failed error
	for _, binding := range []struct {
		key    string
		active *string
		action func()
		ocr    bool
	}{{keys.Selection, &m.Active.Selection, m.Selection, false}, {keys.Input, &m.Active.Input, m.Input, false}, {keys.OCR, &m.Active.OCR, m.OCR, true}} {
		if binding.key != "" && binding.key != *binding.active {
			if err := m.Backend.Register(binding.key, binding.action); err != nil {
				if failed == nil && binding.ocr {
					failed = ocrConflict(binding.key)
				} else if failed == nil {
					failed = ErrBinding
				}
			} else {
				*binding.active = binding.key
			}
		}
	}
	return failed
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
	if m.Active.OCR != "" && m.Active.OCR != next.OCR {
		m.Backend.Unregister(m.Active.OCR)
		m.Active.OCR = ""
	}
}

func (m *Manager) Apply(keys config.Shortcuts) error {
	return m.ApplyEnabled(keys, true, true)
}

func (m *Manager) ApplyEnabled(keys config.Shortcuts, selection, input bool) error {
	return m.ApplyFeatures(keys, selection, input, false)
}

func ocrConflict(key string) error {
	return fmt.Errorf("%w（%s 已被占用），请换一个组合", ErrOCRBinding, key)
}

func EnabledKeys(keys config.Shortcuts, selection, input, ocr bool) config.Shortcuts {
	var next config.Shortcuts
	if selection {
		next.Selection = Normalize(keys.Selection)
	}
	if input {
		next.Input = Normalize(keys.Input)
	}
	if ocr {
		next.OCR = Normalize(keys.OCR)
	}
	return next
}

func (m *Manager) ApplyFeatures(keys config.Shortcuts, selection, input, ocr bool) error {
	_, err := m.applyFeatures(keys, selection, input, ocr, true)
	return err
}

func (m *Manager) ApplyOptionalOCR(keys config.Shortcuts, selection, input, ocr bool) (warning, err error) {
	return m.applyFeatures(keys, selection, input, ocr, false)
}

func (m *Manager) applyFeatures(keys config.Shortcuts, selection, input, ocr, requireOCR bool) (warning, err error) {
	next := EnabledKeys(keys, selection, input, ocr)
	if selection && next.Selection == "" || input && next.Input == "" || ocr && next.OCR == "" ||
		selection && input && next.Selection == next.Input {
		return nil, ErrInvalid
	}
	if ocr && (next.OCR == next.Selection || next.OCR == next.Input) {
		warning = ocrConflict(next.OCR)
		if requireOCR {
			return nil, warning
		}
		next.OCR = ""
	}
	if next == m.Active {
		return warning, nil
	}
	old := m.Active
	m.releaseChanged(next)
	if err := m.bind(next); err != nil {
		if !requireOCR && errors.Is(err, ErrOCRBinding) {
			return err, nil
		}
		m.releaseChanged(old)
		_ = m.bind(old)
		return nil, err
	}
	return warning, nil
}
func (m *Manager) Close() { m.clear() }
