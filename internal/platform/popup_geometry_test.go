package platform

import "testing"

func TestPopupOpensBesideMouse(t *testing.T) {
	for _, test := range []struct {
		name          string
		cursor        Point
		work          Rect
		width, height int
		want          Rect
	}{
		{"ordinary", Point{500, 400}, Rect{Width: 1920, Height: 1080}, 360, 120, Rect{512, 412, 360, 120}},
		{"bottom right", Point{1900, 1060}, Rect{Width: 1920, Height: 1080}, 380, 120, Rect{1508, 928, 380, 120}},
		{"negative display", Point{-20, -70}, Rect{-1440, -900, 1440, 860}, 380, 120, Rect{-412, -202, 380, 120}},
		{"one pixel work area", Point{12, 20}, Rect{12, 20, 1, 1}, 380, 120, Rect{12, 20, 1, 1}},
		{"unknown work area", Point{500, 400}, Rect{}, 360, 120, Rect{512, 412, 360, 120}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := PlacePopup(test.cursor, test.work, test.width, test.height)
			if got != test.want {
				t.Fatalf("popup = %v, want %v", got, test.want)
			}
		})
	}
}

func TestPopupContentResizePreservesOpeningPosition(t *testing.T) {
	work := Rect{Width: 1920, Height: 1080}
	opening := PlacePopup(Point{1900, 1060}, work, 380, 120)
	long := ResizePopup(opening, work, 380, 600)
	if long.X != opening.X || long.Y != opening.Y || long.Height != 140 {
		t.Fatalf("growing moved the popup or escaped its work area: %v -> %v", opening, long)
	}
	cleared := ResizePopup(long, work, 380, 120)
	if cleared != opening {
		t.Fatalf("clearing changed its position: %v -> %v", opening, cleared)
	}
}

func TestPopupFitsSmallAndScaledWorkAreas(t *testing.T) {
	for _, work := range []Rect{{Width: 910, Height: 480}, {Width: 960, Height: 500}, {-1280, 24, 1280, 696}, {200, 50, 300, 220}, {12, 20, 1, 1}} {
		for _, cursor := range []Point{{work.X, work.Y}, {work.X + work.Width/2, work.Y + work.Height/2}, {work.X + work.Width - 1, work.Y + work.Height - 1}} {
			first := PlacePopup(cursor, work, 380, 120)
			for _, height := range []int{1, 120, 171, 450, 900} {
				got := ResizePopup(first, work, 380, height)
				if got.X != first.X || got.Y != first.Y {
					t.Fatalf("position changed: %v -> %v", first, got)
				}
				if !work.Contains(Point{got.X, got.Y}) || !work.Contains(Point{got.X + got.Width - 1, got.Y + got.Height - 1}) {
					t.Fatalf("popup %v escapes work area %v", got, work)
				}
			}
		}
	}
}

func TestPopupRecoversFromRemovedDisplay(t *testing.T) {
	got := ResizePopup(Rect{2200, 100, 380, 171}, Rect{Width: 1280, Height: 720}, 380, 171)
	if got != (Rect{888, 100, 380, 171}) {
		t.Fatalf("removed display recovery = %v", got)
	}
}
