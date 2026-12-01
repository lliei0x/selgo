package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func TestClearCancelsQueryAndStartsFreshUndoHistory(t *testing.T) {
	q := designQuery(testApp(), "input", "empty")
	q.session = translate.NewSession(journeyTranslator{})
	defer q.dispose()
	tt := ui.NewTester(q.view, 320, 128)
	tt.Type("before")
	if err := tt.Click("置顶窗口"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("清空输入"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if q.text != "" || q.loading || !q.pinned || !tt.Focused("要翻译的文字") {
		t.Fatal("clear restored draft, lost pin or lost focus", q.text)
	}
	if _, ok := tt.Access("复制译文"); ok {
		t.Fatal("empty editor retained copy")
	}
	tt.Type("after")
	tt.Key(ui.Cmd, ui.KeyZ)
	if q.text != "" {
		t.Fatal("new typing did not have its own undo history", q.text)
	}
	tt.Compose("候选", 1)
	if _, ok := tt.Access("清空输入"); ok || !q.composing {
		t.Fatal("clear exposed during composition")
	}
}

func TestSelectionButtonUsesCompactStandardControl(t *testing.T) {
	a := testApp()
	options := selectionButtonOptions()
	if options.Width != 22 || options.Height != 22 || !options.Transparent || !options.DisableShadow || !options.Frameless || options.CornerRadius != 0 {
		t.Fatal("selection window must contain only the 22px icon", options)
	}
	tt := ui.NewTester(a.selectionButtonView, selectionButtonWidth, selectionButtonHeight)
	button, ok := tt.AccessByRole(ui.RoleButton, "翻译所选文字")
	if !ok || button.Disabled || button.Bounds.X < 0 || button.Bounds.Y < 0 || button.Bounds.X+button.Bounds.W > selectionButtonWidth || button.Bounds.Y+button.Bounds.H > selectionButtonHeight {
		t.Fatal("selection button does not fit its compact window", button)
	}
	for _, text := range tt.Texts() {
		if text == "译" {
			t.Fatal("selection button retained the coarse single-character face")
		}
	}
	if dir := os.Getenv("SELGO_COMPACT_RENDER_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		file, err := os.Create(filepath.Join(dir, "selection-button.png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(file, tt.Image())
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSelectionButtonRendersOnlyIcon(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, scale := range []float32{1, 2} {
			a := testApp()
			a.systemDark = dark
			tt := ui.NewTester(a.selectionButtonView, 22, 22)
			tt.SetScale(scale)
			reference := ui.Render(func(c *ui.Context) {
				c.Root().Background(ui.Transparent)
				ui.Image(c, a.selectionLogo).Size(22, 22)
			}, 22, 22, scale)
			for _, hover := range []bool{false, true} {
				if hover {
					tt.Move(11, 11)
				}
				actual := tt.Image()
				if actual.Bounds() != reference.Bounds() {
					t.Fatal("icon window size changed", actual.Bounds())
				}
				for y := 0; y < actual.Bounds().Dy(); y++ {
					for x := 0; x < actual.Bounds().Dx(); x++ {
						if actual.RGBAAt(x, y) != reference.RGBAAt(x, y) {
							t.Fatalf("extra button decoration at (%d,%d), dark=%v scale=%g hover=%v", x, y, dark, scale, hover)
						}
					}
				}
			}
		}
	}
}

func TestCardPreviewKeepsDefinitionContrastWithoutEnablingAudio(t *testing.T) {
	a := testApp()
	page := previewPage()
	preview, plays := false, 0
	view := func(c *ui.Context) {
		a.theme(c)
		ui.Column(c).Fill().Background(c.Theme().Surface).Disabled(preview).DimDisabled(false).Children(func() {
			testCard(c, page, cardActions{Audio: func(string, string) { plays++ }}, nil)
		})
	}
	tt := ui.NewTester(view, 360, 240)
	label := page.Result.Dictionary.Groups[0].Meanings[0]
	textRect, ok := tt.Find(label)
	if !ok {
		t.Fatal("definition missing")
	}
	live := tt.Image()
	live.Pix = append([]byte(nil), live.Pix...)
	preview = true
	tt.Frame()
	if voice, ok := tt.Access("播放美式发音"); !ok || !voice.Disabled {
		t.Fatal("preview enabled the audio action", voice)
	}
	sample := tt.Image()
	for y := int(math.Ceil(float64(textRect.Y))); y < int(textRect.Y+textRect.H); y++ {
		for x := int(math.Ceil(float64(textRect.X))); x < int(textRect.X+textRect.W); x++ {
			if live.RGBAAt(x, y) != sample.RGBAAt(x, y) {
				t.Fatal("preview dimmed definition text", x, y)
			}
		}
	}
	_ = tt.Click("播放美式发音")
	if plays != 0 {
		t.Fatal("preview invoked audio")
	}
}

func TestCompactInputResultRemainsReachableNearScreenEdge(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		for _, height := range []int{120, 180, 240} {
			t.Run(fmt.Sprintf("scale-%g-height-%d", scale, height), func(t *testing.T) {
				a := testApp()
				a.system.TextScale = scale
				text := strings.Repeat("输入很长也不遮挡译文。", 20)
				page := newPage(1, text)
				page.Result = translate.Result{Kind: translate.TranslationKind, Text: strings.Repeat("The complete translation remains scrollable. ", 40)}
				q := &queryWindow{app: a, mode: translate.Input, text: text, lastInput: text, page: page}
				var resultBounds ui.Rect
				var lineHeight float32
				tt := ui.NewTester(func(c *ui.Context) {
					q.view(c)
					resultBounds = page.Scroll.Bounds(c)
					lineHeight = inputLineHeight(c)
				}, 380, height)
				for _, key := range []ui.Key{ui.KeyHome, ui.KeyEnd} {
					tt.Key(ui.Cmd, key)
					input, ok := tt.Access("要翻译的文字")
					caret, visible := tt.TextCaret()
					if !ok || !visible || input.Bounds.H-9 < lineHeight-0.1 || caret.Y < input.Bounds.Y+3 || caret.Y+caret.H > input.Bounds.Y+input.Bounds.H-3 || caret.Y < 0 || caret.Y+caret.H > float32(height) {
						t.Fatal("input first or last line is clipped", key, input.Bounds, caret, lineHeight)
					}
				}
				renderInputReview(t, tt, fmt.Sprintf("input-start-scale-%g-height-%d", scale, height))

				q.contentScroll.Y = math.MaxFloat32
				tt.Frame()
				copy, ok := tt.Find("复制译文")
				if !ok || copy.H < 29.9 || copy.Y < 0 || copy.Y+copy.H > float32(height) || resultBounds.H < lineHeight-0.1 || resultBounds.Y < 0 || resultBounds.Y+resultBounds.H > float32(height) {
					t.Fatal("result or copy left available work area", copy, resultBounds, lineHeight)
				}
				tt.Scroll(180, resultBounds.Y+4, 0, 20000)
				if page.Scroll.Y <= 0 || page.Scroll.Y != page.Scroll.MaxY {
					t.Fatal("result is not scrollable in capped work area")
				}
				renderInputReview(t, tt, fmt.Sprintf("input-result-scale-%g-height-%d", scale, height))
			})
		}
	}
}

func renderInputReview(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("SELGO_REVIEW_RENDER_DIR"); dir != "" {
		file, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(file, tt.Image())
		closeErr := file.Close()
		if err != nil || closeErr != nil {
			t.Fatal("render failed", err, closeErr)
		}
	}
}

func TestInputResizePreservesEditorCompositionAndFocus(t *testing.T) {
	a := testApp()
	a.system.TextScale = 2
	q := &queryWindow{app: a, mode: translate.Input, page: newPage(1, ""), session: translate.NewSession(journeyTranslator{})}
	defer q.dispose()
	tt := ui.NewTester(q.view, 380, 300)
	tt.Compose("候选文字", 2)
	before := q.text
	for _, height := range []int{120, 240, 180, 300} {
		tt.SetSize(380, height)
		tt.Frame()
		input, ok := tt.Access("要翻译的文字")
		if !ok || !input.Focused || !q.composing || q.text != before {
			t.Fatal("resizing rebuilt the editor or lost its composition", height, input, q.composing)
		}
	}
}

func TestCompactLongHeadwordAndMeaningRemainReachableAtScreenEdge(t *testing.T) {
	a := testApp()
	a.system.TextScale = 2
	page := previewPage()
	word := "pneumonoultramicroscopicsilicovolcanoconiosis"
	page.Result.Dictionary.Headword = word
	meaning := strings.Repeat("完整释义仍可滚动阅读。", 30)
	page.Result.Dictionary.Groups[0].Meanings = []string{meaning}
	page.Result.Dictionary.Tags = nil
	q := &queryWindow{app: a, mode: translate.Selection, page: page}
	tt := ui.NewTester(q.view, 360, 140)
	pin, _ := tt.Find("置顶窗口")
	copy, _ := tt.Find("复制全部释义")
	if !tt.HasText(word) || !tt.HasText(meaning) || copy.Y <= pin.Y || copy.X != pin.X {
		t.Fatal("missing long card content or rail")
	}
	if err := tt.Click("词典释义"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnd)
	if page.Scroll.Y <= 0 || page.Scroll.Y != page.Scroll.MaxY {
		t.Fatal("last definition is unreachable", page.Scroll)
	}
	tt.Key(0, ui.KeyHome)
	if page.Scroll.Y != 0 {
		t.Fatal("cannot return to word")
	}
	after, _ := tt.Find("复制全部释义")
	if copy != after {
		t.Fatal("scroll displaced copy", copy, after)
	}
	renderInputReview(t, tt, "large-word-at-edge")
}

func TestCompactPopupPreferredSizeAndRender(t *testing.T) {
	for _, spec := range []struct {
		name                     string
		input, empty, long, dark bool
		scale                    float64
	}{
		{"card", false, false, false, false, 1},
		{"card-dark", false, false, false, true, 1},
		{"card-large", false, false, false, false, 2},
		{"card-long", false, false, true, false, 1},
		{"input-empty", true, true, false, false, 1},
		{"input", true, false, false, false, 1},
		{"input-dark", true, false, false, true, 1},
		{"input-large", true, false, false, false, 2},
		{"input-long", true, false, true, false, 1},
	} {
		t.Run(spec.name, func(t *testing.T) {
			a := testApp()
			a.system.TextScale = spec.scale
			if spec.dark {
				a.prefs.Appearance = "dark"
			}
			q := &queryWindow{app: a, mode: translate.Selection, page: previewPage()}
			width := 360
			if spec.input {
				width = 380
				q.mode = translate.Input
				q.text = "好的设计，让人一眼就知道接下来可以做什么。"
				if spec.long {
					q.text = strings.Repeat(q.text, 30)
				}
				if spec.empty {
					q.text = ""
				}
				q.lastInput = q.text
				q.page = newPage(1, q.text)
				if !spec.empty {
					result := "Good design makes the next step clear."
					if spec.long {
						result = strings.Repeat(result+" ", 100)
					}
					q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: result}
				}
			} else if spec.long {
				q.page.Result.Dictionary.Groups[0].Meanings = []string{strings.Repeat("完整释义不折叠、不截断，可以继续滚动阅读。", 100)}
			}
			height := measuredQueryHeight(q, width)
			tt := ui.NewTester(q.view, width, height)
			if spec.empty && height != 68 {
				t.Fatal("empty input is not compact", height)
			}
			if !spec.long && spec.scale == 1 && height > 300 {
				t.Fatal("short content uses excessive height", height)
			}
			if !spec.empty {
				label := "复制全部释义"
				if spec.input {
					label = "复制译文"
				}
				copy, ok := tt.Find(label)
				if !ok || copy.Y < 0 || copy.Y+copy.H > float32(height) {
					t.Fatal("copy not reachable at requested height", copy)
				}
				if !spec.input && !spec.long {
					tt.Scroll(float32(width)/2, float32(height)/2, 0, 10000)
					if q.page.Scroll.Y > 2 {
						t.Fatal("short card needs unexpected scrolling at preferred size", height, q.page.Scroll.Y)
					}
				}
			}
			if dir := os.Getenv("SELGO_COMPACT_RENDER_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				file, err := os.Create(filepath.Join(dir, spec.name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(file, tt.Image())
				file.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
