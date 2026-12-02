package app

import (
	"context"
	"errors"
	"image"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"selgo/internal/config"
	"selgo/internal/hotkey"
	"selgo/internal/platform"
	"selgo/internal/translate"
)

type ocrJob struct {
	cancel       context.CancelFunc
	closeOverlay func()
	selecting    bool
	card         *queryWindow
}

type ocrPlacement struct {
	box, work platform.Rect
}

func (a *Application) expectedBindings(p config.Preferences) config.Shortcuts {
	return hotkey.EnabledKeys(p.Shortcuts, p.SelectionEnabled, p.InputEnabled, a.regionOCR != nil && p.OCREnabled)
}

func (a *Application) applyBindings(p config.Preferences, requireOCR bool) error {
	enabled := a.regionOCR != nil && p.OCREnabled
	var warning, err error
	if requireOCR {
		err = a.hotkeys.ApplyFeatures(p.Shortcuts, p.SelectionEnabled, p.InputEnabled, enabled)
	} else {
		warning, err = a.hotkeys.ApplyOptionalOCR(p.Shortcuts, p.SelectionEnabled, p.InputEnabled, enabled)
	}
	if err != nil {
		return err
	}
	a.ocrShortcutError = ""
	if warning != nil {
		a.ocrShortcutError = warning.Error()
	}
	return nil
}

func (a *Application) restoreBindings() error {
	return a.applyBindings(a.prefs, false)
}

func (a *Application) cancelOCR(restore bool) {
	job := a.ocr
	if job == nil {
		return
	}
	a.ocr = nil
	job.cancel()
	if job.closeOverlay != nil {
		job.closeOverlay()
	}
	if restore && job.selecting && job.card != nil && !job.card.closed && job.card.win != nil {
		job.card.win.ShowInactive()
	}
}

func (a *Application) ocrAction() {
	if a.quit || a.regionOCR == nil || !a.prefs.OCREnabled || a.shortcutRecording() {
		return
	}
	monitor, monitorID, err := a.regionOCR.Monitor()
	var display mygo.Display
	for _, current := range mygo.Screen.Displays() {
		if current.ID == monitorID || display.ID == 0 {
			display = current
		}
		if current.ID == monitorID {
			break
		}
	}
	a.cancelOCR(false)
	a.cancelSelection()
	a.hideButton()
	jobCtx, cancel := context.WithCancel(context.Background())
	job := &ocrJob{cancel: cancel, selecting: true}
	a.ocr = job
	if q := a.query; q != nil {
		if q.pinned {
			job.card = q
			if q.ocr && (q.loading || q.ocrReading) {
				q.session.Invalidate()
				q.loading, q.ocrReading = false, false
				q.ocrFailed("查译已取消，请重新框选或重试查译", "ocr-cancelled")
			}
			q.win.Hide()
		} else {
			q.dismiss()
		}
	}
	if err != nil {
		a.finishOCRSelection(jobCtx, job, screenOCRPlacement(display, image.Rectangle{}), nil, err)
		return
	}
	desktop := a.regionOCR
	go func() {
		frame, err := desktop.Freeze(jobCtx, monitor)
		a.presentOCRFrame(jobCtx, job, monitor, display, frame, err)
	}()
}

func (a *Application) presentOCRFrame(ctx context.Context, job *ocrJob, monitor image.Rectangle, display mygo.Display, frame *platform.OCRBitmap, err error) {
	if ctx.Err() != nil {
		frame.Close()
		return
	}

	stopRelease := context.AfterFunc(ctx, frame.Close)
	a.onMain(func() {
		if !stopRelease() {
			return
		}
		if a.ocr != job {
			frame.Close()
			return
		}
		if err == nil {
			job.closeOverlay, err = a.regionOCR.Show(monitor, frame, func(box image.Rectangle, crop *platform.OCRBitmap, captureErr error) {
				a.finishOCRSelection(ctx, job, screenOCRPlacement(display, box), crop, captureErr)
			})
		}
		if err != nil {
			frame.Close()
			a.finishOCRSelection(ctx, job, screenOCRPlacement(display, image.Rectangle{}), nil, err)
		}
	})
}
func screenOCRPlacement(display mygo.Display, box image.Rectangle) ocrPlacement {
	scale := display.ScaleFactor
	if scale <= 0 {
		scale = 1
	}
	dip := func(px int) int { return int(math.Round(float64(px) / scale)) }
	return ocrPlacement{
		box:  platform.Rect{X: display.Bounds.X + dip(box.Min.X), Y: display.Bounds.Y + dip(box.Min.Y), Width: dip(box.Max.X) - dip(box.Min.X), Height: dip(box.Max.Y) - dip(box.Min.Y)},
		work: platform.Rect(display.WorkArea),
	}
}

func (a *Application) finishOCRSelection(ctx context.Context, job *ocrJob, placement ocrPlacement, crop *platform.OCRBitmap, captureErr error) {
	if a.ocr != job {
		return
	}
	if captureErr == nil && crop == nil {
		a.cancelOCR(true)
		return
	}
	if q := job.card; captureErr != nil && q != nil && !q.closed {
		q.ocrCaptureFailed = true
		a.cancelOCR(true)
		q.invalidate()
		return
	}
	job.selecting, job.closeOverlay = false, nil
	q := job.card
	if q == nil || q.closed {
		a.createQuery(translate.Selection, "", "", &placement)
		q = a.query
		q.resetOCR()
	} else {
		q.geometry.userPlaced = true
		q.geometry.fixedOrigin = true
		q.resetOCR()
		q.win.SetTitle("selgo 框选查译")
		q.win.ShowInactive()
	}
	job.card = q
	if captureErr != nil {
		a.finishOCR(job, nil, captureErr)
		return
	}
	q.ocrReading = true
	q.invalidate()
	desktop := a.regionOCR
	go func() {
		timeout, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		lines, err := desktop.Recognize(timeout, crop)
		crop = nil
		if ctx.Err() == nil {
			a.onMain(func() { a.finishOCR(job, lines, err) })
		}
	}()
}

func (a *Application) finishOCR(job *ocrJob, lines []string, err error) {
	if a.ocr != job || job.card.closed {
		return
	}
	a.cancelOCR(false)
	q := job.card
	q.ocrReading = false
	switch {
	case errors.Is(err, platform.ErrOCRLanguage):
		q.ocrFailed("本机缺少中文和英文 OCR。请在 Windows 设置 → 时间和语言 → 语言和区域中检查简体中文或英语的 OCR 语言功能。", "ocr-language")
	case errors.Is(err, platform.ErrOCRCapture):
		q.ocrFailed(platform.ErrOCRCapture.Error(), "ocr-region")
	case err != nil:
		q.ocrFailed(platform.ErrOCRRead.Error(), "ocr-region")
	default:
		text := joinOCRLines(lines)
		if !platform.HasOCRText(text) {
			q.ocrFailed("框内未识别到中文或英文", "ocr-region")
		} else {
			q.request(text, 0)
			q.invalidate()
		}
	}
}

func joinOCRLines(lines []string) string {
	var text strings.Builder
	hyphen := false
	var last rune
	for _, line := range lines {
		for i, word := range strings.Fields(line) {
			first, _ := utf8.DecodeRuneInString(word)
			chineseWrap := unicode.Is(unicode.Han, last) && unicode.Is(unicode.Han, first)
			if text.Len() > 0 && !chineseWrap && (i > 0 || !hyphen) {
				text.WriteByte(' ')
			}
			text.WriteString(word)
			last, _ = utf8.DecodeLastRuneInString(word)
			hyphen = last == '-'
		}
	}
	return text.String()
}

func (q *queryWindow) resetOCR() {
	q.session.Invalidate()
	q.stopAudio()
	q.mode, q.ocr = translate.Selection, true
	q.ocrReading, q.ocrEditing, q.composing, q.loading, q.copied = false, false, false, false, false
	q.ocrCaptureFailed = false
	q.errorKind, q.errorText, q.copyError, q.ocrDraft = "", "", "", ""
	q.text, q.lastInput, q.hint = "", "", ""
	q.history, q.historyBytes = nil, 0
	q.pageID++
	q.page = newPage(q.pageID, "")
}

func (q *queryWindow) ocrFailed(message, kind string) {
	q.errorText, q.errorKind = message, kind
	q.invalidate()
}

func (q *queryWindow) featureDisabled(p config.Preferences) bool {
	if q.ocr {
		return !p.OCREnabled
	}
	if q.mode == translate.Input {
		return !p.InputEnabled
	}
	return !p.SelectionEnabled
}

func (q *queryWindow) beginOCREdit() {
	q.ocrDraft = q.page.Query
	q.ocrEditing = true
	q.editorID++
	if q.win != nil {
		q.win.Focus()
	}
	q.inputFocus.Focus()
}

func (q *queryWindow) endOCREdit() {
	q.ocrDraft = ""
	q.ocrEditing = false
	q.composing = false
}

func (q *queryWindow) submitOCREdit() {
	if q.composing {
		return
	}
	text := strings.TrimSpace(q.ocrDraft)
	if text == "" {
		return
	}
	q.endOCREdit()
	q.history, q.historyBytes = nil, 0
	q.request(text, 0)
}

func (q *queryWindow) handleEscape() {
	if q.composing {
		return
	}
	if q.ocrEditing {
		q.endOCREdit()
		return
	}
	q.dismiss()
}

func (q *queryWindow) ocrSource(c *ui.Context) {
	if q.page.Query == "" {
		return
	}
	ui.Column(c.Key("ocr-source")).FillWidth().Gap(3).Margin(0, 0, 7, 0).Children(func() {
		if q.ocrEditing {
			field := ui.TextInputBase(c.Key(q.editorID), &q.ocrDraft).Label("修改框选原文").
				FillWidth().MinHeight(32).Padding(3, 5).Border(1, controlBorder(c)).Bind(&q.inputFocus).AutoFocus()
			q.composing = field.Composing()
			field.OnSubmit(q.submitOCREdit)
			return
		}
		caption(c, "送查原文")
		queryParagraph(c, q.page.Query)
	})
}

func (q *queryWindow) ocrActions(c *ui.Context) {
	ui.Row(c.Key("ocr-actions")).Bind(&q.layout.footer).FillWidth().Shrink(0).Padding(0, 12, 3, 12).Gap(6).Wrap().Children(func() {
		if q.page.Query != "" && !q.ocrEditing {
			textAction(c.Key("edit-ocr"), "修改原文", 11, false, false, q.beginOCREdit, false)
		}
		if q.errorKind == "ocr-region" || q.errorKind == "ocr-cancelled" {
			textAction(c.Key("reframe-ocr"), "重新框选", 11, false, false, q.app.ocrAction, false)
		}
		if q.errorKind == "ocr-cancelled" && q.page.Query != "" {
			retryButton(c.Key("retry-ocr"), "重试查译", 11, false, func() { q.request(q.page.Query, 0) })
		}
	})
}

func (q *queryWindow) ocrCaptureNotice(c *ui.Context) {
	ui.Row(c.Key("ocr-capture-notice")).Bind(&q.layout.ocrNotice).FillWidth().Shrink(0).
		Wrap().AlignItems(ui.Center).Gap(6).Padding(0, 12, 3, 12).Children(func() {
		caption(c, "截图失败")
		retryButton(c.Key("retry-capture"), "重新框选", 11, false, q.app.ocrAction)
	})
}
