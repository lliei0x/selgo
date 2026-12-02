package app

import (
	"context"
	"encoding/json"
	"image"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"selgo/internal/platform"
	"selgo/internal/translate"
)

type ocrTransport func(*http.Request) (*http.Response, error)

func (fn ocrTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestOCRSendsChineseToEnglish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const want = "中文识别测试"
		service := translate.NewServiceWithTransport(ocrTransport(func(r *http.Request) (*http.Response, error) {
			var body []string
			err := json.NewDecoder(r.Body).Decode(&body)
			if err != nil || len(body) != 1 || body[0] != want || r.URL.Host != "edge.microsoft.com" || r.URL.Query().Get("to") != "en" {
				t.Error("unexpected Chinese OCR request", r.URL, body, err)
				return nil, translate.ErrResponse
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"translations":[{"text":"Chinese recognition test","to":"en"}]}]`))}, nil
		}))
		defer service.Close()
		a := testApp()
		updates := make(chan func(), 1)
		a.dispatch = func(fn func()) { updates <- fn }
		q := &queryWindow{app: a, ocr: true, mode: translate.Selection, page: newPage(1, ""), session: translate.NewSession(service)}
		defer q.dispose()
		_, cancel := context.WithCancel(context.Background())
		job := &ocrJob{card: q, cancel: cancel}
		a.ocr = job
		a.finishOCR(job, []string{"中 文 识", "别 测 试"}, nil)
		synctest.Wait()
		select {
		case update := <-updates:
			update()
		default:
			t.Fatal("translation did not complete")
		}
		if q.page.Query != want || q.page.Result.Text != "Chinese recognition test" {
			t.Fatal(q.page.Query, q.page.Result, q.errorText)
		}
	})
}

type settingsRegionOCR struct{ platform.RegionOCR }

func TestOCRConflictDoesNotBlockOtherSettings(t *testing.T) {
	a, b := featureApp(t)
	a.regionOCR = settingsRegionOCR{}
	b.blocked = a.prefs.Shortcuts.OCR
	if err := a.restoreBindings(); err != nil || !strings.Contains(a.ocrShortcutError, b.blocked) {
		t.Fatal("startup did not expose the OCR conflict", err, a.ocrShortcutError)
	}
	s := &settingsWindow{app: a, tab: "general", draft: a.prefs.Shortcuts}
	a.settings = s
	tt := ui.NewTester(s.view, 780, 740)
	if err := tt.Click("输入翻译"); err != nil {
		t.Fatal(err)
	}
	if a.prefs.InputEnabled || b.registered["Alt+X"] || !b.registered["Alt+Z"] {
		t.Fatal("OCR conflict prevented disabling input", a.prefs, b.registered)
	}
	if err := tt.Click("更改输入快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyG)
	if a.prefs.Shortcuts.Input != "Ctrl+Alt+G" || !strings.Contains(a.ocrShortcutError, b.blocked) {
		t.Fatal("OCR conflict prevented saving an input shortcut or lost its warning", a.prefs, a.ocrShortcutError)
	}
	if err := tt.Click("输入翻译"); err != nil {
		t.Fatal(err)
	}
	if !a.prefs.InputEnabled || !b.registered["Ctrl+Alt+G"] || !b.registered["Alt+Z"] || b.registered["Alt+C"] {
		t.Fatal("OCR conflict prevented re-enabling input", a.prefs, b.registered)
	}
}

func TestOCRUncommittedSelectionPreservesPinnedResult(t *testing.T) {
	for _, captureErr := range []error{nil, platform.ErrOCRCapture} {
		a := testApp()
		p := newPage(1, "kept source")
		p.Result = translate.Result{Kind: translate.TranslationKind, Text: "kept translation"}
		q := &queryWindow{app: a, pinned: true, mode: translate.Selection, page: p, session: translate.NewSession(nil)}
		defer q.dispose()
		ctx, cancel := context.WithCancel(context.Background())
		closed := false
		job := &ocrJob{card: q, selecting: true, cancel: cancel, closeOverlay: func() { closed = true }}
		a.ocr, a.query = job, q
		a.finishOCRSelection(ctx, job, ocrPlacement{}, nil, captureErr)
		if ctx.Err() == nil || !closed || a.ocr != nil || q.page != p || q.errorText != "" || !q.canCopy() {
			t.Fatal("noncommitted selection changed the original card or kept the capture active")
		}
		tt := ui.NewTester(q.view, 320, 180)
		if !tt.HasText("kept translation") || tt.HasText("截图失败") != (captureErr != nil) || tt.HasText("重新框选") != (captureErr != nil) {
			t.Fatal("original translation or capture retry notice has the wrong visibility")
		}
	}
}

func TestOCRCancelledFrameNeverShows(t *testing.T) {
	a := testApp()
	var present func()
	a.dispatch = func(fn func()) { present = fn }
	ctx, cancel := context.WithCancel(context.Background())
	job := &ocrJob{cancel: cancel, selecting: true}
	a.ocr = job
	a.presentOCRFrame(ctx, job, image.Rect(0, 0, 1, 1), mygo.Display{}, &platform.OCRBitmap{}, nil)
	if present == nil {
		t.Fatal("snapshot was not queued")
	}
	a.cancelOCR(true)
	present()
	if a.ocr != nil || a.query != nil || job.closeOverlay != nil {
		t.Fatal("a cancelled frame created a new overlay or card")
	}
}

func TestOCRPinnedShortCardScrollsLongResult(t *testing.T) {
	a := testApp()
	p := newPage(1, "Original text")
	p.Result = translate.Result{Kind: translate.TranslationKind, Text: strings.Repeat("这里是一段需要滚动查看的译文。", 30)}
	q := &queryWindow{app: a, pinned: true, ocr: true, mode: translate.Selection, page: p}
	tt := ui.NewTester(q.view, 300, 100)
	tt.Scroll(120, 30, 0, 10000)
	if p.Scroll.Y == 0 || p.Scroll.Y != p.Scroll.MaxY || !tt.HasText("修改原文") {
		t.Fatal("capped card did not expose the end of the result or hid the edit action")
	}
}

func TestOCRSettingsRecordsAndReleasesShortcut(t *testing.T) {
	a, b := featureApp(t)
	a.regionOCR = settingsRegionOCR{}
	if err := a.restoreBindings(); err != nil {
		t.Fatal(err)
	}
	s := &settingsWindow{app: a, tab: "general", draft: a.prefs.Shortcuts}
	a.settings = s
	tt := ui.NewTester(s.view, 780, 740)
	if err := tt.Click("更改框选快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Alt, ui.KeyZ)
	if s.recording != "ocr" || !strings.Contains(s.message, "划词翻译") {
		t.Fatal("recording did not identify the conflicting feature", s.message)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyG)
	if a.prefs.Shortcuts.OCR != "Ctrl+Alt+G" || b.registered["Alt+C"] || !b.registered["Ctrl+Alt+G"] {
		t.Fatal("the OCR shortcut did not change", a.prefs.Shortcuts, b.registered)
	}
	if err := tt.Click("框选查译"); err != nil {
		t.Fatal(err)
	}
	if a.prefs.OCREnabled || a.prefs.Shortcuts.OCR != "Ctrl+Alt+G" || b.registered["Ctrl+Alt+G"] || len(b.registered) != 2 {
		t.Fatal("disabling OCR did not preserve the saved key and release the binding", a.prefs, b.registered)
	}
}

func TestOCRTextOnlyRetryAndEditRoutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls []string
		service := translate.NewServiceWithTransport(ocrTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "dict.youdao.com" {
				calls = append(calls, "word:"+r.URL.Query().Get("q"))
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(
					`{"ec":{"word":[{"return-phrase":{"l":{"i":"machine"}},"trs":[{"tr":[{"l":{"i":["n. 机器"]}}]}]}]}}`))}, nil
			}
			var body []string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 {
				t.Error("translation request must contain only one text item", err, body)
				return nil, translate.ErrResponse
			}
			calls = append(calls, "phrase:"+body[0])
			if len(calls) == 1 {
				return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"translations":[{"text":"译文","to":"zh-Hans"}]}]`))}, nil
		}))
		defer service.Close()
		a := testApp()
		completions := make(chan func(), 1)
		a.dispatch = func(fn func()) { completions <- fn }
		q := &queryWindow{app: a, ocr: true, mode: translate.Selection, page: newPage(1, ""), session: translate.NewSession(service)}
		defer q.dispose()
		a.query = q
		_, cancel := context.WithCancel(context.Background())
		job := &ocrJob{card: q, cancel: cancel}
		a.ocr = job
		a.finishOCR(job, []string{" the  first ", "chapter", "well-", "known", "trans-", "lation"}, nil)
		tt := ui.NewTester(q.view, 320, 320)
		advance := func() {
			t.Helper()
			synctest.Wait()
			select {
			case fn := <-completions:
				fn()
			default:
				t.Fatal("查询未回填")
			}
			tt.Frame()
		}
		advance()
		const sent = "the first chapter well-known trans-lation"
		if q.errorKind != "network" || !tt.HasText(sent) {
			t.Fatal("网络失败后未保留送查原文")
		}
		if err := tt.Click("重试查译"); err != nil {
			t.Fatal(err)
		}
		advance()
		edit := func(text string) {
			t.Helper()
			if err := tt.Click("修改原文"); err != nil {
				t.Fatal(err)
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type(text)
			tt.Key(0, ui.KeyEnter)
			advance()
		}
		edit("machine")
		if q.page.Result.Kind != translate.DictionaryKind {
			t.Fatal("改成单词后未显示词卡", q.page.Result)
		}
		edit("machine learning")
		if q.page.Result.Kind != translate.TranslationKind || !tt.HasText("machine learning") {
			t.Fatal("改回短语后未显示译文与新原文", q.page.Result)
		}
		want := []string{"phrase:" + sent, "phrase:" + sent, "word:machine", "phrase:machine learning"}
		if !reflect.DeepEqual(calls, want) {
			t.Fatal(calls)
		}
		if err := tt.Click("修改原文"); err != nil {
			t.Fatal(err)
		}
		result := q.page
		tt.Type(" draft")
		tt.Key(0, ui.KeyEscape)
		if q.closed || q.ocrEditing || q.page != result || !tt.HasText("machine learning") {
			t.Fatal("第一次 Esc 未恢复原文与结果")
		}
		tt.Key(0, ui.KeyEscape)
		synctest.Wait()
		if !q.closed || a.query != nil || len(calls) != len(want) {
			t.Fatal("第二次 Esc 未关闭或放弃编辑时发送了请求")
		}
	})
}

func TestOCRDiscardsCancelledAndStaleResults(t *testing.T) {
	a := testApp()
	q := &queryWindow{app: a, ocr: true, pinned: true, mode: translate.Selection, page: newPage(1, "kept"), session: translate.NewSession(nil)}
	defer q.dispose()
	a.query = q
	ctx, cancel := context.WithCancel(context.Background())
	closed := false
	old := &ocrJob{card: q, cancel: cancel, closeOverlay: func() { closed = true }}
	a.ocr = old
	a.cancelOCR(false)
	if ctx.Err() == nil || !closed || q.page.Query != "kept" {
		t.Fatal("取消时未清理资源或改动了原卡")
	}
	_, cancelNew := context.WithCancel(context.Background())
	next := &ocrJob{card: q, cancel: cancelNew}
	a.ocr = next
	q.resetOCR()
	a.finishOCR(old, []string{"must not send"}, nil)
	a.finishOCR(old, nil, platform.ErrOCRRead)
	if a.ocr != next || q.errorText != "" || q.loading || q.page.Query != "" {
		t.Fatal("旧识别覆盖当前任务")
	}
	a.finishOCR(next, []string{"123", "--"}, nil)
	tt := ui.NewTester(q.view, 320, 240)
	if q.loading || q.page.Query != "" || q.errorKind != "ocr-region" || !tt.HasText("重新框选") {
		t.Fatal("空区域缺少重框入口或进入了查译")
	}
	_, cancelMissing := context.WithCancel(context.Background())
	missing := &ocrJob{card: q, cancel: cancelMissing}
	a.ocr = missing
	a.finishOCR(missing, nil, platform.ErrOCRLanguage)
	if q.loading || q.errorKind != "ocr-language" || !strings.Contains(q.errorText, "语言和区域") {
		t.Fatal("缺少 OCR 时应给出设置路径")
	}
}

type delayedOCRTranslation struct {
	started chan struct{}
	reply   chan error
}

func (d delayedOCRTranslation) Translate(_ context.Context, _ translate.Mode, text string) (translate.Result, error) {
	if text == "old phrase" {
		close(d.started)
		return translate.Result{Kind: translate.TranslationKind, Text: "old result"}, <-d.reply
	}
	return translate.Result{Kind: translate.TranslationKind, Text: "new result"}, nil
}

func TestOCRRejectsLateTranslationOnReusedCard(t *testing.T) {
	for _, lateErr := range []error{nil, translate.ErrNetwork} {
		synctest.Test(t, func(t *testing.T) {
			d := delayedOCRTranslation{started: make(chan struct{}), reply: make(chan error)}
			a := testApp()
			updates := make(chan func(), 2)
			a.dispatch = func(fn func()) { updates <- fn }
			q := &queryWindow{app: a, ocr: true, pinned: true, mode: translate.Selection, session: translate.NewSession(d)}
			defer q.dispose()
			q.request("old phrase", 0)
			<-d.started
			q.resetOCR()
			q.request("new phrase", 0)
			(<-updates)()
			d.reply <- lateErr
			synctest.Wait()
			for len(updates) > 0 {
				(<-updates)()
			}
			if q.page.Query != "new phrase" || q.page.Result.Text != "new result" || q.errorText != "" {
				t.Fatal("late translation replaced the new card", q.page.Query, q.page.Result, q.errorText)
			}
		})
	}
}

func TestOCRPlacementUsesSelectedDisplayAndWorkArea(t *testing.T) {
	display := mygo.Display{Bounds: mygo.Rectangle{X: -1280, Width: 1280, Height: 800},
		WorkArea: mygo.Rectangle{X: -1280, Width: 1280, Height: 775}, ScaleFactor: 1.5}
	placement := screenOCRPlacement(display, image.Rect(60, 1095, 270, 1140))
	got := placeOCRPopup(placement.box, placement.work, 320, 240)
	if got.X != -1240 || got.Y+got.Height >= placement.box.Y || got.Width != 320 || got.Height != 240 {
		t.Fatal("贴底选框没有在同屏上方打开", placement, got)
	}
	placement = screenOCRPlacement(display, image.Rect(60, 30, 270, 90))
	got = placeOCRPopup(placement.box, placement.work, 320, 240)
	if got.Y != 68 {
		t.Fatal("有空间时应贴在选框下方", placement, got)
	}
}
