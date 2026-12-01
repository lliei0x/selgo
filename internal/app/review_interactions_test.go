package app

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"selgo/internal/config"
	"selgo/internal/translate"
)

func TestShortWordCardFitsSingleDefinition(t *testing.T) {
	q := designQuery(testApp(), "word", "result")
	q.page.Result.Dictionary = &translate.Dictionary{Headword: "edge", US: "edʒ", USAudio: "fixture", Groups: []translate.SenseGroup{{POS: "n.", Meanings: []string{"边缘。"}}}}
	width := queryWidth
	height := measuredQueryHeight(q, width)
	tt := ui.NewTester(q.view, width, height)
	meaning, ok := tt.Find("边缘。")
	gap := float32(height) - meaning.Y - meaning.H
	savePolishFrame(t, tt, "short-word")
	t.Logf("short word %d × %d DIP, bottom gap %.1f DIP", width, height, gap)
	if !ok || width != 320 || height > 90 || gap > 16 || gap < 4 || q.page.Scroll.MaxY > 1 {
		t.Fatal("short definition does not fit closely", meaning, q.page.Scroll.MaxY)
	}
	for _, label := range []string{"播放美式发音", "复制全部释义", "置顶窗口"} {
		item, ok := tt.Access(label)
		if !ok || item.Bounds.W < 32 || item.Bounds.H < 32 || item.Bounds.X+item.Bounds.W > float32(width) {
			t.Fatal(label, item.Bounds)
		}
	}
}

func TestInputDisplaysBothTranslationDirections(t *testing.T) {
	for _, test := range []struct{ text, result, title string }{
		{"", "", "中英互译"},
		{"  ", "", "中英互译"},
		{"Good morning.", "早上好。", "译成中文"},
		{"明早开会。", "Meet tomorrow morning.", "译成英文"},
		{"请 review PR", "Please review the PR.", "译成英文"},
	} {
		q := designQuery(testApp(), "input", "empty")
		q.text, q.lastInput, q.page.Query = test.text, test.text, test.text
		if test.result != "" {
			q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: test.result}
		}
		tt := ui.NewTester(q.view, queryWidth, 180)
		if !tt.HasText(test.title) || !tt.Focused("要翻译的文字") {
			t.Errorf("wrong input heading or focus for %q: %v", test.text, tt.Texts())
		}
		if test.result != "" {
			result, ok := tt.AccessByRole(ui.RoleRegion, "译文")
			if !ok || !tt.HasText(test.result) || q.page.Result.CopyText() != test.result {
				t.Errorf("missing translated result for %q: %v", test.text, result)
			}
		}
		if test.title == "译成中文" {
			savePolishFrame(t, tt, "input-english-to-chinese")
		}
	}
}

func TestWordCardAdaptsWithinReadingWidth(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		a := testApp()
		a.system.TextScale = scale
		q := designQuery(a, "word", "result")
		d := q.page.Result.Dictionary
		limit := queryWidth
		size := func() (int, int) { return limit, measuredQueryHeight(q, limit) }
		w, h := size()
		tt := ui.NewTester(q.view, w, h)
		chip, ok := tt.AccessByRole(ui.RoleButton, "border")
		if !ok || chip.Bounds.X+chip.Bounds.W > float32(w) || chip.Bounds.Y+chip.Bounds.H > float32(h) || q.page.Scroll.MaxY > 2 {
			t.Fatal("short word chips do not fit", scale, w, h, chip.Bounds, q.page.Scroll)
		}
		d.Groups[0].Meanings[0] = strings.Repeat("需要换行的完整释义。", 150)
		longWidth, longHeight := size()
		if longWidth != limit || longHeight <= h {
			t.Fatal("long entry did not regain reading space", scale, w, h, longWidth, longHeight)
		}
		tt = ui.NewTester(q.view, longWidth, longHeight)
		if q.page.Scroll.MaxY <= 0 || !tt.HasText(d.Groups[0].Meanings[0]) {
			t.Fatal("long definition must remain scrollable and complete", scale)
		}
	}
}

func TestLookupWaitSharesDebounceDeadline(t *testing.T) {
	q := designQuery(testApp(), "input", "empty")
	q.session = translate.NewSession(journeyTranslator{})
	defer q.dispose()
	tt := ui.NewTester(q.view, 464, 300)
	q.loading = true
	q.showLoadingAt = tt.Now().Add(lookupDelay)
	tt.Frame()
	tt.Advance(299 * time.Millisecond)
	if tt.HasText("正在翻译…") {
		t.Fatal("short response flashed a spinner")
	}
	q.loading = false
	q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: "Ready"}
	tt.Frame()
	if !tt.HasText("Ready") || tt.HasText("正在翻译…") {
		t.Fatal("fast result delayed")
	}
	q.page = newPage(3, "changed")
	q.loading = true
	q.showLoadingAt = tt.Now().Add(lookupDelay)
	tt.Frame()
	tt.Advance(299 * time.Millisecond)
	if _, ok := tt.AccessByRole(ui.RoleButton, "复制译文"); ok || tt.HasText("正在翻译…") {
		t.Fatal("stale copy or premature wait")
	}
	tt.Advance(time.Millisecond)
	if !tt.HasText("正在翻译…") {
		t.Fatal("wait started another debounce")
	}
	tt.Compose("候选", 1)
	tt.Advance(time.Second)
	if tt.HasText("正在翻译…") {
		t.Fatal("stale wait survived composition")
	}
}

func TestCounterTracksCommittedUnicodeInput(t *testing.T) {
	q := designQuery(testApp(), "input", "empty")
	tt := ui.NewTester(q.view, 380, 170)
	for _, test := range []struct {
		n       int
		compose bool
		want    string
	}{{2699, false, ""}, {2700, false, "2,700 / 3,000"}, {3000, false, "3,000 / 3,000"}, {3001, false, ""}, {2700, true, ""}, {12, false, ""}} {
		q.text = strings.Repeat("界", test.n-1) + "😀"
		q.lastInput = q.text
		q.composing = test.compose
		if got := q.inputCountLabel(); got != test.want {
			t.Fatal(test.n, got, test.want)
		}
		if !test.compose {
			if test.n > 3000 {
				q.errorKind = "validation"
				q.errorText = "超限"
			} else {
				q.errorKind = ""
				q.errorText = ""
			}
			tt.Frame()
			if tt.HasText(" / 3,000") != (test.want != "") {
				t.Fatal("wrong rendered counter", test)
			}
			if test.want != "" {
				if _, ok := tt.Find(test.want); !ok {
					t.Fatal(test.want)
				}
				if test.n == 2700 {
					savePolishFrame(t, tt, "input-limit-counter")
				}
			}
		}
	}
}

func TestFontSearchOpensAtSelectedAndArrowsOnlyNavigate(t *testing.T) {
	a := testApp()
	for i := 0; i < 60; i++ {
		a.fontNames = append(a.fontNames, fmt.Sprintf("Test Sans %02d", i))
	}
	a.prefs.Font = "Test Sans 55"
	a.fontSet[a.prefs.Font] = true
	s := &settingsWindow{app: a, tab: "appearance", fontSearch: "old unmatched filter"}
	tt := ui.NewTester(s.view, 780, 640)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("选择字体")
	savePolishFrame(t, tt, "font-selected-visible")
	pick, ok := tt.AccessByRole(ui.RoleRadio, "Test Sans 55")
	if s.fontSearch != "" || !tt.Focused("搜索字体") || !ok || pick.Bounds.H <= 0 || pick.Bounds.Y < 0 || pick.Bounds.Y+pick.Bounds.H > 640 {
		t.Fatal("selected font not revealed", s.fontSearch, pick.Bounds)
	}
	tt.Type("Test Sans 0")
	tt.Key(0, ui.KeyDown)
	if !tt.Focused("Test Sans 00") {
		t.Fatal("Down did not enter first match")
	}
	tt.Key(0, ui.KeyDown)
	if !tt.Focused("Test Sans 01") || a.prefs.Font != "Test Sans 55" || !s.showFonts {
		t.Fatal("navigation selected a font")
	}
	tt.Key(0, ui.KeyEnter)
	if a.prefs.Font != "Test Sans 01" || s.showFonts || !tt.Focused("选择字体") {
		t.Fatal("commit or focus return failed")
	}
	click("选择字体")
	tt.Type("Test Sans 0")
	tt.Key(0, ui.KeyUp)
	if !tt.Focused("Test Sans 09") {
		t.Fatal("Up did not enter last match")
	}
	tt.Key(0, ui.KeyEscape)
	if a.prefs.Font != "Test Sans 01" || s.showFonts || !tt.Focused("选择字体") {
		t.Fatal("cancel lost original selection")
	}
}

func TestScopedEmptySearchActionsAndHighlight(t *testing.T) {
	a := testApp()
	s := &settingsWindow{app: a, tab: "appearance"}
	tt := ui.NewTester(s.view, 780, 640)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("missing")
	click("清除搜索")
	if s.search != "" || !tt.Focused("搜索设置") {
		t.Fatal("settings clear lost focus")
	}
	tt.Type("字体")
	savePolishFrame(t, tt, "settings-search-match")
	click("选择字体")
	tt.Type("missing")
	click("清除搜索")
	if s.fontSearch != "" || s.search != "字体" || !tt.Focused("搜索字体") || !tt.HasText("系统默认") {
		t.Fatal("font clear affected wrong search")
	}
	for _, tc := range []struct {
		label, term string
		bold        []string
	}{{"自定义字体和字体", " 字体 ", []string{"字体", "字体"}}, {"Claude", "LaU", []string{"lau"}}, {"K-font", "k", []string{"K"}}, {"普通", "字体", nil}} {
		sp := matchSpans(tc.label, tc.term)
		var words []string
		var full strings.Builder
		for _, run := range sp {
			full.WriteString(run.Text)
			if run.Weight == 700 {
				words = append(words, run.Text)
			}
		}
		if !slices.Equal(words, tc.bold) || len(sp) > 0 && full.String() != tc.label {
			t.Fatal(tc, sp)
		}
	}
}

func TestSettingsSearchHighlightsCompleteShortcut(t *testing.T) {
	binding := platformShortcut("Alt+X")
	labels := []string{platformShortcut("Alt"), "+", "X"}
	type glyph struct {
		width float32
		ink   []byte
	}
	glyphs := func(query string) []glyph {
		t.Helper()
		s := &settingsWindow{app: testApp(), tab: "general"}
		tt := ui.NewTester(s.view, settingsWidth, settingsHeight)
		tt.Key(ui.Cmd, ui.KeyF)
		tt.Type(query)
		if _, ok := tt.AccessByRole(ui.RoleButton, "更改输入快捷键"); !ok {
			t.Fatal("search did not return the input shortcut", query)
		}
		var parts []glyph
		for _, label := range labels {
			box, ok := tt.Find(label)
			if !ok {
				t.Fatalf("search %q hid %q", query, label)
			}
			parts = append(parts, glyph{box.W, controlPixels(tt, box)})
		}
		return parts
	}
	ordinary := glyphs("输入翻译")
	matched := glyphs(binding)
	partial := glyphs("+x")
	for i, label := range labels {
		if bytes.Equal(ordinary[i].ink, matched[i].ink) {
			t.Errorf("search for %s left %q unhighlighted", binding, label)
		}
	}

	if math.Abs(float64(partial[0].width-ordinary[0].width)) > 0.01 ||
		!bytes.Equal(partial[1].ink, matched[1].ink) || !bytes.Equal(partial[2].ink, matched[2].ink) {
		t.Fatal("partial shortcut match must highlight only the plus and the final key")
	}
}

func TestWordChipAndRetryContrastAndSize(t *testing.T) {
	for _, f := range families {
		for _, v := range append([]themeVersion{f.light}, f.dark...) {
			var rest, hover, press, ink ui.Color
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(&v.query)
				rest, hover, press, ink = accentSurface(c), c.Theme().SurfaceHover, c.Theme().SurfacePressed, actionInk(c)
				ui.Column(c).Fill().Children(func() {
					wordGroup(c, "近义词", []translate.RelatedWord{{Word: "edge"}}, 300, newPage(1, ""), func(string) {})
					retryButton(c, "重试翻译", cardCaptionSize, false, func() {})
				})
			}, 380, 300)
			if rest == hover || hover == press || press == rest {
				t.Fatal("indistinguishable fills", f.name, v.name)
			}
			for _, bg := range []ui.Color{rest, hover, press} {
				if contrastRatio(ink, bg) < 4.5 {
					t.Fatal("unreadable chip", f.name, v.name, ink, bg)
				}
			}
			chip, _ := tt.Access("edge")
			retry, _ := tt.Access("重试翻译")
			if chip.Bounds.H < 28 || retry.Bounds.H < 32 || retry.Bounds.W > 200 {
				t.Fatal("invalid hit areas", chip.Bounds, retry.Bounds)
			}
		}
	}
}

func TestCardTextBaselinesGroupsAndNumbering(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		a := testApp()
		a.system.TextScale = scale
		q := designQuery(a, "word", "result")
		d := q.page.Result.Dictionary
		d.Groups = []translate.SenseGroup{{POS: "n.", Meanings: []string{"first", "second"}}}
		var font string
		tt := ui.NewTester(func(c *ui.Context) { q.view(c); font = c.Theme().Font }, 780, 800)
		baseline := func(label string, size float32, weight int, lineHeight float32) float32 {
			t.Helper()
			rect, ok := tt.Find(label)
			if !ok {
				t.Fatal("missing", label)
			}
			f := ui.Font{Family: font, Size: size * float32(scale), Weight: weight, LineHeight: lineHeight}
			return rect.Y + ui.ShapeText(label, f, 0).Lines()[0].Baseline
		}
		if diff := math.Abs(float64(func() float32 {
			word, _ := tt.Find("margin")
			phone, _ := tt.Find("/ˈmɑːrdʒɪn/")
			return word.Y + word.H/2 - phone.Y - phone.H/2
		}())); diff > 1.1 {
			t.Fatal("word/IPA baseline", scale, diff)
		}
		if diff := math.Abs(float64(baseline("1.", 11, 400, 1.55) - baseline("first", 13, 400, 1.55))); diff > 1.1 {
			t.Fatal("number/meaning baseline", scale, diff)
		}
		for i := 3; i <= 99; i++ {
			d.Groups[0].Meanings = append(d.Groups[0].Meanings, fmt.Sprintf("meaning %d", i))
		}
		d.Groups = append(d.Groups, translate.SenseGroup{POS: "v.", Meanings: []string{"last meaning"}})
		tt.SetSize(780, 6500)
		tt.Frame()
		first, _ := tt.Find("first")
		last, _ := tt.Find("last meaning")
		pos, _ := tt.Find("动词")
		prev, _ := tt.Find("meaning 99")
		if !tt.HasText("100.") || first.X != last.X || pos.Y-prev.Y-prev.H < 7.5 {
			t.Fatal("group spacing or numbered gutter", scale, first, last, pos, prev)
		}
	}
}

func TestTrayHintUsesOnlyActiveBindingAndNamesConflicts(t *testing.T) {
	a, s, _ := settingsFixture(t)
	if m := a.trayInputItem(); m.Badge != platformShortcut(a.hotkeys.Active.Input) || m.Accelerator != "" {
		t.Fatal(m)
	}
	tt := ui.NewTester(s.view, 780, 640)
	for _, tc := range []struct {
		button, opposite string
		key              ui.Key
	}{{"更改划词快捷键", "输入翻译", ui.KeyX}, {"更改输入快捷键", "划词翻译", ui.KeyZ}} {
		if err := tt.Click(tc.button); err != nil {
			t.Fatal(err)
		}
		if a.trayInputItem().Badge != "" {
			t.Fatal("inactive binding still advertised")
		}
		tt.Key(ui.Alt, tc.key)
		if !strings.Contains(s.message, tc.opposite) || a.prefs.Shortcuts != config.Defaults().Shortcuts {
			t.Fatal(tc, s.message)
		}
		tt.Key(0, ui.KeyEscape)
		if a.trayInputItem().Badge != platformShortcut("Alt+X") {
			t.Fatal("restored binding absent")
		}
	}
}

func TestRecoveryPathSoftWrapCopiesOriginalRunes(t *testing.T) {
	path := "C:/用户 Test/一个很长的目录名字/example/config.json"
	tt := ui.NewTester(func(c *ui.Context) { recoveryPath(c, path, 130) }, 130, 230)
	first, _ := tt.Find("C:/")
	last, ok := tt.Find("config.json")
	if !ok || last.Y <= first.Y {
		t.Fatal("path did not wrap at directory boundaries", first, last)
	}
	tt.Press(first.X+0.1, first.Y+first.H/2)
	tt.Move(last.X+last.W-0.1, last.Y+last.H/2)
	tt.Release(last.X+last.W-0.1, last.Y+last.H/2)
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != path {
		t.Fatalf("wrapped path copied %q", tt.Clipboard())
	}
	copyData := pathCopyData([]ui.SelectedText{{Text: "C:/", End: 3}, {Text: "用户 Test/", Start: 1, End: 8}, {Text: "一个很长的目录名字/", End: 2}})
	data, err := copyData.Read(transfer.Text)
	if err != nil || string(data) != "C:/户 Test/一个" {
		t.Fatal("selection copy inserted separators", string(data), err)
	}
}

func controlPixels(tt *ui.Tester, box ui.Rect) []byte {
	r := image.Rect(int(box.X), int(box.Y), int(box.X+box.W), int(box.Y+box.H))
	crop := image.NewRGBA(r)
	draw.Draw(crop, r, tt.Image(), r.Min, draw.Src)
	return crop.Pix
}

func TestCopyCrossfadeDoesNotMoveHitArea(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		q := designQuery(testApp(), "word", "result")
		tt := ui.NewTester(q.view, 464, 320)
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
		tt.Advance(time.Second)
		before, _ := tt.Access("复制全部释义")
		idle := controlPixels(tt, before.Bounds)
		q.copyWith(func(string) error { return nil })
		tt.Frame()
		tt.Advance(45 * time.Millisecond)
		confirm, ok := tt.Access("已复制")
		if !ok || confirm.Bounds != before.Bounds {
			t.Fatal("copy hit area shifted", reduce, before, confirm)
		}
		middle := controlPixels(tt, confirm.Bounds)
		tt.Advance(160 * time.Millisecond)
		done := controlPixels(tt, confirm.Bounds)
		if bytes.Equal(done, idle) || bytes.Equal(done, middle) != reduce {
			t.Fatal("unexpected transition frames", reduce)
		}
		tt.Advance(3500 * time.Millisecond)
		tt.Advance(160 * time.Millisecond)
		last, ok := tt.Access("复制全部释义")
		if !ok || last.Bounds != before.Bounds || !bytes.Equal(idle, controlPixels(tt, last.Bounds)) {
			t.Fatal("copy action did not return to rest", reduce)
		}
	}
}

func TestScrollCuesFollowReadingPosition(t *testing.T) {
	for _, page := range []string{"settings", "dictionary"} {
		a := testApp()
		var state *ui.ScrollState
		var view func(*ui.Context)
		label := "当前页设置内容"
		if page == "settings" {
			s := &settingsWindow{app: a, tab: "general"}
			state = s.scrollState("general")
			view = s.view
		} else {
			q := designQuery(a, "word", "result")
			q.page.Result.Dictionary.Groups[0].Meanings = []string{strings.Repeat("完整释义", 150)}
			state = &q.page.Scroll
			view = q.view
			label = "词典释义"
		}
		tt := ui.NewTester(view, 600, 220)
		body, ok := tt.AccessByRole(ui.RoleRegion, label)
		if !ok {
			t.Fatal(page, label)
		}
		x := int(body.Bounds.X + body.Bounds.W/2)
		y := int(body.Bounds.Y) - 1
		before := tt.Image().RGBAAt(x, y)
		tt.Scroll(float32(x), body.Bounds.Y+20, 0, 120)
		tt.Frame()
		active := tt.Image().RGBAAt(x, y)
		if state.Y <= 0 || (page == "settings") != (before != active) {
			t.Fatal("edge did not respond", page, state.Y, body.Bounds, before, active)
		}
		tt.Scroll(float32(x), body.Bounds.Y+20, 0, -10000)
		tt.Frame()
		if state.Y != 0 || tt.Image().RGBAAt(x, y) != before {
			t.Fatal("edge did not reset", page)
		}
	}
}

func TestDirectionalNavigationMovesOnlyBody(t *testing.T) {
	a := testApp()
	q := designQuery(a, "sentence", "result")
	q.page.Result.Text = "Original translation"
	q.session = translate.NewSession(journeyTranslator{})
	defer q.dispose()
	tt := ui.NewTester(q.view, 464, 220)
	tt.SetPreferences(ui.Preferences{ReduceMotion: false})
	tt.Advance(time.Second)
	original, _ := tt.Find(q.page.Result.Text)
	closeBefore, _ := tt.Access("置顶窗口")
	q.rememberPage()
	q.page = newPage(2, "another word")
	q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: "Second translation"}
	q.enterX = 6
	tt.Frame()
	tt.Advance(25 * time.Millisecond)
	forward, ok := tt.Find("Second translation")
	tt.Advance(120 * time.Millisecond)
	rest, _ := tt.Find("Second translation")
	if !ok || forward.X <= rest.X || forward.X-rest.X > 6.1 {
		t.Fatal("forward motion", forward, rest)
	}
	q.back()
	tt.Frame()
	tt.Advance(25 * time.Millisecond)
	reverse, _ := tt.Find("Original translation")
	closeNow, _ := tt.Access("置顶窗口")
	if reverse.X >= original.X || original.X-reverse.X > 6.1 || closeBefore.Bounds != closeNow.Bounds {
		t.Fatal("return or fixed header", original, reverse, closeBefore, closeNow)
	}
}

func TestPickerMotionFollowsFlippedAnchor(t *testing.T) {
	for _, top := range []float32{8, 200} {
		open := false
		var panel ui.Rect
		var flipped bool
		tt := ui.NewTester(func(c *ui.Context) {
			anchor := ui.ButtonBase(c.Key("picker")).Label("open").Absolute().Top(top).Left(20).Size(90, 26).OnClick(func() { open = true })
			box := ui.Popover(c, anchor, &open, func() { ui.Text(c, "menu row").FontSize(14) })
			if box.Valid() {
				settingsPopup(c, box)
				box.Label("menu")
				target, _ := box.AttachedAnchors()
				flipped = target == ui.AnchorTopStart
				panel = box.Bounds()
			}
		}, 280, 240)
		tt.SetPreferences(ui.Preferences{ReduceMotion: false})
		if err := tt.Click("open"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(20 * time.Millisecond)
		early, _ := tt.Find("menu row")
		tt.Advance(150 * time.Millisecond)
		settled, _ := tt.Find("menu row")
		dy := early.Y - settled.Y
		if top < 100 && !(dy < 0 && dy >= -2.1) || top > 100 && !(dy > 0 && dy <= 2.1) {
			t.Fatal("wrong popup entry direction", top, dy, flipped, panel, early, settled)
		}
		tt.Key(0, ui.KeyEscape)
		if open || tt.HasText("menu row") {
			t.Fatal("popup did not dismiss immediately")
		}
	}
}

func TestRetryAndChipPaintTheirActualHoverAndPressStates(t *testing.T) {
	a := testApp()
	var rest, hover, press ui.Color
	tt := ui.NewTester(func(c *ui.Context) {
		a.queryTheme(c)
		rest, hover, press = accentSurface(c), c.Theme().SurfaceHover, c.Theme().SurfacePressed
		ui.Column(c).Fill().Background(c.Theme().Surface).Children(func() {
			wordGroup(c, "近义词", []translate.RelatedWord{{Word: "edge"}}, 300, newPage(1, ""), func(string) {})
			retryButton(c, "重试翻译", cardCaptionSize, false, func() {})
		})
	}, 380, 180)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for _, name := range []string{"edge", "重试翻译"} {
		info, _ := tt.Access(name)
		x, y := info.Bounds.X+3, info.Bounds.Y+info.Bounds.H/2
		assert := func(want ui.Color) {
			t.Helper()
			p := tt.Image().RGBAAt(int(x), int(y))
			if p.R != want.R || p.G != want.G || p.B != want.B {
				t.Fatalf("%s at %g,%g: got %v want %v", name, x, y, p, want)
			}
		}
		tt.Move(370, 165)
		if name == "edge" {
			assert(familyNamed(a.prefs.ThemeFamily).version(a.prefs, a.darkAppearance()).query.Surface)
		} else {
			assert(rest)
		}
		tt.Move(x, y)
		assert(hover)
		tt.Press(x, y)
		assert(press)
		tt.Release(x, y)
	}
}

func TestAudioRetryWrapsOnNarrowReadingSurface(t *testing.T) {
	page := previewPage()
	actions := cardActions{AudioError: translate.ErrAudio.Error(), AudioURL: "sample", Audio: func(string, string) {}}
	tt := ui.NewTester(func(c *ui.Context) {
		testTheme := *ui.LightTheme()
		testTheme.FontSize = 14
		c.SetTheme(&testTheme)
		ui.Column(c).Fill().Children(func() { testCard(c, page, actions, nil) })
	}, 464, 400)
	box, _ := tt.Access("重试发音")
	msg, _ := tt.Find(actions.AudioError)
	if box.Bounds.X <= msg.X+msg.W || box.Bounds.W >= 220 || box.Bounds.H < 32 {
		t.Fatal("wide audio retry lost compact row", msg, box.Bounds)
	}
	tt.SetSize(150, 400)
	box, _ = tt.Access("重试发音")
	msg, _ = tt.Find(actions.AudioError)
	if box.Bounds.Y < msg.Y+msg.H || math.Abs(float64(box.Bounds.X-msg.X)) > 1 {
		t.Fatal("narrow audio retry did not wrap to reading edge", msg, box.Bounds)
	}
}
