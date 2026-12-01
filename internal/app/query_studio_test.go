package app

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

const studioSource = "She left a note in the margin for the next time she opened the book."
const studioTranslation = "她在页边留了一条笔记，给下一次翻开这本书的自己。"

func TestQueryStudioReferenceFrames(t *testing.T) {
	for _, appearance := range []string{"light", "dark"} {
		for _, scene := range []string{"word", "sentence", "input", "empty"} {
			a := testApp()
			a.prefs.Appearance = appearance
			q := designQuery(a, scene, "result")
			switch scene {
			case "word":
				d := q.page.Result.Dictionary
				d.Groups[0].Meanings = []string{"书页的边缘；页边的空白。", "余地；余量。"}
				d.Related = []translate.RelatedWord{{Word: "marginal"}, {Word: "marginally"}}
			case "sentence":
				q.page.Query, q.page.Result.Text = studioSource, studioTranslation
			case "input":
				q.text, q.lastInput, q.page.Query, q.page.Result.Text = studioTranslation, studioTranslation, studioTranslation, studioSource
			case "empty":
				q = designQuery(a, "input", "empty")
			}
			height := 0
			var editorScroll ui.ScrollState
			tt := ui.NewTester(func(c *ui.Context) {
				q.view(c)
				if q.mode == translate.Input {
					c.Resolve(q.inputFocus).TrackScroll(&editorScroll)
				}
				height = int(math.Ceil(float64(q.preferredHeight(c))))
			}, 320, 380)
			tt.Frame()
			tt.SetSize(320, height)
			tt.SetScale(1.5)
			tt.Frame()
			pin, ok := tt.Access("置顶窗口")
			if !ok || pin.Bounds.W != 32 || pin.Bounds.H != 32 || pin.Bounds.X < 279 {
				t.Fatal(appearance, scene, pin)
			}
			if q.page.Scroll.MaxY > 1 || editorScroll.MaxY > 1 {
				t.Fatal("short reference needs scrolling", scene, height, q.page.Scroll.MaxY, editorScroll.MaxY)
			}
			if scene == "empty" && height != 68 {
				t.Fatal("empty reference height", height)
			}
			tt.Advance(time.Second)
			savePolishFrame(t, tt, "studio-"+appearance+"-"+scene)
			switch scene {
			case "word":
				edge, _ := tt.Access("edge")
				tt.Move(edge.Bounds.X+3, edge.Bounds.Y+edge.Bounds.H/2)
			case "sentence":
				if err := tt.Click("查看原文"); err != nil {
					t.Fatal(err)
				}
				q.copyWith(func(text string) error {
					if text != studioTranslation {
						t.Fatal(text)
					}
					return nil
				})
				tt.Frame()
				tt.SetSize(320, height)
				if _, ok := tt.Access("收起原文"); !ok || !tt.HasText(studioSource) {
					t.Fatal("inline source missing")
				}
			case "input":
				if err := tt.Click("置顶窗口"); err != nil || !q.pinned {
					t.Fatal("pin", err)
				}
				tt.Move(1, 1)
			}
			tt.Advance(200 * time.Millisecond)
			if scene != "empty" {
				savePolishFrame(t, tt, "studio-"+appearance+"-"+scene+"-active")
			}
		}
	}
}

func TestFullSourceRestoresTranslationAndSourceScroll(t *testing.T) {
	a := testApp()
	a.system.TextScale = 2
	q := designQuery(a, "sentence", "result")
	q.page.Query = strings.Repeat(studioSource+"\n", 14)
	q.page.Result.Text = strings.Repeat(studioTranslation+"\n", 14)
	tt := ui.NewTester(q.view, 320, 380)
	tt.Scroll(130, 165, 0, 192)
	targetY := q.page.Scroll.Y
	if err := tt.Click("查看原文"); err != nil || !q.page.FullOriginal || targetY <= 0 {
		t.Fatal(err, targetY)
	}
	toolbar, _ := tt.Access("窗口操作")
	if toolbar.Bounds.W != 53 || !tt.HasText("译文") {
		t.Fatal("full source copy scope", toolbar.Bounds)
	}
	source, _ := tt.Find(q.page.Query)
	if source.W != 240 {
		t.Fatal("source width", source.W)
	}
	tt.Scroll(130, 165, 0, 145)
	sourceY := q.page.SourceScroll.Y
	q.copyWith(func(text string) error {
		if text != q.page.Result.Text {
			t.Fatal("copied source instead of translation")
		}
		return nil
	})
	tt.Frame()
	if q.page.SourceScroll.Y != sourceY || sourceY <= 0 {
		t.Fatal("copy disturbed source", sourceY, q.page.SourceScroll.Y)
	}
	if err := tt.Click("返回译文"); err != nil || q.page.Scroll.Y != targetY || !tt.Focused("查看原文") {
		t.Fatal("return failed", err, q.page.Scroll.Y, targetY)
	}
	if err := tt.Click("查看原文"); err != nil || q.page.SourceScroll.Y != sourceY {
		t.Fatal("source position lost", err, sourceY, q.page.SourceScroll.Y)
	}
	tt.Advance(150 * time.Millisecond)
	savePolishFrame(t, tt, "studio-large-source")
	tt.SetDirection(ui.RightToLeft)
	rail, _ := tt.Access("窗口操作")
	source, _ = tt.Find(q.page.Query)
	if rail.Bounds.X > 2 || source.X < rail.Bounds.X+rail.Bounds.W {
		t.Fatal("RTL rail", rail.Bounds, source)
	}
	savePolishFrame(t, tt, "studio-large-source-rtl")
}

func TestPassageDirection(t *testing.T) {
	for _, tc := range []struct {
		text string
		want ui.Direction
	}{{" 42 — English", ui.LeftToRight}, {" 42 — العربية", ui.RightToLeft}, {"中文", ui.LeftToRight}, {"123", ui.RightToLeft}} {
		if got := passageDirection(tc.text, ui.RightToLeft); got != tc.want {
			t.Errorf("%q direction %v, want %v", tc.text, got, tc.want)
		}
	}
}
