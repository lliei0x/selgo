package app

import (
	"math"

	"github.com/egoist/mygo"

	"selgo/internal/platform"
	"selgo/internal/translate"
)

const (
	queryWidth        = 320
	settingsWidth     = 780
	settingsHeight    = 640
	settingsMinWidth  = 600
	settingsMinHeight = 420
)

func (a *Application) fitWindow(w *mygo.Window) {
	if w == nil {
		return
	}
	work := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
	if work.Width <= 0 || work.Height <= 0 {
		return
	}
	bounds := w.Bounds()
	bounds.X = work.X + (work.Width-bounds.Width)/2
	bounds.Y = work.Y + (work.Height-bounds.Height)/2
	fitted, minWidth, minHeight := platform.FitWindowBounds(platform.Rect(bounds), platform.Rect(work), settingsMinWidth, settingsMinHeight)

	w.SetMinimumSize(minWidth, minHeight)
	w.SetBounds(mygo.Rectangle(fitted))
}

type popupGeometry struct {
	bounds        platform.Rect
	work          platform.Rect
	width, height int
	ready, queued bool
	userPlaced    bool
	fixedOrigin   bool
	ocrAnchor     *platform.Rect
}

func (g popupGeometry) targetBounds(width, height int) platform.Rect {
	if g.fixedOrigin {
		bounds := g.bounds
		if g.work.Width <= 0 || g.work.Height <= 0 {
			bounds.Width, bounds.Height = width, height
		} else if g.work.Contains(platform.Point{X: bounds.X, Y: bounds.Y}) {
			bounds.Width = min(width, g.work.X+g.work.Width-bounds.X)
			bounds.Height = min(height, g.work.Y+g.work.Height-bounds.Y)
		}
		return bounds
	}
	if !g.userPlaced {
		if g.ocrAnchor != nil {
			return placeOCRPopup(*g.ocrAnchor, g.work, width, height)
		}
		return platform.ResizePopup(g.bounds, g.work, width, height)
	}

	if g.bounds.Width == width && g.bounds.Height == height {
		return g.bounds
	}
	bounds := g.bounds
	bounds.Width, bounds.Height = width, height
	fitted, _, _ := platform.FitWindowBounds(bounds, platform.PopupWorkArea(g.work), 1, 1)
	return fitted
}

func setPopupBounds(w *mygo.Window, bounds platform.Rect) {
	if !w.IsMovable() {
		w.SetMovable(true)
		defer w.SetMovable(false)
	}
	w.SetBounds(mygo.Rectangle(bounds))
}

func (q *queryWindow) preparePlacement(placement *ocrPlacement) {
	if q.win == nil || q.closed {
		return
	}
	cursor := mygo.Screen.CursorScreenPoint()
	work := mygo.Screen.DisplayNearestPoint(cursor).WorkArea
	size := q.win.Bounds()
	bounds := q.openingBounds(platform.Point(cursor), platform.Rect(work), size.Width, size.Height)
	q.geometry = popupGeometry{bounds: bounds, work: platform.Rect(work), width: size.Width, height: size.Height, ready: true}
	if placement != nil {
		q.geometry.work, q.geometry.ocrAnchor = placement.work, &placement.box
		bounds = q.geometry.targetBounds(size.Width, size.Height)
		q.geometry.bounds = bounds
	}
	setPopupBounds(q.win, bounds)
	q.win.OnMove(func() {
		if q.closed || !q.pinned {
			return
		}
		current := q.win.Bounds()
		g := &q.geometry
		if current.X == g.bounds.X && current.Y == g.bounds.Y {
			return
		}
		g.bounds = platform.Rect(current)
		g.work = platform.Rect(mygo.Screen.DisplayMatching(current).WorkArea)
		g.userPlaced = true
	})
}

func placeOCRPopup(box, work platform.Rect, width, height int) platform.Rect {
	const gap = 8
	area := platform.PopupWorkArea(work)
	bounds := platform.Rect{X: box.X, Y: box.Y + box.Height + gap, Width: width, Height: height}
	if area.Width <= 0 || area.Height <= 0 {
		return bounds
	}
	below := area.Y + area.Height - bounds.Y
	above := box.Y - gap - area.Y
	if height > below && above > below {
		bounds.Height = min(height, max(1, above))
		bounds.Y = box.Y - gap - bounds.Height
	} else if below > 0 {
		bounds.Height = min(height, below)
	}
	if bounds.Height < 78 {
		bounds.Height = height
	}
	fitted, _, _ := platform.FitWindowBounds(bounds, area, 1, 1)
	return fitted
}

func (q *queryWindow) openingBounds(cursor platform.Point, work platform.Rect, width, height int) platform.Rect {
	reservedHeight := height
	if q.mode == translate.Input {
		reservedHeight = max(height, int(math.Ceil(128*float64(q.app.textScale()))))
	}
	anchor := platform.PlacePopup(cursor, work, width, reservedHeight)
	return platform.ResizePopup(anchor, work, width, height)
}

func (q *queryWindow) requestLayout(width, height int) {
	if q.closed || q.win == nil || !q.geometry.ready {
		return
	}
	g := &q.geometry
	g.fixedOrigin = q.pinned && q.ocr
	g.width, g.height = max(1, width), max(1, height)
	if g.queued || g.targetBounds(g.width, g.height) == g.bounds {
		return
	}
	g.queued = true
	q.win.Update(func() {
		g.queued = false
		if q.closed || q.win.IsDestroyed() {
			return
		}
		target := g.targetBounds(g.width, g.height)
		if target != g.bounds {
			g.bounds = target
			setPopupBounds(q.win, target)
		}
	})
}

func (a *Application) displaysChanged() {
	if a.quit {
		return
	}
	if a.ocr != nil && a.ocr.selecting {
		a.cancelOCR(true)
	}
	if s := a.settings; s != nil && s.win != nil && !s.win.IsDestroyed() {
		bounds := s.win.Bounds()
		work := mygo.Screen.DisplayMatching(bounds).WorkArea
		fitted, minWidth, minHeight := platform.FitWindowBounds(platform.Rect(bounds), platform.Rect(work), settingsMinWidth, settingsMinHeight)
		s.win.SetMinimumSize(minWidth, minHeight)
		if fitted != platform.Rect(bounds) {
			s.win.SetBounds(mygo.Rectangle(fitted))
		}
	}
	if q := a.query; q != nil && q.geometry.ready && !q.closed {
		g := &q.geometry
		g.work = platform.Rect(mygo.Screen.DisplayMatching(mygo.Rectangle(g.bounds)).WorkArea)
		fitted, _, _ := platform.FitWindowBounds(g.bounds, platform.PopupWorkArea(g.work), 1, 1)
		if fitted != g.bounds {
			g.bounds = fitted
			setPopupBounds(q.win, fitted)
		}
		q.requestLayout(g.width, g.height)
	}
	a.redraw()
}
