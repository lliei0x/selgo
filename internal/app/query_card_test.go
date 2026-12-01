package app

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func TestDictionarySenseNumbersAtStableWidth(t *testing.T) {
	page := newPage(1, "fortune")
	d := &translate.Dictionary{Headword: "fortune", Groups: []translate.SenseGroup{{POS: "n.", Meanings: []string{"财富；大笔财产", "运气；机遇", "命运；前途"}}}}
	page.Result = translate.Result{Kind: translate.DictionaryKind, Dictionary: d}
	q := &queryWindow{app: testApp(), mode: translate.Selection, page: page}
	tt := ui.NewTester(q.view, queryWidth, 170)
	first, ok := tt.Find("1.")
	last, lastOK := tt.Find("3.")
	if !ok || !lastOK || !tt.HasText("2.") || last.X != first.X || last.Y <= first.Y {
		t.Fatal("multiple definitions lost their ordered gutter", first, last)
	}
	savePolishFrame(t, tt, "fortune")
	d.Headword = "wife"
	d.Tags = []string{"CET4"}
	d.Forms = []translate.WordForm{{Name: "复数", Word: "wives"}}
	d.Groups[0].Meanings = []string{"妻子"}
	tt.SetSize(queryWidth, 100)
	tt.Frame()
	if tt.HasText("1.") || tt.HasText("复制释义") {
		t.Fatal("single meaning retained the numbered footer", tt.Texts())
	}
	copy, ok := tt.AccessByRole(ui.RoleButton, "复制全部释义")
	if !ok || copy.Disabled || !tt.HasText("妻子") {
		t.Fatal("short definition or header copy missing", copy)
	}
	savePolishFrame(t, tt, "wife")
}

func TestQueryCopyFailurePreservesResultAndRequiresSuccessfulWrite(t *testing.T) {
	page := previewPage()
	page.Original = true
	page.Scroll.Y = 83
	q := &queryWindow{app: testApp(), page: page, copied: true}
	q.copyWith(func(text string) error {
		if text != "serendipity\n名词 意外发现美好事物的运气；机缘巧合" {
			t.Fatal("copy and displayed POS differ", text)
		}
		return errors.New("clipboard busy")
	})
	if q.copied || q.copyError == "" || q.errorText != "" || q.page != page || page.Scroll.Y != 83 || !page.Original {
		t.Fatal("failed write hid the result or reported success")
	}
	tt := ui.NewTester(q.view, 460, 540)
	if !tt.HasText("serendipity") || !tt.HasText("复制失败") || tt.HasText("已复制") {
		t.Fatal("copy failure was not shown beside the preserved result")
	}
	q.copyWith(func(string) error { return nil })
	tt.Frame()
	button, ok := tt.AccessByRole(ui.RoleButton, "已复制")
	if !q.copied || q.copyError != "" || !ok || button.Disabled {
		t.Fatal("successful retry did not replace failure feedback")
	}
	q.loading = true
	q.copyWith(func(string) error { t.Fatal("loading result must not be copied"); return nil })
}

func TestAudioFailurePreservesPageAndRejectsOldCompletion(t *testing.T) {
	page := previewPage()
	page.Original = true
	page.Scroll.Y = 83
	q := &queryWindow{app: testApp(), session: translate.NewSession(nil), page: page}
	first, firstVersion := q.beginAudio("英式", "first")
	current, currentVersion := q.beginAudio("美式", "current")
	if first.Err() == nil || !q.audioLoading || q.audioVoice != "美式" || q.audioURL != "current" {
		t.Fatal("new pronunciation did not cancel the old request")
	}
	q.completeAudio(first, firstVersion, nil, translate.ErrAudio)
	if !q.audioLoading || q.audioError != "" {
		t.Fatal("old pronunciation replaced current feedback")
	}
	q.completeAudio(current, currentVersion, nil, translate.ErrAudio)
	if q.audioLoading || q.audioError == "" || q.errorText != "" || q.page != page || page.Scroll.Y != 83 || !page.Original {
		t.Fatal("pronunciation failure changed the dictionary or reading state")
	}
	q.dispose()
	q.completeAudio(current, currentVersion, nil, translate.ErrAudio)
	if q.audioError != "" || q.audioVoice != "" || q.audioURL != "" || q.audioLoading || q.page != nil {
		t.Fatal("closed pronunciation retained or restored feedback")
	}
}

func TestCardPronunciationRetryInvokesOnlyFailedAudio(t *testing.T) {
	page := previewPage()
	requested := ""
	lookupCount, copyCount := 0, 0
	voiceURL := page.Result.Dictionary.USAudio
	actions := cardActions{
		AudioVoice: "美式", AudioURL: voiceURL, AudioError: translate.ErrAudio.Error(),
		Audio:  func(_ string, url string) { requested = url },
		Lookup: func(string) { lookupCount++ },
	}
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			testCard(c, page, actions, func() { copyCount++ })
		})
	}
	tt := ui.NewTester(view, 460, 540)
	if !tt.HasText("意外发现美好事物") || !tt.HasText("发音暂时不可用") {
		t.Fatal("pronunciation failure hid definitions")
	}
	if info, ok := tt.Access("播放美式发音"); !ok || info.Role != ui.RoleButton {
		t.Fatal("pronunciation lacks an explicit accessible label")
	}
	if err := tt.Click("重试发音"); err != nil {
		t.Fatal(err)
	}
	if requested != voiceURL || lookupCount != 0 || copyCount != 0 {
		t.Fatal("pronunciation retry invoked another operation")
	}
	actions.AudioLoading, actions.AudioError = true, ""
	tt.Frame()
	if loading, ok := tt.Access("正在加载美式发音"); !ok || !loading.Disabled || tt.HasText("正在加载发音") || tt.HasText("重试发音") {
		t.Fatal("loading feedback did not stay inside the pronunciation control", loading)
	}
}

func TestAudioLoadingKeepsCardHeightStable(t *testing.T) {
	page := previewPage()
	q := &queryWindow{app: testApp(), mode: translate.Selection, page: page}
	idle := measuredQueryHeight(q, 320)
	q.audioVoice, q.audioURL = "美式", page.Result.Dictionary.USAudio
	q.audioLoading = true
	height := measuredQueryHeight(q, 320)
	if height != idle {
		t.Fatalf("pronunciation loading resized the card: idle=%v loading=%v", idle, height)
	}
}

func TestAmericanAudioHeaderKeepsTargetStableWithSharedURL(t *testing.T) {
	page := previewPage()
	page.Result.Dictionary.UKAudio = page.Result.Dictionary.USAudio
	actions := cardActions{Audio: func(string, string) {}}
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			testCard(c, page, actions, nil)
		})
	}
	tt := ui.NewTester(view, 360, 240)
	before, ok := tt.Access("播放美式发音")
	if !ok || before.Disabled {
		t.Fatal("American pronunciation missing", before)
	}
	if _, ok := tt.Access("播放英式发音"); ok {
		t.Fatal("British pronunciation is still exposed")
	}
	actions.AudioVoice, actions.AudioURL, actions.AudioLoading = "美式", page.Result.Dictionary.USAudio, true
	tt.Frame()
	after, ok := tt.Access("正在加载美式发音")
	if !ok || !after.Disabled || before.Bounds != after.Bounds {
		t.Fatal("loading moved the pronunciation target", before, after)
	}
}

func TestQueryValidationHasRelevantRecoveryAndInputEditsClearError(t *testing.T) {
	for _, mode := range []translate.Mode{translate.Input, translate.Selection} {
		t.Run(string(mode), func(t *testing.T) {
			text := strings.Repeat("a", 3001)
			q := &queryWindow{app: testApp(), session: translate.NewSession(nil), mode: mode, text: text, lastInput: text}
			defer q.dispose()
			q.request(text, 0)
			tt := ui.NewTester(q.view, 460, 540)
			if q.errorKind != "validation" || !tt.HasText("3,000 个字符") || tt.HasText("重试翻译") || tt.HasText("KiB") {
				t.Fatal("excessive input was treated as a retryable service failure")
			}
			if mode == translate.Selection && !tt.HasText("缩小选区") {
				t.Fatal("selection recovery does not explain how to change the source")
			}
			q.text = "shorter input"
			q.inputChanged()
			if q.errorKind != "" || q.errorText != "" || !q.loading || q.page.Query != q.text {
				t.Fatal("editing the input did not resume translation")
			}

			q.dispose()
		})
	}
	q := &queryWindow{app: testApp(), session: translate.NewSession(nil), mode: translate.Selection, page: newPage(1, "")}
	defer q.dispose()
	q.errorKind, q.errorText = "selection", "未检测到选中文字"
	tt := ui.NewTester(q.view, 460, 540)
	if tt.HasText("重试翻译") || !tt.HasText("未检测到选中文字") {
		t.Fatal("selection acquisition was treated as a service failure")
	}
	q.mode = translate.Input
	q.page = newPage(2, "hello world")
	q.errorKind, q.errorText = "network", translate.ErrNetwork.Error()
	tt.Frame()
	if !tt.HasText("重试翻译") {
		t.Fatal("service failure lost its retry action")
	}
	q.text, q.composing = "新的输入", true
	q.inputChanged()
	if q.errorKind != "" || q.errorText != "" || q.loading {
		t.Fatal("IME composition kept obsolete failure feedback")
	}
}

func TestCardTranslationOriginalAndCompleteDefinitionScroll(t *testing.T) {
	a := testApp()
	page := newPage(1, "Original selected sentence.")
	page.Result = translate.Result{Kind: translate.TranslationKind, Text: "句子译文", Source: "微软翻译（Edge 接口）"}
	view := func(c *ui.Context) {
		a.theme(c)
		ui.Column(c).Fill().Children(func() { testCard(c, page, cardActions{}, nil) })
	}
	tt := ui.NewTester(view, 460, 540)
	if tt.HasText(page.Query) || !tt.HasText("句子译文") || !tt.HasText("原文") {
		t.Fatal("original text is not initially collapsed")
	}
	if err := tt.Click("查看原文"); err != nil {
		t.Fatal(err)
	}
	if !page.Original || !tt.HasText(page.Query) {
		t.Fatal("captured source could not be inspected")
	}
	if err := tt.Click("收起原文"); err != nil {
		t.Fatal(err)
	}
	if page.Original || tt.HasText(page.Query) {
		t.Fatal("original text did not collapse")
	}
	page = previewPage()
	longMeaning := strings.Repeat("完整释义应当直接展开并支持滚动阅读。", 80) + "释义结尾"
	page.Result.Dictionary.Groups[0].Meanings = []string{longMeaning}
	tt.Frame()
	if tt.HasText("展开释义") || !tt.HasText(longMeaning) {
		t.Fatal("long definition was collapsed")
	}
	if rect, ok := tt.Find(longMeaning); !ok || rect.H <= 100 {
		t.Fatal("long definition still occupies only a few lines")
	}
	if _, ok := tt.Find("词条信息"); ok {
		t.Fatal("obsolete disclosure is still present")
	}
	tt.Scroll(230, 240, 0, 1200)
	if page.Scroll.Y <= 0 {
		t.Fatal("full definition is not scrollable")
	}
	if _, ok := tt.Access("serendipitous"); !ok {
		t.Fatal("related word is missing from the result")
	}
}

func TestOriginalFollowsLongTranslationAndIsKeyboardReachable(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		t.Run(fmt.Sprintf("scale-%g", scale), func(t *testing.T) {
			a := testApp()
			a.system.TextScale = scale
			page := newPage(1, strings.Repeat("Selected source. ", 150))
			page.Result = translate.Result{Kind: translate.TranslationKind, Text: strings.Repeat("完整译文可以通过滚动阅读。", 200), Source: "微软翻译（Edge 接口）"}
			q := &queryWindow{app: a, mode: translate.Selection, page: page}
			tt := ui.NewTester(q.view, 340, 300)
			body, ok := tt.AccessByRole(ui.RoleRegion, "划词译文")
			if !ok {
				t.Fatal("reading region has no keyboard entry")
			}
			for i := 0; i < 12 && !tt.Focused("划词译文"); i++ {
				tt.Key(0, ui.KeyTab)
			}
			tt.Key(0, ui.KeyEnd)
			if page.Scroll.Y == 0 || page.Scroll.Y != page.Scroll.MaxY {
				t.Fatal("End did not reach source after translation", body, page.Scroll)
			}
			if err := tt.Click("查看原文"); err != nil {
				t.Fatal("source action missing after translation", err)
			}
			if !page.Original || !tt.HasText(page.Query) {
				t.Fatal("long captured source did not open")
			}
			if err := tt.Click(func() string {
				if page.FullOriginal {
					return "返回译文"
				}
				return "收起原文"
			}()); err != nil {
				t.Fatal("source could not be collapsed without scrolling", err)
			}
			if page.Original || tt.HasText(page.Query) {
				t.Fatal("captured source remained expanded")
			}
			tt.Scroll(170, 160, 0, 800)
			if page.Scroll.Y <= 0 {
				t.Fatal("long translation did not remain scrollable")
			}
			if rect, ok := tt.Find("复制译文"); !ok || rect.Y < 0 || rect.Y+rect.H > 300 {
				t.Fatal("copy action left the small window")
			}
		})
	}
}

func TestCardPronunciationRetryRemainsReachableInSmallWindow(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		t.Run(fmt.Sprintf("scale-%g", scale), func(t *testing.T) {
			a := testApp()
			a.system.TextScale = scale
			page := previewPage()
			page.Result.Dictionary.Groups[0].Meanings = []string{strings.Repeat("完整释义可以通过滚动阅读。", 100)}
			requested := ""
			view := func(c *ui.Context) {
				a.theme(c)
				ui.Column(c).Fill().Children(func() {
					testCard(c, page, cardActions{AudioVoice: "英式", AudioURL: "failed-voice", AudioError: translate.ErrAudio.Error(), Audio: func(_ string, url string) { requested = url }}, func() {})
				})
			}
			tt := ui.NewTester(view, 340, 300)
			for i := 0; i < 20 && requested == ""; i++ {
				if err := tt.Click("重试发音"); err == nil {
					break
				}
				tt.Scroll(330, 280, 0, 120)
			}
			if requested != "failed-voice" {
				t.Fatal("pronunciation retry could not be reached by scrolling", page.Scroll)
			}
			if !tt.HasText(page.Result.Dictionary.Groups[0].Meanings[0]) {
				t.Fatal("retry removed the full definition")
			}
		})
	}
}

func TestLongHeadwordWrapsInsideNarrowWindowAndAudioRemainsKeyboardOperable(t *testing.T) {
	a := testApp()
	page := previewPage()
	page.Result.Dictionary.Headword = "pneumonoultramicroscopicsilicovolcanoconiosis"
	page.Result.Dictionary.US = strings.Repeat("ɪ", 70)
	label := page.Result.Dictionary.Headword
	plays := 0
	view := func(c *ui.Context) {
		a.theme(c)
		ui.Column(c).Fill().Children(func() {
			testCard(c, page, cardActions{Audio: func(string, string) { plays++ }}, func() {})
		})
	}
	tt := ui.NewTester(view, 340, 450)
	rect, ok := tt.Find(label)
	if !ok || rect.X < 0 || rect.X+rect.W > 340 || rect.H <= 30 {
		t.Fatal("long headword did not wrap inside the 340-wide window", rect)
	}
	if info, ok := tt.Access("播放美式发音"); !ok || info.Role != ui.RoleButton || info.Disabled {
		t.Fatal("wrapped pronunciation lost button semantics")
	}
	if err := tt.Click("播放美式发音"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	if plays != 2 {
		t.Fatal("wrapped pronunciation is not pointer and keyboard operable", plays)
	}
	a.system.TextScale = 2
	tt.Frame()
	for i := 0; i < 8; i++ {
		if rect, ok := tt.Find(label); ok && rect.W > 0 && rect.H > 60 {
			break
		}
		tt.Scroll(170, 200, 0, 80)
	}
	if rect, ok := tt.Find(label); !ok || rect.X < 0 || rect.X+rect.W > 340 || rect.H <= 60 {
		t.Fatal("large headword overflowed the same narrow window", rect)
	}
}

func TestInputLargeTextKeepsResultAndCopyAlignedWithoutSource(t *testing.T) {
	for _, copied := range []bool{false, true} {
		t.Run(fmt.Sprintf("copied-%v", copied), func(t *testing.T) {
			a := testApp()
			a.system.TextScale = 2
			query := "你好，世界"
			page := newPage(1, query)
			page.Result = translate.Result{Kind: translate.TranslationKind, Text: "Hello, world.", Source: "微软翻译（Edge 接口）"}
			q := &queryWindow{app: a, mode: translate.Input, text: query, lastInput: query, page: page, copied: copied}
			tt := ui.NewTester(q.view, 340, 300)
			if tt.HasText(page.Result.Source) {
				t.Fatal("input showed a redundant translation source")
			}
			label := "复制译文"
			if copied {
				label = "已复制"
			}
			if rect, ok := tt.Find(label); !ok || rect.Y < 0 || rect.Y+rect.H > 300 || rect.X+rect.W > 340 {
				t.Fatal("copy action left the same small window", rect)
			}
			if tt.HasText("原文") || page.Original {
				t.Fatal("input duplicated the source already available in the editable field")
			}
			if rect, ok := tt.Find(page.Result.Text); !ok || rect.Y < 0 || rect.Y+rect.H > 300 {
				t.Fatal("translation is not readable", rect)
			}
			copyRect, _ := tt.Find(label)
			resultRect, _ := tt.Find(page.Result.Text)
			pin, _ := tt.Find("置顶窗口")
			if copyRect.Y <= pin.Y || copyRect.X != pin.X || copyRect.X <= resultRect.X+resultRect.W {
				t.Fatal("copy is not in the fixed toolbar", copyRect, resultRect)
			}
		})
	}
}

func TestCopyFeedbackExpiresWithoutLosingResult(t *testing.T) {
	q := &queryWindow{app: testApp(), mode: translate.Selection, page: previewPage()}
	tt := ui.NewTester(q.view, queryWidth, 240)
	q.copyWith(func(string) error { return nil })
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "已复制"); !ok {
		t.Fatal("missing feedback")
	}
	tt.Advance(3600 * time.Millisecond)
	if _, ok := tt.AccessByRole(ui.RoleButton, "复制全部释义"); !ok || !tt.HasText(q.page.Result.Dictionary.Headword) {
		t.Fatal("copy feedback did not return to the action")
	}
}
