package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func BenchmarkInputCaretPaint(b *testing.B) {
	a := testApp()
	text := strings.Repeat("译", 3000)
	result := translate.Result{Kind: translate.TranslationKind, Text: strings.Repeat("Long translated text for scroll performance. ", 120)}
	builds := 0
	focusedEditor := func() *ui.Tester {
		q := &queryWindow{app: a, mode: translate.Input, text: text, lastInput: text, page: newPage(1, text)}
		q.page.Result = result
		tt := ui.NewTesterWith(func(c *ui.Context) {
			builds++
			q.view(c)
		}, 380, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
		if err := tt.Click("要翻译的文字"); err != nil {
			b.Fatal(err)
		}
		return tt
	}
	tt := focusedEditor()
	start := tt.Now()
	b.ReportAllocs()
	for b.Loop() {

		if tt.Now().Sub(start) >= 25*time.Second {
			b.StopTimer()
			tt = focusedEditor()
			start = tt.Now()
			b.StartTimer()
		}
		before := builds
		tt.Advance(530 * time.Millisecond)
		if builds == before {
			b.Fatal("推进光标定时器后没有绘制新帧")
		}
	}
}

func BenchmarkView(b *testing.B) {
	for _, name := range []string{"settings_general", "settings_appearance", "dictionary", "dictionary_long", "translation_long", "translation_scroll", "translation_long_source", "appearance_scale200"} {
		b.Run(name, func(b *testing.B) {
			a := testApp()
			s := &settingsWindow{app: a, tab: "general", draft: a.prefs.Shortcuts}
			if strings.Contains(name, "appearance") {
				s.tab = "appearance"
			}
			if name == "appearance_scale200" {
				a.system.TextScale = 2
			}
			view, width, height := s.view, 920, 730
			page := previewPage()
			if name == "dictionary_long" {
				page.Result.Dictionary.Groups = nil
				for i := 0; i < 12; i++ {
					page.Result.Dictionary.Groups = append(page.Result.Dictionary.Groups, translate.SenseGroup{POS: fmt.Sprintf("group %d", i), Meanings: []string{strings.Repeat("长释义包含完整翻译和示例。", 40), "短释义"}})
				}
			}
			if name == "translation_long_source" {
				page.Query = strings.Repeat("Long source passage. ", 140)
			}
			if strings.HasPrefix(name, "translation") {
				page.Result = translate.Result{Kind: translate.TranslationKind, Text: strings.Repeat("Long translated text for scroll performance. ", 120), Source: "微软翻译（Edge 接口）"}
			}
			if strings.HasPrefix(name, "dictionary") || strings.HasPrefix(name, "translation") {
				width, height = 460, 540
				view = func(c *ui.Context) {
					a.theme(c)
					ui.Column(c).Fill().Background(c.Theme().Background).Children(func() {
						testCard(c, page, cardActions{}, func() {})
					})
				}
			}
			tt := ui.NewTester(view, width, height)
			for i := 0; i < 10; i++ {
				tt.Frame()
			}
			b.ReportAllocs()
			step := 0
			for b.Loop() {
				if name == "translation_scroll" {
					page.Scroll.Y = float32((step % 100) * 15)
					step++
				}
				tt.Frame()
			}
		})
	}
}
