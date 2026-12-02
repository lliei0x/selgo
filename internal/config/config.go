package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const Version = 1

var ErrInvalid = errors.New("设置文件有问题，原文件已保留")
var ErrLoad = errors.New("无法读取设置，请检查文件是否可访问")
var ErrSave = errors.New("无法保存设置，请检查文件夹是否可写")

type Shortcuts struct {
	Selection string `json:"selection"`
	Input     string `json:"input"`
	OCR       string `json:"ocr"`
}
type Preferences struct {
	Version          int       `json:"version"`
	SelectionEnabled bool      `json:"selectionEnabled"`
	InputEnabled     bool      `json:"inputEnabled"`
	OCREnabled       bool      `json:"ocrEnabled"`
	SelectionButton  bool      `json:"selectionButton"`
	Appearance       string    `json:"appearance"`
	ThemeFamily      string    `json:"themeFamily"`
	CatppuccinDark   string    `json:"catppuccinDark"`
	RosePineDark     string    `json:"rosePineDark"`
	Font             string    `json:"font"`
	FontSize         string    `json:"fontSize"`
	Shortcuts        Shortcuts `json:"shortcuts"`
}

func Defaults() Preferences {
	return Preferences{Version: Version, SelectionEnabled: true, InputEnabled: true, OCREnabled: true, SelectionButton: true, Appearance: "system", ThemeFamily: "Claude", CatppuccinDark: "Mocha", RosePineDark: "Main", FontSize: "normal", Shortcuts: Shortcuts{Selection: "Alt+Z", Input: "Alt+X", OCR: "Alt+C"}}
}

func (p Preferences) FontScale() float32 {
	switch p.FontSize {
	case "large":
		return 1.2
	case "small":
		return 0.9
	default:
		return 1
	}
}

func (p Preferences) Validate() error {
	if p.Version != Version {
		return ErrInvalid
	}
	switch p.Appearance {
	case "system", "light", "dark":
	default:
		return ErrInvalid
	}
	switch p.ThemeFamily {
	case "Claude", "ChatGPT", "Catppuccin", "Rosé Pine", "Vercel", "Everforest":
	default:
		return ErrInvalid
	}
	if p.CatppuccinDark != "Mocha" && p.CatppuccinDark != "Frappé" && p.CatppuccinDark != "Macchiato" ||
		p.RosePineDark != "Main" && p.RosePineDark != "Moon" {
		return ErrInvalid
	}
	if len(p.Font) > 512 || strings.ContainsAny(p.Font, "\x00\r\n") {
		return ErrInvalid
	}
	switch p.FontSize {
	case "large", "normal", "small":
	default:
		return ErrInvalid
	}
	if len(p.Shortcuts.Selection) > 80 || len(p.Shortcuts.Input) > 80 || len(p.Shortcuts.OCR) > 80 {
		return ErrInvalid
	}
	selection, input := NormalizeShortcut(p.Shortcuts.Selection), NormalizeShortcut(p.Shortcuts.Input)

	if p.SelectionEnabled && selection == "" || p.InputEnabled && input == "" || p.SelectionEnabled && p.InputEnabled && selection == input {
		return ErrInvalid
	}
	if p.OCREnabled && NormalizeShortcut(p.Shortcuts.OCR) == "" {
		return ErrInvalid
	}
	return nil
}

type Store struct {
	Path     string
	mu       sync.Mutex
	revision uint64
	blocked  bool
}

func UserStore() (*Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, ErrLoad
	}
	return &Store{Path: filepath.Join(dir, "selgo", "config.json")}, nil
}

func (s *Store) Load() (Preferences, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := Defaults()
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		s.blocked = false
		return p, true, nil
	}
	if err != nil {
		s.blocked = true
		return p, false, ErrLoad
	}
	if len(data) > 64<<10 || !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) || json.Unmarshal(data, &p) != nil {
		s.blocked = true
		return Defaults(), false, ErrInvalid
	}

	switch p.ThemeFamily {
	case "Absolutely":
		p.ThemeFamily = "Claude"
	case "GitHub":
		p.ThemeFamily = "Vercel"
	}
	if p.Validate() != nil {
		s.blocked = true
		return Defaults(), false, ErrInvalid
	}
	s.blocked = false
	return p, false, nil
}
func (s *Store) Save(p Preferences, revision uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.blocked {
		return ErrInvalid
	}
	if revision < s.revision {
		return nil
	}
	if err := p.Validate(); err != nil {
		return err
	}
	if err := s.write(p); err != nil {
		return ErrSave
	}
	s.revision = revision
	return nil
}
func (s *Store) write(p Preferences) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(s.Path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path)
}
func (s *Store) Restore() (Preferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if source, err := os.Open(s.Path); err == nil {
		defer source.Close()
		backup, err := os.CreateTemp(filepath.Dir(s.Path), "config-invalid-*.json")
		if err != nil {
			return Defaults(), ErrSave
		}
		_, copyErr := io.Copy(backup, source)
		syncErr := backup.Sync()
		closeErr := backup.Close()
		sourceErr := source.Close()
		if copyErr != nil || syncErr != nil || closeErr != nil || sourceErr != nil {
			return Defaults(), ErrSave
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Defaults(), ErrSave
	}
	p := Defaults()
	if err := s.write(p); err != nil {
		return p, ErrSave
	}
	s.blocked = false
	s.revision = 0
	return p, nil
}
