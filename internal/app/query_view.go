package app

import (
	"errors"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/bidi"

	"selgo/internal/translate"
)

type queryLayout struct {
	body, header, footer, notice ui.Handle
	ocrNotice                    ui.Handle
	measured                     layoutInputs
}
type layoutInputs struct {
	page                                                   *cardPage
	kind                                                   translate.Kind
	width, fontSize                                        float32
	font, text, errorText, audioError, copyError, hint     string
	open, full, waiting, composing, ocrEditing, ocrReading bool
	ocrCaptureFailed                                       bool
}

func (q *queryWindow) preferredHeight(c *ui.Context) float32 {
	panel := q.layout.body.Bounds(c).H
	if q.mode == translate.Input {
		panel += q.layout.header.Bounds(c).H
	}
	if q.hasFooter(c) {
		panel += q.layout.footer.Bounds(c).H
	}
	minimum := float32(78)
	if q.mode == translate.Input {
		minimum = 68
		if q.text != "" && !q.composing {
			minimum = 112
		}
	}
	h := max(minimum, panel+2)
	if q.copyError != "" {
		h += q.layout.notice.Bounds(c).H
	}
	if q.ocrCaptureFailed {
		h += q.layout.ocrNotice.Bounds(c).H
	}
	return min(h, queryMaxHeight(c))
}

func queryMaxHeight(c *ui.Context) float32 { return 320 + 60*min(1, max(0, textSize(c, 1)-1)) }

func (q *queryWindow) view(c *ui.Context) {
	if q.closed || q.page == nil {
		return
	}
	q.app.queryTheme(c)
	if q.loading && c.Now().Before(q.showLoadingAt) {
		c.After(q.showLoadingAt.Sub(c.Now()))
	}
	status := q.errorText
	if q.canCopy() && !q.composing {
		status = "翻译完成"
	}
	if q.copied {
		if q.copyUntil.IsZero() {
			q.copyUntil = c.Now().Add(3500 * time.Millisecond)
		}
		if left := q.copyUntil.Sub(c.Now()); left > 0 {
			status = "已复制"
			c.After(left)
		} else {
			q.copied = false
		}
	} else if q.copyError != "" {
		status = q.copyError
	}
	if q.ocrCaptureFailed {
		status = "截图失败，请重新框选"
	}
	ui.Box(c.Key("query-status")).Absolute().Size(1, 1).PassThrough().Role(ui.RoleStatus).Label(status)
	c.OnShortcut(0, ui.KeyEscape, func() {
		q.handleEscape()
	})
	a := cardActions{Copy: q.copy, Lookup: q.lookup, Audio: q.play, AudioVoice: q.audioVoice, AudioURL: q.audioURL, AudioError: q.audioError, AudioLoading: q.audioLoading, EnterX: q.enterX}
	if n := len(q.history); n > 0 {
		previous := q.history[n-1]
		name := previous.Query
		if d := previous.Result.Dictionary; d != nil && d.Headword != "" {
			name = d.Headword
		}
		a.BackLabel, a.Back = "返回到〈"+name+"〉", q.back
	}
	q.draw(c, a)
	if q.win == nil || !q.geometry.ready {
		return
	}
	width, _ := c.Size()
	key := layoutInputs{
		page: q.page, kind: q.page.Result.Kind, width: width, fontSize: c.Theme().FontSize, font: c.Theme().Font,
		text: q.text, errorText: q.errorText, audioError: q.audioError, copyError: q.copyError, hint: q.hint,
		open: q.page.Original, full: q.page.FullOriginal, waiting: q.visibleLoading(c.Now()), composing: q.composing,
		ocrEditing: q.ocrEditing, ocrReading: q.ocrReading, ocrCaptureFailed: q.ocrCaptureFailed,
	}
	if key != q.layout.measured {
		q.layout.measured = key
		c.AnimationFrame()
		return
	}
	q.requestLayout(queryWidth, int(math.Ceil(float64(q.preferredHeight(c)))))
}

func (q *queryWindow) dragSurface(e ui.Element) ui.Element {
	if q.pinned {
		e.DragWindow().Cursor(ui.CursorGrab)
		e.WindowDoubleClicked()
	}
	return e
}

func (q *queryWindow) draw(c *ui.Context, a cardActions) {
	width, height := c.Size()
	t := c.Theme()
	c.Root().Background(t.Surface)
	ui.Column(c).Fill().Border(1, queryLine(c)).Font(t.Font).FontSize(textSize(c, cardBodySize)).TextColor(t.Text).Children(func() {
		ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			col := ui.Column(c.Key("reading")).Grow(1).FillHeight().MinWidth(0).MinHeight(0)
			contentWidth := max(1, width-2-q.railWidth(c)-30)
			col.Children(func() {
				if q.mode == translate.Input {
					minimum := q.readableInputHeight(c)
					readingScroll(c.Key("input-contents"), &q.contentScroll, "输入与译文").Fill().Children(func() {
						ui.Column(c).FillWidth().Height(max(height-2, minimum)).Shrink(0).Children(func() {
							q.editor(c)
							q.readingBody(c, a, contentWidth)
						})
					})
				} else {
					q.readingBody(c, a, contentWidth)
					if q.ocr && q.hasFooter(c) {
						q.ocrActions(c)
					} else if q.hasFooter(c) {
						q.sourceFooter(c, contentWidth)
					}
				}
			})
			q.rail(c, a.Copy)
		})
		if q.copyError != "" {
			ui.Text(c, q.copyError).Bind(&q.layout.notice).FillWidth().Shrink(0).Padding(3, 15, 5, 15).FontSize(textSize(c, 11)).TextColor(t.Danger)
		}
		if q.ocrCaptureFailed {
			q.ocrCaptureNotice(c)
		}
	})
}

func (q *queryWindow) hasFooter(c *ui.Context) bool {
	if q.ocr {
		return q.page.Query != "" || q.errorKind == "ocr-region" || q.errorKind == "ocr-cancelled"
	}
	if q.mode == translate.Input || q.page.Result.Dictionary != nil || q.page.Query == "" {
		return false
	}
	if q.page.Result.Kind != "" {
		return true
	}
	if translate.IsWord(q.page.Query) || q.errorKind == "validation" {
		return false
	}
	return q.errorText != "" || q.visibleLoading(c.Now())
}

func (q *queryWindow) readingBody(c *ui.Context, a cardActions, width float32) {
	page := q.page
	label := "划词译文"
	state := &page.Scroll
	top, bottom := float32(11), float32(4)
	switch {
	case q.mode == translate.Input:
		label = "译文"
		top, bottom = 2, 8
	case (q.errorText != "" || q.loading) && page.Query == "":
		label = "划词翻译"
	case page.Result.Dictionary != nil:
		label = "词典释义"
		top, bottom = 7, 10
	case page.Original && page.FullOriginal:
		label = "所选原文"
		state = &page.SourceScroll
	}
	body := readingScroll(c.Key(struct {
		ID     uint64
		Region string
	}{page.ID, label}), state, label).KeepScrollbars(true).FillWidth().Grow(1).MinHeight(0)
	if a.EnterX != 0 {
		body.Transition(enterMotion(c, body, a.EnterX, 0, false))
	}
	body.Children(func() {
		content := ui.Column(c).FillWidth().Shrink(0).Bind(&q.layout.body)
		if q.mode != translate.Input || q.errorText != "" || q.visibleLoading(c.Now()) || page.Result.Kind != "" {
			content.Padding(top, 15, bottom, 15)
		}
		if page.Original && page.FullOriginal && textSize(c, 1) >= 2 {
			content.PaddingEnd(10)
		}
		q.dragSurface(content).Children(func() {
			if q.ocr {
				q.ocrSource(c)
			}
			switch {
			case page.Original && page.FullOriginal:
				queryParagraph(c, page.Query)
			case q.ocrReading:
				const status = "正在识别文字"
				ui.Row(c).AlignItems(ui.Center).Gap(6).Role(ui.RoleStatus).Label(status).Busy(true).Children(func() {
					ui.Spinner(c).Size(12, 12)
					ui.Text(c, status+"…")
				})
			case q.errorText != "" || q.visibleLoading(c.Now()):
				if q.mode != translate.Input {
					a.backButton(c)
					if page.Query != "" && !q.ocr {
						if translate.IsWord(page.Query) && q.errorKind != "validation" {
							caption(c, "所查单词")
							ui.Text(c, page.Query).Direction(passageDirection(page.Query, c.Direction())).FillWidth().FontWeight(600).FontSize(textSize(c, 18)).LineHeight(1.3).Margin(0, 0, 9, 0)
						} else {
							caption(c, "所选原文")
							ui.Text(c, page.Query).Direction(passageDirection(page.Query, c.Direction())).FillWidth().MaxLines(2).LineHeight(1.5).Margin(0, 0, 9, 0)
						}
					}
				}
				if q.errorText != "" {
					q.errorView(c)
				} else {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Role(ui.RoleStatus).Label("正在翻译").Busy(true).Children(func() { ui.Spinner(c).Size(12, 12); ui.Text(c, "正在翻译…").FontSize(textSize(c, 13)) })
				}
			case page.Result.Dictionary != nil:
				dictionaryView(c, page, a, width)
			default:
				a.backButton(c)
				if page.Result.Text != "" {
					queryParagraph(c, page.Result.Text)
				}
			}
		})
		if q.pinned {
			q.dragSurface(ui.Spacer(c).FillWidth().KeepFocus())
		}
	})
}

func passageDirection(text string, fallback ui.Direction) ui.Direction {
	for _, r := range text {
		prop, _ := bidi.LookupRune(r)
		switch prop.Class() {
		case bidi.L:
			return ui.LeftToRight
		case bidi.R, bidi.AL:
			return ui.RightToLeft
		}
	}
	return fallback
}

func queryParagraph(c *ui.Context, text string) {
	ui.Text(c, text).Direction(passageDirection(text, c.Direction())).FillWidth().FontSize(textSize(c, 13)).LineHeight(1.55).Selectable()
}
func caption(c *ui.Context, label string) ui.Element {
	return ui.Text(c, label).FontSize(textSize(c, 11)).LineHeight(1.5).TextColor(c.Theme().TextMuted)
}

func (q *queryWindow) sourceFooter(c *ui.Context, width float32) {
	p := q.page
	full := p.Original && p.FullOriginal
	direction := targetLabel(p.Query)
	label := "查看原文"
	if full {
		label, direction = "返回译文", "所选原文"
	} else if p.Original {
		label = "收起原文"
	}
	limit := queryMaxHeight(c)
	if q.geometry.ready {
		available := q.geometry.targetBounds(queryWidth, int(limit))
		limit = float32(available.Height)
	}

	bodySize := textSize(c, 13)
	constrained := width+30 < 20*bodySize || limit < 9*bodySize*1.55
	showToggle := p.Result.Kind != "" || p.Original
	fullOnOpen := false
	if !p.Original && (!showToggle || constrained) {
		height := popupTextHeight(c, p.Query, width, bodySize, 1.5)
		fullOnOpen = showToggle && constrained && height > min(96, limit*0.32)
		showToggle = showToggle || height > 2*bodySize*1.5+1
	}
	footer := ui.Column(c.Key("source-footer")).FillWidth().Shrink(0).Bind(&q.layout.footer)
	q.dragSurface(footer).Children(func() {
		if p.Original && !full {
			sourceSize := textSize(c, 11)
			natural := popupTextHeight(c, p.Query, width, sourceSize, 1.5)
			readingScroll(c.Key("source"), &p.SourceScroll, "所选原文").KeepScrollbars(true).FillWidth().Height(min(max(30, natural+11), max(30, min(limit*0.32, sourceSize*8)))).Background(c.Theme().Background).BorderWidth(1, 0, 0, 0).BorderColor(queryLine(c)).Padding(5, 15).Children(func() {
				caption(c, p.Query).Direction(passageDirection(p.Query, c.Direction())).FillWidth().Selectable()
			})
		}
		ui.Row(c.Key("toggle-row")).FillWidth().Wrap().AlignItems(ui.Center).Justify(ui.SpaceBetween).Padding(0, 12, 3, 15).MinHeight(30).Gap(4).Children(func() {
			caption(c, direction)
			if showToggle {
				textAction(c.Key("original"), label, 11, p.Original, false, func() {
					p.Original = !p.Original
					if p.Original {
						p.FullOriginal = fullOnOpen
					}
				}, !full).Expanded(p.Original)
			}
		})
	})
}

func inputLineHeight(c *ui.Context) float32 {
	return popupTextHeight(c, "", 1, textSize(c, inputBodySize), 1.5)
}
func (q *queryWindow) readableInputHeight(c *ui.Context) float32 {
	h := max(q.layout.header.Bounds(c).H, 7+30+4+textSize(c, 11)*1.5)
	if q.page.Result.Kind != "" || q.errorText != "" || q.visibleLoading(c.Now()) {
		h += inputLineHeight(c) + 10
	}
	return h
}

func (q *queryWindow) editor(c *ui.Context) {
	lines := 4
	if textSize(c, 1) >= 2 {
		lines = 2
	}
	ui.Column(c.Key("writing")).FillWidth().Shrink(0).Bind(&q.layout.header).Padding(7, 15, 0, 15).Children(func() {
		field := ui.TextAreaBase(c.Key(q.editorID), &q.text).Direction(passageDirection(q.text, c.Direction())).KeepScrollbars(true).Label("要翻译的文字").Placeholder("输入或粘贴文字…").FontSize(textSize(c, 13)).LineHeight(1.5).FillWidth().Lines(1, lines).MinHeight(30).Shrink(0).Padding(4, 0).PaddingEnd(10).Radius(0).Background(ui.Transparent).BorderWidth(0, 0, 1, 0).BorderColor(controlBorder(c)).FocusRing(false).Bind(&q.inputFocus).AutoFocus()
		if field.Focused() {
			field.BorderWidth(0, 0, 2, 0).BorderColor(c.Theme().Focus)
		}
		composing := field.Composing()
		if composing != q.composing || field.Changed() || q.text != q.lastInput {
			q.composing = composing
			q.inputChanged()
		}
		if count := q.inputCountLabel(); count != "" {
			caption(c, count).FillWidth().TextAlign(ui.End).FontFeatures("tnum")
		}
		caption(c, q.directionLabel()).Margin(4, 0, 0, 0)
		if q.hint != "" {
			caption(c, q.hint).FillWidth()
		}
	})
}

func (q *queryWindow) errorView(c *ui.Context) {
	message := q.errorText
	if message == translate.ErrNetwork.Error() {
		message = "无法连接翻译服务"
	}
	ui.Column(c).FillWidth().Role(ui.RoleRegion).Label("翻译错误").Gap(4).Children(func() {
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
			interfaceIcon(c, popupAlert, 14, c.Theme().Danger)
			ui.Text(c, message).MinWidth(0).FontSize(textSize(c, 13)).LineHeight(1.5)
			if q.errorKind == "network" && strings.TrimSpace(q.page.Query) != "" {
				label := "重试翻译"
				if q.ocr {
					label = "重试查译"
				}
				retryButton(c.Key("retry"), label, 11, false, func() { q.request(q.page.Query, 0) })
			}
		})
		if message == "未读取到选中文字" {
			detail := "请重新划词。"
			if q.app.prefs.InputEnabled {
				detail = "请重新划词，或手动输入文字。"
			}
			caption(c, detail).FillWidth()
		}
		if q.errorKind == "network" {
			detail := "请检查网络后重试。"
			if q.mode == translate.Input {
				detail = "原文已保留。" + detail
			}
			caption(c, detail).FillWidth()
		}
		if q.errorKind == "validation" && q.mode == translate.Selection && errors.Is(translate.Validate(q.page.Query), translate.ErrTooLong) {
			label := "请缩小选区后重新划词"
			if q.ocr {
				label = "请缩小选区或修改原文"
			}
			caption(c, label).FillWidth()
		}
		for _, label := range q.selectionRecoveryLabels() {
			retryButton(c.Key(label), label, 11, false, func() {
				if label == "打开系统设置" {
					_ = mygo.Shell.OpenExternal("x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility")
				} else {
					q.app.openInput("")
				}
			})
		}
	})
}
