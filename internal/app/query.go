package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

const lookupDelay = 300 * time.Millisecond

type queryWindow struct {
	showLoadingAt                      time.Time
	enterX                             float32
	copyUntil                          time.Time
	app                                *Application
	win                                *mygo.Window
	session                            *translate.Session
	mode                               translate.Mode
	text, lastInput, hint, errorText   string
	errorKind, copyError               string
	composing, loading, closed, copied bool
	page                               *cardPage
	history                            []*cardPage
	historyBytes                       int
	pageID                             uint64
	player                             *audio.Player
	audioCancel                        context.CancelFunc
	audioVersion                       uint64
	audioVoice, audioURL, audioError   string
	audioLoading                       bool
	geometry                           popupGeometry
	inputFocus                         ui.Handle
	contentScroll                      ui.ScrollState
	pinned                             bool
	ocr, ocrReading, ocrEditing        bool
	ocrCaptureFailed                   bool
	ocrDraft                           string
	editorID                           uint64
	layout                             queryLayout
}

func (a *Application) newQuery(mode translate.Mode, text, hint string) {
	a.createQuery(mode, text, hint, nil)
}

func (a *Application) createQuery(mode translate.Mode, text, hint string, placement *ocrPlacement) {
	q := &queryWindow{app: a, mode: mode, ocr: placement != nil, text: text, lastInput: text, hint: hint, session: translate.NewSession(a.service), page: newPage(1, text), pageID: 1}
	a.query = q
	height := 78
	title := "selgo 划词翻译"
	if mode == translate.Input {
		title = "selgo 输入翻译"
		height = 68
	}
	if q.ocr {
		title = "selgo 框选查译"
	}
	q.win = mygo.NewWindow(mygo.WindowOptions{Title: title, Width: queryWidth, Height: height, MinWidth: 1, MinHeight: 1, Hidden: true, Panel: true, SkipTaskbar: true, Frameless: true, DisableShadow: true, CornerRadius: 8, DisableResize: true, DisableMove: true, Content: ui.View(q.view)})

	q.win.SetAlwaysOnTop(false)
	observePerformanceWindow(q.win)
	q.win.OnClosed(func() {
		if a.query == q {
			a.query = nil
		}
		q.dispose()
	})
	q.preparePlacement(placement)
	q.win.OnBlur(func() {
		if !q.closed && !q.pinned && (a.ocr == nil || !a.ocr.selecting) && !a.desktop.InputStillActive(q.win.NativeHandle()) {
			q.dismiss()
		}
	})
	if mode == translate.Input {
		q.win.Show()
		q.win.Focus()
	} else {
		q.win.ShowInactive()
		if !q.ocr {
			q.request(text, 0)
		}
	}
}
func (q *queryWindow) close() {
	if q.closed {
		return
	}
	q.dispose()
	if q.win != nil && !q.win.IsDestroyed() {
		q.win.Destroy()
	}
}
func (q *queryWindow) dispose() {
	if q.closed {
		return
	}
	q.closed = true
	if q.app != nil && q.app.ocr != nil && q.app.ocr.card == q {
		q.app.cancelOCR(false)
	}
	q.session.Close()
	q.layout = queryLayout{}
	q.stopAudio()
	q.text = ""
	q.lastInput = ""
	q.ocrDraft = ""
	q.hint = ""
	q.errorText = ""
	q.errorKind = ""
	q.copyError = ""
	q.page = nil
	q.history = nil
	q.historyBytes = 0
}
func (q *queryWindow) stopAudio() {
	q.audioVersion++
	if q.audioCancel != nil {
		q.audioCancel()
		q.audioCancel = nil
	}
	if q.player != nil {
		q.player.Close()
		q.player = nil
	}
	q.audioURL = ""
	q.audioVoice = ""
	q.audioError = ""
	q.audioLoading = false
}
func (q *queryWindow) request(text string, delay time.Duration) {
	q.enterX = 0
	q.stopAudio()
	q.errorText = ""
	q.errorKind = ""
	q.copyError = ""
	q.copied = false
	q.pageID++
	q.page = newPage(q.pageID, text)
	if err := translate.Validate(text); err != nil {
		q.session.Invalidate()
		q.loading = false
		if !errors.Is(err, translate.ErrEmpty) {
			q.errorText = err.Error()
			q.errorKind = "validation"
			if q.mode == translate.Input && errors.Is(err, translate.ErrTooLong) {
				if extra := utf8.RuneCountInString(text) - 3000; extra > 0 {
					q.errorText = fmt.Sprintf("已超出 %s 个字符，最多可输入 3,000 个字符。", groupedCount(extra))
				}
			}
		}
		return
	}
	q.loading = true
	q.showLoadingAt = time.Now().Add(lookupDelay)
	page := q.page
	q.session.Request(q.mode, text, delay, func(id uint64, result translate.Result, err error) {
		apply := func() {
			if q.closed || !q.session.Valid(id) || q.page != page {
				return
			}
			q.loading = false
			defer observePerformanceResult(q)
			if err != nil {
				q.errorText = err.Error()
				q.errorKind = "network"
				return
			}
			page.Result = result
		}
		if q.win != nil {
			q.win.Update(apply)
		} else {
			q.app.onMain(apply)
		}
	})
}
func (q *queryWindow) inputChanged() {
	q.lastInput = q.text
	q.hint = ""
	if q.composing {

		q.session.Invalidate()
		q.copied = false
		q.copyError = ""
		q.stopAudio()
		q.errorText = ""
		q.errorKind = ""
		q.loading = false
		q.pageID++
		q.page = newPage(q.pageID, q.text)
		return
	}
	q.request(q.text, lookupDelay)
}
func (q *queryWindow) lookup(word string) {
	if q.closed {
		return
	}
	q.rememberPage()
	q.request(word, 0)
	q.enterX = 6
}

func (q *queryWindow) rememberPage() {
	data, err := json.Marshal(q.page.Result)
	if err != nil {
		return
	}
	const maxBytes = 4 << 20
	size := len(data) + len(q.page.Query)
	if size > maxBytes {
		return
	}
	for len(q.history) > 0 && (len(q.history) >= 64 || q.historyBytes+size > maxBytes) {
		q.historyBytes -= q.history[0].historyBytes
		copy(q.history, q.history[1:])
		q.history[len(q.history)-1] = nil
		q.history = q.history[:len(q.history)-1]
	}
	q.page.historyBytes = size
	q.history = append(q.history, q.page)
	q.historyBytes += size
}
func (q *queryWindow) back() {
	if len(q.history) == 0 {
		return
	}
	q.session.Invalidate()
	q.stopAudio()
	q.page = q.history[len(q.history)-1]
	q.enterX = -6
	q.page.restoreFocus = q.page.originGroup != ""
	q.historyBytes -= q.page.historyBytes
	q.history[len(q.history)-1] = nil
	q.history = q.history[:len(q.history)-1]
	q.errorText = ""
	q.errorKind = ""
	q.copyError = ""
	q.loading = false
	q.copied = false
}
func (q *queryWindow) play(voice, rawURL string) {
	if q.closed || rawURL == "" {
		return
	}
	ctx, version := q.beginAudio(voice, rawURL)
	go func() {
		data, err := q.app.service.Audio(ctx, rawURL)
		var player *audio.Player
		if err == nil {
			player, err = audio.OpenStream(bytes.NewReader(data))
		}
		mygo.RunOnMain(func() { q.completeAudio(ctx, version, player, err) })
	}()
}

func (q *queryWindow) beginAudio(voice, rawURL string) (context.Context, uint64) {
	q.stopAudio()
	ctx, cancel := context.WithCancel(context.Background())
	q.audioCancel = cancel
	q.audioVoice = voice
	q.audioURL = rawURL
	q.audioLoading = true
	q.invalidate()
	return ctx, q.audioVersion
}

func (q *queryWindow) completeAudio(ctx context.Context, version uint64, player *audio.Player, err error) {
	if q.closed || version != q.audioVersion || ctx.Err() != nil {
		if player != nil {
			player.Close()
		}
		return
	}
	q.audioLoading = false
	if err != nil {
		if q.audioCancel != nil {
			q.audioCancel()
			q.audioCancel = nil
		}
		if player != nil {
			player.Close()
		}
		q.audioError = translate.ErrAudio.Error()
	} else {
		q.audioError = ""
		q.player = player
		player.Play()
		go func() {
			if err := waitAudioOutput(ctx, player.Playing); err != nil {
				return
			}
			mygo.RunOnMain(func() { q.completeAudioOutput(ctx, version, player) })
		}()
	}
	q.invalidate()
}

func (q *queryWindow) invalidate() {
	if q.win != nil && !q.win.IsDestroyed() {
		q.win.Invalidate()
	}
}

func (q *queryWindow) copy() {
	q.copyWith(func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) })
}

func (q *queryWindow) copyWith(write func(string) error) {
	if q.closed || q.loading || q.page == nil {
		return
	}
	text := q.page.Result.CopyText()
	if text == "" {
		return
	}
	q.copied = false
	q.copyError = ""
	if err := write(text); err != nil {
		q.copyError = "复制失败，请重试"
	} else {
		q.copied = true
		q.copyUntil = time.Time{}
	}
	q.invalidate()
}

func (q *queryWindow) dismiss() {
	if q.app.query == q {
		q.app.query = nil
	}
	q.close()
}

func (q *queryWindow) clearInput() {
	if q.composing || q.text == "" {
		return
	}
	q.editorID++
	q.text = ""
	q.inputChanged()
	q.inputFocus.Focus()
}

func (q *queryWindow) directionLabel() string {
	if q.composing || strings.TrimSpace(q.text) == "" {
		return "中英互译"
	}
	return targetLabel(q.text)
}

func targetLabel(text string) string {
	if translate.TargetLanguage(text) == "en" {
		return "译成英文"
	}
	return "译成中文"
}

func (q *queryWindow) visibleLoading(now time.Time) bool {
	return q.loading && !now.Before(q.showLoadingAt)
}

func (q *queryWindow) inputCountLabel() string {
	if q.mode != translate.Input || q.composing || q.errorKind == "validation" || len(q.text) < 2700 {
		return ""
	}
	count := utf8.RuneCountInString(q.text)
	if count < 2700 || count > 3000 {
		return ""
	}
	return groupedCount(count) + " / 3,000"
}

func groupedCount(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func (q *queryWindow) selectionRecoveryLabels() []string {
	if q.errorKind != "selection" && q.errorKind != "permission" {
		return nil
	}
	var labels []string
	if q.errorKind == "permission" && runtime.GOOS == "darwin" {
		labels = append(labels, "打开系统设置")
	}
	if q.app.prefs.InputEnabled {
		labels = append(labels, "打开输入翻译")
	}
	return labels
}
