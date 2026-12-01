package app

import (
	"math"
	"strconv"
	"strings"

	"selgo/internal/translate"

	"github.com/egoist/mygo/ui"
)

type cardPage struct {
	ID           uint64
	Query        string
	Result       translate.Result
	Original     bool
	historyBytes int
	Scroll       ui.ScrollState
	SourceScroll ui.ScrollState
	FullOriginal bool
	originGroup  string
	originIndex  int
	restoreFocus bool
	linkFocus    ui.Handle
}

func newPage(id uint64, query string) *cardPage {
	return &cardPage{ID: id, Query: query}
}

type cardActions struct {
	BackLabel    string
	Back, Copy   func()
	EnterX       float32
	Audio        func(string, string)
	Lookup       func(string)
	AudioVoice   string
	AudioURL     string
	AudioLoading bool
	AudioError   string
}

func dictionaryView(c *ui.Context, page *cardPage, a cardActions, width float32) {
	d := page.Result.Dictionary
	ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).GapX(7).Children(func() {
		a.backButton(c)
		ui.Text(c, d.Headword).MaxWidth(width).MinWidth(0).FontSize(textSize(c, cardHeadingSize)).FontWeight(600).LineHeight(1.25)
		phonetic := strings.Trim(d.US, " /")
		if phonetic != "" || d.USAudio != "" {
			size := textSize(c, cardCaptionSize)
			ui.Row(c).MaxWidth(width).AlignItems(ui.Center).Gap(1).Children(func() {
				if phonetic != "" {
					ui.Text(c, "/"+phonetic+"/").MinWidth(0).FontSize(size).TextColor(c.Theme().TextMuted).LineHeight(1.45)
				}
				if d.USAudio != "" {
					label := "播放美式发音"
					busy := a.AudioLoading && a.AudioVoice == "美式"
					if busy {
						label = "正在加载美式发音"
					}
					button := ui.ButtonBase(c.Key("voice")).Label(label).Tooltip(label).Disabled(busy || a.Audio == nil).OnClick(func() { a.Audio("美式", d.USAudio) })
					var offset float32
					if phonetic != "" {

						metrics := (ui.Font{Family: c.Theme().Font, Size: size}).Metrics()
						offset = (metrics.Ascent-metrics.Descent)/2 - size/4
					}
					iconFace(c, button, false, func(iconSize float32, ink ui.Color) {
						if busy {
							ui.Spinner(c).Size(iconSize, iconSize).Translate(0, offset)
						} else {
							interfaceIcon(c, popupAudio, iconSize, ink).Translate(0, offset)
						}
					}, 13, 20)
				}
			})
		}
	})
	if a.AudioError != "" && !a.AudioLoading {
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).GapX(6).Children(func() {
			ui.Text(c, a.AudioError).MaxWidth(width).FontSize(textSize(c, cardCaptionSize)).TextColor(c.Theme().Danger)
			retryButton(c.Key("audio-retry"), "重试发音", cardCaptionSize, a.Audio == nil || a.AudioURL == "", func() { a.Audio(a.AudioVoice, a.AudioURL) })
		})
	}
	count := senseCount(d)
	number := 0
	marker := numberColumnWidth(c, count)
	for i, g := range d.Groups {
		gap := float32(3)
		if i > 0 {
			gap = 8
		}
		ui.Row(c).FillWidth().Margin(gap, 0, 0, 0).Gap(6).AlignItems(ui.Baseline).Children(func() {
			if pos := translate.DisplayPOS(g.POS); pos != "" {
				ui.Text(c, pos).MaxWidth(width * 0.35).FontSize(textSize(c, cardCaptionSize)).LineHeight(1.55).TextColor(c.Theme().TextMuted)
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				for _, m := range g.Meanings {
					number++
					ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Baseline).Children(func() {
						if count > 1 {
							ui.Text(c, strconv.Itoa(number)+".").Width(marker).Shrink(0).FontSize(textSize(c, cardCaptionSize)).LineHeight(1.55).TextColor(c.Theme().TextMuted).TextAlign(ui.End).FontFeatures("tnum")
						}
						ui.Text(c, readingMeaning(c, m)).Grow(1).MinWidth(0).FontSize(textSize(c, cardBodySize)).LineHeight(1.55).Selectable()
					})
				}
			})
		})
	}
	if len(d.Synonyms)+len(d.Related) > 0 {
		ui.Column(c).FillWidth().Margin(8, 0, 0, 0).Children(func() {
			wordGroup(c, "近义词", d.Synonyms, width, page, a.Lookup)
			wordGroup(c, "相关词", d.Related, width, page, a.Lookup)
		})
	}
}

func readingScroll(c *ui.Context, state *ui.ScrollState, label string) ui.Element {
	return ui.Scroll(c).TrackScroll(state).Label(label).Role(ui.RoleRegion).Focusable()
}

func numberColumnWidth(c *ui.Context, count int) float32 {
	if count < 2 {
		return 0
	}
	sample := strings.Repeat("8", len(strconv.Itoa(count))) + "."
	w, _ := c.MeasureText(0, ui.Span{Text: sample, Font: c.Theme().Font, Size: textSize(c, cardCaptionSize), Features: "tnum"})
	return float32(math.Ceil(float64(w))) + 1
}

func senseCount(d *translate.Dictionary) int {
	n := 0
	for _, g := range d.Groups {
		n += len(g.Meanings)
	}
	return n
}

func wordGroup(c *ui.Context, label string, words []translate.RelatedWord, width float32, page *cardPage, lookup func(string)) {
	if len(words) == 0 {
		return
	}
	size := textSize(c, cardBodySize)
	labelWidth := min(3*size, width*0.45)
	available := max(1, width-labelWidth-8)
	ui.Row(c.Key(label)).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
		ui.Text(c, label).Width(labelWidth).Shrink(0).Padding(max(0, (28-size*1.55)/2), 0).FontSize(size).LineHeight(1.55).TextColor(c.Theme().TextMuted)
		ui.Row(c).Grow(1).MinWidth(0).Wrap().GapX(4).GapY(2).AlignItems(ui.Center).Children(func() {
			for i, entry := range words {
				btn := ui.ButtonBase(c.Key(i)).Label(entry.Word).Disabled(lookup == nil).MaxWidth(available).MinHeight(28).Center().Padding(0).FocusRing(false)
				if page.originGroup == label && page.originIndex == i {
					btn.Bind(&page.linkFocus)
					if page.restoreFocus {
						page.linkFocus.Focus(c)
						page.restoreFocus = false
					}
				}
				btn.OnClick(func() { page.originGroup, page.originIndex = label, i; lookup(entry.Word) })
				if entry.Meaning != "" {
					btn.Tooltip(entry.Meaning).Description(entry.Meaning)
				}

				w, _ := c.MeasureText(0, ui.Span{Text: entry.Word, Font: c.Theme().Font, Size: size})
				btn.Width(min(available, float32(math.Ceil(float64(w)))+8)).Children(func() {
					face := ui.Row(c).FillWidth().Padding(1, 4).Center()
					styleFace(c, face, btn, false)
					face.Children(func() {
						ui.Text(c, entry.Word).FillWidth().MinWidth(0).FontSize(size).LineHeight(1.35).TextColor(actionInk(c))
					})
				})
			}
		})
	})
}

func readingMeaning(c *ui.Context, meaning string) string {
	if textSize(c, cardBodySize) < 24 || strings.Contains(meaning, "\n") {
		return meaning
	}
	return clauseBreaks.Replace(meaning)
}

var clauseBreaks = strings.NewReplacer("；", "；\n", ";", ";\n")

func popupTextHeight(c *ui.Context, text string, width, size, lineHeight float32) float32 {
	return spanHeight(c, ui.Span{Text: text, Font: c.Theme().Font, Size: size}, width, lineHeight)
}

func spanHeight(c *ui.Context, span ui.Span, width, lineHeight float32) float32 {
	_, height := c.MeasureText(max(1, width), span)
	span.Text = "Ag国"
	_, oneLine := c.MeasureText(0, span)
	lines := float32(math.Ceil(float64(height / max(1, oneLine))))
	return max(1, lines) * max(span.Size*lineHeight, oneLine)
}
