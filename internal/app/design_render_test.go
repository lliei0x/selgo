package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func TestRenderProductStates(t *testing.T) {
	dir := os.Getenv("SELGO_PRODUCT_RENDER_DIR")
	for _, spec := range []struct {
		name   string
		w, h   int
		scale  float64
		dark   bool
		accent string
	}{
		{"general-min", 600, 440, 1, false, ""}, {"general-large", 600, 440, 2, false, ""},
		{"appearance-min", 600, 440, 1, false, ""}, {"appearance-dark", 920, 730, 1, true, ""},
		{"appearance-large", 600, 440, 2, false, ""}, {"selection-error", 340, 180, 1, false, ""},
		{"input-empty", 380, 0, 1, false, ""}, {"input-result", 380, 0, 1, false, ""}, {"input-dark", 380, 0, 1, true, ""},
		{"input-claude", 380, 0, 1, false, "Claude"}, {"input-long", 380, 0, 1, false, ""},
		{"input-min", 340, 300, 1, false, ""}, {"input-large", 340, 300, 2, false, ""},
		{"input-limit", 340, 300, 1, false, ""}, {"network-error", 340, 300, 1, false, ""},
		{"dictionary-short", 360, 0, 1, false, ""}, {"dictionary-claude", 360, 0, 1, false, "Claude"},
		{"dictionary-long", 360, 0, 1, false, ""}, {"dictionary-large", 340, 450, 2, false, ""},
		{"audio-error", 360, 0, 1, false, ""},
		{"dictionary-details", 340, 600, 1, false, ""}, {"dictionary-details-large", 340, 600, 2, false, ""},
	} {
		t.Run(spec.name, func(t *testing.T) {
			a := testApp()
			if dir != "" {
				for _, family := range ui.FontFamilies() {
					a.fontSet[family.Name] = true
				}
			}
			a.system.TextScale = spec.scale
			a.systemDark = spec.dark
			if spec.accent != "" {
				a.prefs.ThemeFamily = spec.accent
			}
			s := &settingsWindow{app: a, tab: "general", draft: a.prefs.Shortcuts}
			view := s.view
			var popup *queryWindow
			if strings.HasPrefix(spec.name, "appearance") {
				s.tab = "appearance"
			}
			if spec.name == "selection-error" {
				q := &queryWindow{app: a, mode: translate.Selection, page: newPage(1, ""), errorKind: "selection", errorText: "无法读取这个应用中选中的文字。"}
				view, popup = q.view, q
			}
			if strings.HasPrefix(spec.name, "input") || spec.name == "network-error" {
				query := "你好，世界"
				p := newPage(1, query)
				p.Result = translate.Result{Kind: translate.TranslationKind, Text: "Hello, world.", Source: "微软翻译（Edge 接口）"}
				q := &queryWindow{app: a, mode: translate.Input, text: query, lastInput: query, page: p}
				if spec.name == "input-empty" {
					q.text, q.lastInput = "", ""
					q.page = newPage(1, "")
				}
				if spec.name == "input-long" {
					q.text = strings.Repeat("好的设计，让人一眼就知道接下来可以做什么。", 30)
					q.lastInput, q.page.Query = q.text, q.text
					q.page.Result.Text = strings.Repeat("Good design makes the next step clear. ", 60)
				}
				if spec.name == "input-limit" {
					q.text = strings.Repeat("字", 3001)
					q.session = translate.NewSession(journeyTranslator{})
					defer q.dispose()
					q.inputChanged()
				}
				if spec.name == "network-error" {
					q.errorText = translate.ErrNetwork.Error()
					q.errorKind = "network"
				}
				view = q.view
				popup = q
			}
			if strings.HasPrefix(spec.name, "dictionary") || spec.name == "audio-error" {
				p := previewPage()
				if spec.name == "dictionary-long" || spec.name == "dictionary-large" {
					p.Result.Dictionary.Headword = "pneumonoultramicroscopicsilicovolcanoconiosis"
					p.Result.Dictionary.UK = strings.Repeat("ɪ", 70)
					p.Result.Dictionary.Groups[0].Meanings = append(p.Result.Dictionary.Groups[0].Meanings, strings.Repeat("完整释义需要换行显示。", 24))
				}
				if strings.HasPrefix(spec.name, "dictionary-details") {
					p = previewPage()
					p.Result.Dictionary.Forms = []translate.WordForm{{Name: "复数", Word: strings.Repeat("longwordform", 6)}}
					p.Result.Dictionary.Related = []translate.RelatedWord{{Word: strings.Repeat("longrelatedword", 6), Meaning: "同一词条的第一种释义"}, {Word: strings.Repeat("longrelatedword", 6), Meaning: "同一词条的第二种释义"}}
				}
				q := &queryWindow{app: a, mode: translate.Selection, page: p}
				if spec.name == "audio-error" {
					q.audioError = "发音暂时无法播放"
					q.audioURL = "preview"
				}
				view = q.view
				popup = q
			}
			if spec.h == 0 && popup != nil {
				spec.h = measuredQueryHeight(popup, spec.w)
			}
			tt := ui.NewTester(view, spec.w, spec.h)
			if spec.name == "dictionary-details-large" {
				tt.Scroll(170, 300, 0, 600)
			}
			if len(tt.Texts()) == 0 {
				t.Fatal("empty view")
			}
			if dir != "" {
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				f, err := os.Create(filepath.Join(dir, spec.name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
