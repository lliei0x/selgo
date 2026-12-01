package platform

func FitWindowBounds(bounds, work Rect, minWidth, minHeight int) (Rect, int, int) {
	if work.Width <= 0 || work.Height <= 0 {
		return bounds, minWidth, minHeight
	}
	minWidth = min(max(minWidth, 0), work.Width)
	minHeight = min(max(minHeight, 0), work.Height)
	bounds.Width = min(max(bounds.Width, max(minWidth, 1)), work.Width)
	bounds.Height = min(max(bounds.Height, max(minHeight, 1)), work.Height)
	bounds.X = max(work.X, min(bounds.X, work.X+work.Width-bounds.Width))
	bounds.Y = max(work.Y, min(bounds.Y, work.Y+work.Height-bounds.Height))
	return bounds, minWidth, minHeight
}

func PopupWorkArea(work Rect) Rect {
	if work.Width <= 0 || work.Height <= 0 {
		return work
	}
	mx, my := min(12, (work.Width-1)/2), min(12, (work.Height-1)/2)
	return Rect{X: work.X + mx, Y: work.Y + my, Width: work.Width - 2*mx, Height: work.Height - 2*my}
}

func PlacePopup(cursor Point, work Rect, width, height int) Rect {
	area := PopupWorkArea(work)
	width, height = max(1, width), max(1, height)
	if area.Width <= 0 || area.Height <= 0 {
		return Rect{X: cursor.X + 12, Y: cursor.Y + 12, Width: width, Height: height}
	}
	width, height = min(width, area.Width), min(height, area.Height)
	x, y := cursor.X+12, cursor.Y+12
	if x+width > area.X+area.Width {
		x = cursor.X - width - 12
	}
	if y+height > area.Y+area.Height {
		y = cursor.Y - height - 12
	}
	x = max(area.X, min(x, area.X+area.Width-width))
	y = max(area.Y, min(y, area.Y+area.Height-height))
	return Rect{X: x, Y: y, Width: width, Height: height}
}

func ResizePopup(bounds, work Rect, width, height int) Rect {
	area := PopupWorkArea(work)
	width, height = max(1, width), max(1, height)
	if area.Width <= 0 || area.Height <= 0 {
		bounds.Width, bounds.Height = width, height
		return bounds
	}
	if bounds.X < area.X || bounds.X >= area.X+area.Width {
		bounds.X = max(area.X, min(bounds.X, area.X+area.Width-min(width, area.Width)))
	}
	if bounds.Y < area.Y || bounds.Y >= area.Y+area.Height {
		bounds.Y = max(area.Y, min(bounds.Y, area.Y+area.Height-min(height, area.Height)))
	}
	bounds.Width = min(width, area.X+area.Width-bounds.X)
	bounds.Height = min(height, area.Y+area.Height-bounds.Y)
	return bounds
}
