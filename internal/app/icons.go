package app

import "github.com/egoist/mygo/ui"

const (
	primaryIconSize = 18
	detailIconSize  = 14
)

func interfaceIcon(c *ui.Context, icon *ui.SVG, size float32, ink ui.Color) ui.Element {
	return ui.Icon(c, icon).Size(size, size).Shrink(0).TextColor(ink).AccessHidden(true)
}

// Lucide 0.468.0. See LICENSE-lucide.txt for the icon license.
func lineIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

const pinPath = `<path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/>`

var (
	settingsSearchIcon     = lineIcon(`<circle cx="10.5" cy="10.5" r="7"/><path d="m16 16 5 5"/>`)
	settingsGeneralIcon    = lineIcon(`<path d="M20 7h-9" /><path d="M14 17H5" /><circle cx="17" cy="17" r="3" /><circle cx="7" cy="7" r="3" />`)
	settingsAppearanceIcon = lineIcon(`<path d="M11 17a4 4 0 0 1-8 0V5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2Z" /><path d="M16.7 13H19a2 2 0 0 1 2 2v4a2 2 0 0 1-2 2H7" /><path d="M 7 17h.01" /><path d="m11 8 2.3-2.3a2.4 2.4 0 0 1 3.404.004L18.6 7.6a2.4 2.4 0 0 1 .026 3.434L9.9 19.8" />`)
	settingsBookIcon       = lineIcon(`<path d="M12 7v14" /><path d="M3 18a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h5a4 4 0 0 1 4 4 4 4 0 0 1 4-4h5a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1h-6a3 3 0 0 0-3 3 3 3 0 0 0-3-3z" />`)
	popupAlert             = lineIcon(`<path d="m12 4 9 15H3zM12 9v4m0 3v.1"/>`)
	popupCopy              = lineIcon(`<rect width="14" height="14" x="8" y="8" rx="2" ry="2" /><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2" />`)
	popupCheck             = lineIcon(`<path d="M20 6 9 17l-5-5" />`)
	popupClose             = lineIcon(`<path d="M18 6 6 18" /><path d="m6 6 12 12" />`)
	popupAudio             = lineIcon(`<path d="M11 4.702a.705.705 0 0 0-1.203-.498L6.413 7.587A1.4 1.4 0 0 1 5.416 8H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2.416a1.4 1.4 0 0 1 .997.413l3.383 3.384A.705.705 0 0 0 11 19.298z" /><path d="M16 9a5 5 0 0 1 0 6" /><path d="M19.364 18.364a9 9 0 0 0 0-12.728" />`)
	popupClear             = lineIcon(`<path d="m7 21-4.3-4.3c-1-1-1-2.5 0-3.4l9.6-9.6c1-1 2.5-1 3.4 0l5.6 5.6c1 1 1 2.5 0 3.4L13 21" /><path d="M22 21H7" /><path d="m5 11 9 9" />`)
	popupPin               = lineIcon(pinPath)
	popupPinned            = lineIcon(`<g fill="currentColor">` + pinPath + `</g>`)
	chevronDown            = lineIcon(`<path d="m6 9 6 6 6-6" />`)
	chevronRight           = lineIcon(`<path d="m9 18 6-6-6-6" />`)
	popupBack              = lineIcon(`<path d="m15 18-6-6 6-6"/>`)
)
