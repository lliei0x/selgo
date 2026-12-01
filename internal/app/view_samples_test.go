package app

import (
	"math"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func settingsPreviewPage(kind string) *cardPage {
	if kind == "sentence" {
		p := newPage(1, "Good design helps people understand what they can do next, without making them stop to read a manual.")
		p.Result = translate.Result{Kind: translate.TranslationKind, Text: "好的设计让人一眼就知道接下来可以做什么，不必停下来翻看说明书。"}
		return p
	}
	if kind == "meanings" {
		p := newPage(1, "set")
		p.Result = translate.Result{Kind: translate.DictionaryKind, Dictionary: &translate.Dictionary{
			Headword: "set", UK: "set", US: "set", UKAudio: "preview", USAudio: "preview",
			Groups:   []translate.SenseGroup{{POS: "v.", Meanings: []string{"放置；设置；确定；（太阳等）落下"}}, {POS: "n.", Meanings: []string{"一套；一组；集合；布景"}}, {POS: "adj.", Meanings: []string{"固定的；规定的；准备好的"}}},
			Forms:    []translate.WordForm{{Name: "过去式", Word: "set"}, {Name: "过去分词", Word: "set"}, {Name: "现在分词", Word: "setting"}, {Name: "第三人称单数", Word: "sets"}},
			Synonyms: []translate.RelatedWord{{Word: "place"}, {Word: "put"}, {Word: "position"}, {Word: "establish"}, {Word: "determine"}},
		}}
		return p
	}
	return previewPage()
}

func previewPage() *cardPage {
	p := newPage(1, "serendipity")
	p.Result = translate.Result{Kind: translate.DictionaryKind, Source: "有道词典", Dictionary: &translate.Dictionary{Headword: "serendipity", UK: "ˌserənˈdɪpəti", US: "ˌserənˈdɪpəti", UKAudio: "preview", USAudio: "preview", Tags: []string{"GRE"}, Groups: []translate.SenseGroup{{POS: "n.", Meanings: []string{"意外发现美好事物的运气；机缘巧合"}}}, Forms: []translate.WordForm{{Name: "复数", Word: "serendipities"}}, Related: []translate.RelatedWord{{Word: "serendipitous", Meaning: "偶然发现的；意外收获的"}}}}
	return p
}

func measuredQueryHeight(q *queryWindow, width int) int {
	var height int
	tt := ui.NewTester(func(c *ui.Context) {
		q.view(c)
		height = int(math.Ceil(float64(q.preferredHeight(c))))
	}, width, 400)
	tt.Frame()
	return height
}

func testCard(c *ui.Context, p *cardPage, a cardActions, copyAction func()) {
	a.Copy = copyAction
	q := queryWindow{page: p, mode: translate.Selection}
	q.draw(c, a)
}
