package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func TestQueryStatesAcrossThemeVersions(t *testing.T) {
	for _, family := range families {
		for _, version := range append([]themeVersion{family.light}, family.dark...) {
			for _, scene := range []string{"word", "sentence", "input"} {
				for _, state := range []string{"empty", "loading", "error", "result"} {
					if state == "empty" && scene != "input" {
						continue
					}
					t.Run(family.name+"/"+version.name+"/"+scene+"/"+state, func(t *testing.T) {
						a := testApp()
						a.prefs.ThemeFamily = family.name
						a.systemDark = version.theme.Dark
						if a.systemDark {
							switch family.name {
							case "Catppuccin":
								a.prefs.CatppuccinDark = version.name
							case "Rosé Pine":
								a.prefs.RosePineDark = version.name
							}
						}
						q := designQuery(a, scene, state)
						width := queryWidth
						tt := ui.NewTester(q.view, width, measuredQueryHeight(q, width))
						if _, ok := tt.Access("置顶窗口"); !ok {
							t.Fatal("missing pin")
						}
						label := "复制译文"
						if scene == "word" {
							label = "复制全部释义"
						}
						_, copyable := tt.AccessByRole(ui.RoleButton, label)
						_, retry := tt.AccessByRole(ui.RoleButton, "重试翻译")
						if copyable != (state == "result") || retry != (state == "error") || tt.HasText("正在翻译…") != q.loading {
							t.Fatal("incorrect actions", tt.Texts())
						}
						if scene == "sentence" && !tt.HasText("译成中文") {
							t.Fatal("lost sentence context")
						}
						if scene == "input" && !tt.Focused("要翻译的文字") {
							t.Fatal("reading update stole input focus")
						}
						if scene == "word" && state == "result" {
							phone, _ := tt.Find("/ˈmɑːrdʒɪn/")
							meaning, _ := tt.Find("页边空白，书页的边缘。")
							if phone.W <= 0 || phone.Y+phone.H > meaning.Y {
								t.Fatal("missing phonetic above meanings", phone, meaning)
							}
						}
						if family.name == "Claude" {
							savePolishFrame(t, tt, family.name+"-"+version.name+"-"+scene+"-"+state)
						}
					})
				}
			}
		}
	}
}

func designQuery(a *Application, scene, state string) *queryWindow {
	q := &queryWindow{app: a, mode: translate.Selection, page: newPage(1, "margin")}
	switch scene {
	case "word":
		if state == "result" {
			q.page.Result = translate.Result{Kind: translate.DictionaryKind, Dictionary: &translate.Dictionary{
				Headword: "margin", US: "ˈmɑːrdʒɪn", USAudio: "fixture",
				Groups:   []translate.SenseGroup{{POS: "n.", Meanings: []string{"页边空白，书页的边缘。", "余地，回旋的空间。"}}},
				Synonyms: []translate.RelatedWord{{Word: "edge"}, {Word: "border"}},
			}}
		}
	case "sentence":
		q.page.Query = "The reader pencilled a note in the margin."
		if state == "result" {
			q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: "读者用铅笔在页边写下了一条笔记。"}
		}
	case "input":
		q.mode = translate.Input
		if state != "empty" {
			q.text = "请在页边留一点空白。"
		}
		q.lastInput, q.page.Query = q.text, q.text
		if state == "result" {
			q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: "Please leave a little space in the margin."}
		}
	}
	q.loading = state == "loading"
	if state == "error" {
		q.errorKind, q.errorText = "network", translate.ErrNetwork.Error()
	}

	return q
}
