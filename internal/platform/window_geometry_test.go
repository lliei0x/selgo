package platform

import "testing"

func TestFitWindowBounds(t *testing.T) {
	tests := []struct {
		name                  string
		bounds, work, want    Rect
		minWidth, minHeight   int
		wantWidth, wantHeight int
	}{
		{
			name: "1366x768 at 150 percent with taskbar",

			work:     Rect{Width: 910, Height: 480},
			bounds:   Rect{X: 25, Y: -100, Width: 860, Height: 680},
			minWidth: 600, minHeight: 440,
			want: Rect{X: 25, Width: 860, Height: 480}, wantWidth: 600, wantHeight: 440,
		},
		{
			name: "1920x1080 at 200 percent with taskbar",

			work:     Rect{Width: 960, Height: 500},
			bounds:   Rect{X: 250, Y: -50, Width: 460, Height: 600},
			minWidth: 340, minHeight: 300,
			want: Rect{X: 250, Width: 460, Height: 500}, wantWidth: 340, wantHeight: 300,
		},
		{
			name:     "work area smaller than resize minimum",
			work:     Rect{X: 100, Y: 25, Width: 300, Height: 220},
			bounds:   Rect{X: 900, Y: 700, Width: 460, Height: 600},
			minWidth: 340, minHeight: 300,
			want: Rect{X: 100, Y: 25, Width: 300, Height: 220}, wantWidth: 300, wantHeight: 220,
		},
		{
			name: "settings minimum in a limited work area",

			work:     Rect{X: 25, Y: 30, Width: 580, Height: 420},
			bounds:   Rect{X: -100, Y: -100, Width: 860, Height: 680},
			minWidth: 600, minHeight: 440,
			want: Rect{X: 25, Y: 30, Width: 580, Height: 420}, wantWidth: 580, wantHeight: 420,
		},
		{
			name:     "negative display origin and top dock",
			work:     Rect{X: -1440, Y: -875, Width: 1440, Height: 875},
			bounds:   Rect{X: -100, Y: -1000, Width: 460, Height: 600},
			minWidth: 340, minHeight: 300,
			want: Rect{X: -460, Y: -875, Width: 460, Height: 600}, wantWidth: 340, wantHeight: 300,
		},
		{
			name:     "valid geometry is preserved",
			work:     Rect{X: 2000, Y: 25, Width: 1280, Height: 875},
			bounds:   Rect{X: 2200, Y: 100, Width: 920, Height: 730},
			minWidth: 680, minHeight: 480,
			want: Rect{X: 2200, Y: 100, Width: 920, Height: 730}, wantWidth: 680, wantHeight: 480,
		},
		{
			name:     "one logical pixel work area",
			work:     Rect{X: 12, Y: 20, Width: 1, Height: 1},
			bounds:   Rect{Width: 460, Height: 600},
			minWidth: 340, minHeight: 300,
			want: Rect{X: 12, Y: 20, Width: 1, Height: 1}, wantWidth: 1, wantHeight: 1,
		},
		{
			name:     "unavailable work area",
			bounds:   Rect{X: 50, Y: 60, Width: 460, Height: 600},
			minWidth: 340, minHeight: 300,
			want: Rect{X: 50, Y: 60, Width: 460, Height: 600}, wantWidth: 340, wantHeight: 300,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bounds, minWidth, minHeight := FitWindowBounds(tt.bounds, tt.work, tt.minWidth, tt.minHeight)
			if bounds != tt.want || minWidth != tt.wantWidth || minHeight != tt.wantHeight {
				t.Fatalf("geometry = %v, minimum = %dx%d; want %v, minimum = %dx%d", bounds, minWidth, minHeight, tt.want, tt.wantWidth, tt.wantHeight)
			}
			if tt.work.Width > 0 && tt.work.Height > 0 {
				if !tt.work.Contains(Point{bounds.X, bounds.Y}) || !tt.work.Contains(Point{bounds.X + bounds.Width - 1, bounds.Y + bounds.Height - 1}) {
					t.Fatalf("window %v escapes work area %v", bounds, tt.work)
				}
				if minWidth > bounds.Width || minHeight > bounds.Height {
					t.Fatalf("minimum %dx%d exceeds fitted bounds %v", minWidth, minHeight, bounds)
				}
			}
		})
	}
}
