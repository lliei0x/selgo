package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"selgo/internal/platform"
	"selgo/internal/translate"
)

func TestDraggedPopupResizesFromCurrentDisplay(t *testing.T) {
	g := popupGeometry{bounds: platform.Rect{X: -330, Y: 600, Width: 320, Height: 78}, work: platform.Rect{X: -1440, Width: 1440, Height: 860}, userPlaced: true}
	if got := g.targetBounds(320, 78); got != g.bounds {
		t.Fatal("moving panel snapped back", got)
	}
	want := platform.Rect{X: -332, Y: 528, Width: 320, Height: 320}
	if got := g.targetBounds(320, 320); got != want {
		t.Fatal("resized panel lost its toolbar or used its old monitor", got, want)
	}
	g.bounds.X, g.bounds.Y = -950, 260
	want.X, want.Y = -950, 260
	if got := g.targetBounds(320, 320); got != want {
		t.Fatal("growth moved a panel with enough space", got, want)
	}
}

func TestPinnedOCRBoundsKeepOriginAndLimitGrowth(t *testing.T) {
	g := popupGeometry{
		bounds:     platform.Rect{X: -202, Y: 680, Width: 202, Height: 78},
		work:       platform.Rect{X: -1280, Width: 1280, Height: 780},
		userPlaced: true, fixedOrigin: true,
	}
	want := platform.Rect{X: -202, Y: 680, Width: 202, Height: 100}
	if got := g.targetBounds(320, 260); got != want {
		t.Fatalf("pinned card moved or exceeded remaining work area: got %+v, want %+v", got, want)
	}
}

func TestInputOpeningReservesReadableGrowthWithoutMovingLater(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		a := testApp()
		a.system.TextScale = scale
		q := &queryWindow{app: a, mode: translate.Input}
		q.page = newPage(1, "你好")
		q.page.Result = translate.Result{Kind: translate.TranslationKind, Text: "Hello"}
		minimum := 0
		ui.NewTester(func(c *ui.Context) {
			a.theme(c)
			minimum = int(math.Ceil(float64(q.readableInputHeight(c))))
		}, 388, 320)
		for _, work := range []platform.Rect{{Width: 1920, Height: 1080}, {X: -1440, Y: -900, Width: 1440, Height: 860}, {Width: 910, Height: 480}} {
			cursor := platform.Point{X: work.X + work.Width - 20, Y: work.Y + work.Height - 20}
			opening := q.openingBounds(cursor, work, 380, 120)
			if opening.Height != 120 {
				t.Fatal("reserving growth enlarged the empty window", opening)
			}
			grown := platform.ResizePopup(opening, work, 380, minimum)
			if grown.X != opening.X || grown.Y != opening.Y || grown.Height < minimum {
				t.Fatal("result cannot grow to readable height at its opening position", opening, grown)
			}
			if !work.Contains(platform.Point{X: grown.X + grown.Width - 1, Y: grown.Y + grown.Height - 1}) {
				t.Fatal("reserved popup escaped the work area", grown)
			}
			if cleared := platform.ResizePopup(grown, work, 380, 120); cleared != opening {
				t.Fatal("clearing moved the input window", cleared)
			}
		}
	}
}
