package app

import (
	"image"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func TestPinnedReadingKeepsTextSelection(t *testing.T) {
	q := designQuery(testApp(), "sentence", "result")
	q.page.Result.Text = "A pinned translation stays selectable."
	tt := ui.NewTester(q.view, 320, 180)
	tt.Move(300, 140)
	if tt.Cursor() == ui.CursorGrab {
		t.Fatal("unlocked drag cursor before pin")
	}
	if err := tt.Click("置顶窗口"); err != nil {
		t.Fatal(err)
	}
	tt.Move(300, 140)
	if tt.Cursor() != ui.CursorGrab {
		t.Fatal("pinned toolbar has no drag cursor")
	}
	r, ok := tt.Find(q.page.Result.Text)
	if !ok {
		t.Fatal("translation missing")
	}
	x, y := r.X+1, r.Y+8
	tt.Press(x, y)
	tt.Move(x+77, y)
	tt.Release(x+77, y)
	tt.Key(ui.Cmd, ui.KeyC)
	if copied := tt.Clipboard(); !strings.HasPrefix(copied, "A pinned") {
		t.Fatalf("drag region intercepted text selection: %q", copied)
	}
	if err := tt.Click("置顶窗口"); err != nil {
		t.Fatal(err)
	}
	tt.Move(300, 140)
	if tt.Cursor() == ui.CursorGrab {
		t.Fatal("unpin retained the drag cursor")
	}
}

func TestCardPronunciationInkAlignment(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		a := testApp()
		a.system.TextScale = scale
		q := designQuery(a, "word", "result")
		q.history = []*cardPage{newPage(1, "fast")}
		q.pinned = true
		q.page.Query = "rapid"
		q.page.Result.Dictionary.Headword = "rapid"
		q.page.Result.Dictionary.US = "ræpɪd"
		q.page.Result.Dictionary.Groups = []translate.SenseGroup{{POS: "adj.", Meanings: []string{"快的，迅速的；（移动，活动）快速的"}}, {POS: "n.", Meanings: []string{"急流，湍滩；高速交通工具"}}}
		q.page.Result.Dictionary.Synonyms = []translate.RelatedWord{{Word: "fast"}, {Word: "ready"}, {Word: "quick"}}
		q.page.Result.Dictionary.Related = []translate.RelatedWord{{Word: "rapidly"}, {Word: "rapidity"}, {Word: "rapidness"}}
		tt := ui.NewTester(q.view, 320, measuredQueryHeight(q, 320))
		tt.SetScale(1.5)
		tt.Move(310, 225)
		phone, hasPhone := tt.Find("/ræpɪd/")
		audio, hasAudio := tt.Access("播放美式发音")
		back, hasBack := tt.Access("返回到〈fast〉")
		if !hasPhone || !hasAudio || !hasBack || audio.Bounds.W != 32 || audio.Bounds.H != 32 || back.Bounds.W != 32 {
			t.Fatal("missing header text or hit target", phone, audio.Bounds, back.Bounds)
		}
		im := tt.Image()
		center := func(r ui.Rect) float64 {
			t.Helper()
			b := image.Rectangle{}
			for y := int(math.Ceil(float64(r.Y * 1.5))); y < int((r.Y+r.H)*1.5); y++ {
				for x := int(math.Ceil(float64(r.X * 1.5))); x < int((r.X+r.W)*1.5); x++ {
					v := im.RGBAAt(x, y)
					if v.R < 165 && v.G < 165 {
						b = b.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			if b.Empty() {
				t.Fatal("no painted ink in", r)
			}
			return float64(b.Min.Y+b.Max.Y) / 3
		}
		diff := center(audio.Bounds) - center(phone)
		t.Logf("text scale %.0f%%, speaker minus IPA center %.2f DIP", scale*100, diff)
		if math.Abs(diff) > 1 {
			t.Errorf("visible speaker and pronunciation out of alignment: %.2f DIP", diff)
		}
		if scale == 1 {
			savePolishFrame(t, tt, "rapid-back")
			a.prefs.ThemeFamily = "ChatGPT"
			tt.Frame()
			savePolishFrame(t, tt, "rapid-chatgpt")
		}
	}
}
