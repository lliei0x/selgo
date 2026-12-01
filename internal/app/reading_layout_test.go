package app

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func TestVocabularyUsesDefinitionSizeAndThemeScrollbar(t *testing.T) {
	for _, mode := range []string{"light", "dark"} {
		a := testApp()
		a.prefs.Appearance = mode
		page := newPage(1, "glass")
		page.Result = translate.Result{Kind: translate.DictionaryKind, Dictionary: &translate.Dictionary{
			Headword: "glass", US: "ɡlæs", USAudio: "sample",
			Groups: []translate.SenseGroup{
				{POS: "n.", Meanings: []string{"玻璃；玻璃杯；一杯之量；玻璃器皿，玻璃制品；玻璃保护面；眼镜，透镜；气压表，晴雨表"}},
				{POS: "v.", Meanings: []string{"用玻璃覆盖，给……装玻璃；（尤指在打猎时）用望远镜观察周围环境"}},
				{POS: "释义", Meanings: []string{"【名】（Glass）格拉斯（人名）；也指玻璃制造者所用的材料。"}},
			},
			Synonyms: []translate.RelatedWord{{Word: "mirror"}, {Word: "vitrum"}, {Word: "image"}, {Word: "to reflect"}},
			Related:  []translate.RelatedWord{{Word: "glassy"}, {Word: "glassblower"}, {Word: "glassmaker"}},
		}}
		q := &queryWindow{app: a, mode: translate.Selection, page: page}
		var termWidth float32
		tt := ui.NewTester(func(c *ui.Context) {
			q.view(c)
			termWidth, _ = c.MeasureText(0, ui.Span{Text: "glassmaker", Font: c.Theme().Font, Size: textSize(c, cardBodySize)})
		}, 320, 235)
		tt.SetScale(1.5)
		tt.Scroll(160, 180, 0, 10000)
		tt.Move(301, 17)
		tt.Frame()
		last, ok := tt.AccessByRole(ui.RoleButton, "glassmaker")
		if !ok || last.Bounds.Y < 0 || last.Bounds.Y+last.Bounds.H > 235 || page.Scroll.MaxY <= 0 || page.Scroll.Y != page.Scroll.MaxY {
			t.Fatalf("last term not reachable: %s %+v %+v", mode, last.Bounds, page.Scroll)
		}
		savePolishFrame(t, tt, "glass-"+mode)
		panel, _ := tt.AccessByRole(ui.RoleRegion, "词典释义")
		x, y := panel.Bounds.X+panel.Bounds.W-4, panel.Bounds.Y+panel.Bounds.H-12
		tm := familyNamed(a.prefs.ThemeFamily).version(a.prefs, a.darkAppearance()).query
		checkColor := func(want ui.Color) {
			t.Helper()
			got := tt.Image().RGBAAt(int(x*1.5), int(y*1.5))
			if got.R != want.R || got.G != want.G || got.B != want.B {
				t.Errorf("%s scrollbar at %.1f,%.1f: got %v want %v", mode, x, y, got, want)
			}
		}

		checkColor(tm.ScrollbarStyle.Hover)
		tt.Press(x, y)
		checkColor(tm.Accent)
		tt.Release(x, y)
		if math.Abs(float64(last.Bounds.W)-(math.Ceil(float64(termWidth))+8)) > 1 {
			t.Errorf("term measured at a different size to the definition: %s width %g, text %g", mode, last.Bounds.W, termWidth)
		}
	}
}

func TestSettingsShortcutEntryReflectsFeatureAvailability(t *testing.T) {
	a := testApp()
	s := &settingsWindow{app: a, tab: "general"}
	tt := ui.NewTester(s.view, 600, 440)
	for _, state := range []struct{ enabled, applying bool }{{true, false}, {false, false}, {true, true}} {
		a.prefs.InputEnabled, a.featuresApplying = state.enabled, state.applying
		tt.Frame()
		entry, ok := tt.Access("更改输入快捷键")
		if !ok || entry.Role != ui.RoleButton || entry.Disabled != state.applying {
			t.Fatal("shortcut control disagrees with input availability", state, entry)
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, "打开输入翻译"); ok {
			t.Fatal("general settings retained the removed input launch action")
		}
		for _, label := range []string{"划词翻译", "输入翻译", "显示浮动翻译按钮"} {
			if info, ok := tt.AccessByRole(ui.RoleSwitch, label); !ok {
				t.Fatal("feature controls use inconsistent semantics", label, info)
			}
		}
	}
	a.featuresApplying = false
	a.prefs.InputEnabled = true
	a.system.TextScale = 2
	tt.Frame()
	tt.Scroll(400, 280, 0, 180)
	if rect, ok := tt.Find("显示浮动翻译按钮"); !ok || rect.X < 0 || rect.X+rect.W > 600 || rect.H <= 30 {
		t.Fatal("large selection option did not wrap", rect)
	}
	tt.Scroll(400, 280, 0, 420)
	if rect, ok := tt.Find("更改输入快捷键"); !ok || rect.X < 0 || rect.X+rect.W > 600 || rect.Y < 0 || rect.Y+rect.H > 440 {
		t.Fatal("large input shortcut cannot be reached by scrolling", rect)
	}
}

func TestReadingDisclosuresExposeStateAndSupportKeyboard(t *testing.T) {
	a := testApp()
	page := newPage(1, "Selected source")
	page.Result = translate.Result{Kind: translate.TranslationKind, Text: "译文"}
	q := &queryWindow{app: a, mode: translate.Selection, page: page}
	tt := ui.NewTester(q.view, 340, 300)
	if info, ok := tt.Access("查看原文"); !ok || info.Role != ui.RoleButton || info.Expanded {
		t.Fatal("collapsed source lacks disclosure semantics", info)
	}
	if err := tt.Click("查看原文"); err != nil {
		t.Fatal(err)
	}
	if info, ok := tt.Access("收起原文"); !ok || !info.Expanded || !page.Original {
		t.Fatal("expanded source state was not exposed", info)
	}
	tt.Key(0, ui.KeySpace)
	if page.Original || tt.HasText(page.Query) {
		t.Fatal("focused disclosure could not be collapsed with Space")
	}
}

func TestWordChipsWrapAndRemainReachable(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		t.Run(fmt.Sprintf("scale-%g", scale), func(t *testing.T) {
			a := testApp()
			a.system.TextScale = scale
			page := previewPage()
			longWord := strings.Repeat("longrelatedword", 16)
			page.Result.Dictionary.Forms = []translate.WordForm{{Name: "过去分词", Word: strings.Repeat("longwordform", 8)}}
			page.Result.Dictionary.Synonyms = []translate.RelatedWord{{Word: "lucky"}, {Word: "fortunate"}}
			page.Result.Dictionary.Related = []translate.RelatedWord{{Word: longWord, Meaning: "形容词释义"}, {Word: longWord, Meaning: "名词释义"}, {Word: "last"}}
			lookups := 0
			view := func(c *ui.Context) {
				a.theme(c)
				ui.Column(c).Fill().Children(func() {
					testCard(c, page, cardActions{Lookup: func(word string) {
						if word != longWord {
							t.Fatal("lookup source changed", word)
						}
						lookups++
					}}, func() {})
				})
			}

			tt := ui.NewTester(view, 340, 2600)
			if rect, ok := tt.Find(longWord); !ok || rect.X < 0 || rect.X+rect.W > 340 || rect.H <= float32(30*scale) {
				t.Fatal("long chip did not wrap inside the narrow window", rect)
			}
			for _, hidden := range []string{"词条信息", "GRE", "过去分词", page.Result.Dictionary.Forms[0].Word} {
				if tt.HasText(hidden) {
					t.Fatal("obsolete metadata is still visible", hidden)
				}
			}
			first, ok := tt.AccessByRole(ui.RoleButton, "lucky")
			second, ok2 := tt.AccessByRole(ui.RoleButton, "fortunate")
			if !ok || !ok2 || second.Bounds.Y < first.Bounds.Y || (first.Bounds.Y == second.Bounds.Y && first.Bounds.X+first.Bounds.W >= second.Bounds.X) || (scale == 1 && first.Bounds.Y != second.Bounds.Y) || first.Bounds.W >= second.Bounds.W {
				t.Fatal("short words did not share a line at their own widths", first.Bounds, second.Bounds)
			}
			if err := tt.Click(longWord); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, ui.KeyEnter)
			if lookups != 2 {
				t.Fatal("wrapping word lost keyboard action", lookups)
			}
			tt = ui.NewTester(view, 340, 300)
			tt.Scroll(240, 200, 0, 10000)
			if page.Scroll.Y <= 0 {
				t.Fatal("full details cannot be reached by scrolling", page.Scroll)
			}
			lastMeaning, visible := tt.Find("last")
			closeButton, closeVisible := tt.Find("置顶窗口")
			if !visible || !closeVisible || lastMeaning.Y < closeButton.Y+closeButton.H || lastMeaning.Y+lastMeaning.H > 300 {
				t.Fatal("last repeated meaning is not visible below the fixed header", lastMeaning, closeButton)
			}
			tt.Scroll(240, 200, 0, -10000)
			if rect, ok := tt.Find("复制全部释义"); !ok || rect.Y < 0 || rect.Y+rect.H > 300 {
				t.Fatal("dictionary details displaced copy", rect)
			}
		})
	}
}

func TestSynonymChipLooksUpPhraseAndBackRestoresScroll(t *testing.T) {
	page := previewPage()
	page.Result.Dictionary.Groups[0].Meanings = []string{strings.Repeat("完整释义。", 80)}
	page.Result.Dictionary.Synonyms = []translate.RelatedWord{{Word: "happy accident"}}
	q := &queryWindow{app: testApp(), mode: translate.Selection, page: page, pageID: page.ID, session: translate.NewSession(journeyTranslator{})}
	q.pinned = true
	defer q.dispose()
	tt := ui.NewTester(q.view, 360, 240)
	tt.Scroll(160, 160, 0, 10000)
	offset := page.Scroll.Y
	if err := tt.Click("happy accident"); err != nil {
		t.Fatal(err)
	}
	if offset <= 0 || q.page.Query != "happy accident" || !q.loading || len(q.history) != 1 {
		t.Fatal("chip did not start a lookup for the complete phrase")
	}
	if err := tt.Click("返回到〈" + page.Result.Dictionary.Headword + "〉"); err != nil {
		t.Fatal(err)
	}
	if q.page != page || q.page.Scroll.Y != offset || !tt.Focused("happy accident") || q.loading || len(q.history) != 0 {
		t.Fatal("return did not restore the dictionary page and its scroll offset")
	}
}
