package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"selgo/internal/config"
)

type themeVersion struct {
	name  string
	theme ui.Theme
	query ui.Theme
}

type themeFamily struct {
	name  string
	light themeVersion
	dark  []themeVersion
}

var families = []themeFamily{
	{"Claude", palette("Light", false, "#faf9f5", "#f0eee6", "#302e29", "#6d695f", "#bc5b3d", "#89513a", "#ad4540"),
		[]themeVersion{
			palette("Dark", true, "#262624", "#20201e", "#f3f0e8", "#bcb7ac", "#da8e73", "#c4a58e", "#e58d84"),
		}},
	{"ChatGPT", palette("Light", false, "#ffffff", "#f4f5f4", "#202522", "#606864", "#0169cc", "#40756b", "#ae4444", chatGPTBlue),
		[]themeVersion{
			palette("Dark", true, "#212121", "#191b1a", "#f0f3f1", "#b0bab5", "#339cff", "#94c1b2", "#eb9393", chatGPTBlue),
		}},
	{"Catppuccin", palette("Latte", false, "#eff1f5", "#e6e9ef", "#4c4f69", "#5c5f77", "#8839ef", "#179299", "#d20f39"),
		[]themeVersion{
			palette("Mocha", true, "#1e1e2e", "#181825", "#cdd6f4", "#a6adc8", "#cba6f7", "#94e2d5", "#f38ba8"),
			palette("Frappé", true, "#303446", "#292c3c", "#c6d0f5", "#a5adce", "#ca9ee6", "#81c8be", "#e78284"),
			palette("Macchiato", true, "#24273a", "#1e2030", "#cad3f5", "#a5adcb", "#c6a0f6", "#8bd5ca", "#ed8796"),
		}},
	{"Rosé Pine", palette("Dawn", false, "#faf4ed", "#f2e9e1", "#464261", "#797593", "#b4637a", "#286983", "#ad4658"),
		[]themeVersion{
			palette("Main", true, "#191724", "#1f1d2e", "#e0def4", "#908caa", "#ebbcba", "#9ccfd8", "#eb6f92"),
			palette("Moon", true, "#232136", "#2a273f", "#e0def4", "#a6a0b5", "#ea9a97", "#9ccfd8", "#eb6f92"),
		}},
	{"Vercel", palette("Light", false, "#ffffff", "#f5f5f5", "#171717", "#666666", "#171717", "#565656", "#b52b39"),
		[]themeVersion{
			palette("Dark", true, "#0a0a0a", "#171717", "#ededed", "#a3a3a3", "#ededed", "#b5b5b5", "#ff939b"),
		}},
	{"Everforest", palette("Light", false, "#fdf6e3", "#efebd4", "#5c6a72", "#6b766e", "#8da101", "#35a77c", "#f85552"),
		[]themeVersion{
			palette("Dark", true, "#2d353b", "#232a2e", "#d3c6aa", "#9da99d", "#a7c080", "#83c092", "#e67e80"),
		}},
}

var chatGPTBlue = ui.Hex("#3a83f7")

func (a *Application) solidAccent(c *ui.Context) (fill, mark ui.Color) {
	t := c.Theme()
	if a.prefs.ThemeFamily == "ChatGPT" && !a.system.HighContrast && !c.Preferences().HighContrast {
		if !t.Dark {
			return chatGPTBlue, ui.RGB(255, 255, 255)
		}
		return chatGPTBlue, ui.RGB(0, 0, 0)
	}
	return t.Accent, t.AccentText
}

func familyNamed(name string) *themeFamily {
	for i := range families {
		if families[i].name == name {
			return &families[i]
		}
	}
	return &families[0]
}

func (f *themeFamily) version(p config.Preferences, dark bool) themeVersion {
	if !dark {
		return f.light
	}
	var saved string
	switch f.name {
	case "Catppuccin":
		saved = p.CatppuccinDark
	case "Rosé Pine":
		saved = p.RosePineDark
	default:
		return f.dark[0]
	}
	for _, v := range f.dark {
		if v.name == saved {
			return v
		}
	}
	return f.dark[0]
}

func palette(name string, dark bool, base, well, ink, secondary, raw, aux, danger string, solid ...ui.Color) themeVersion {
	t := *ui.LightTheme()
	pole := ui.RGB(0, 0, 0)
	if dark {
		t = *ui.DarkTheme()
		pole = ui.RGB(255, 255, 255)
	}
	t.Surface, t.Background = ui.Hex(base), ui.Hex(well)
	tint := ui.Hex(raw)
	if len(solid) > 0 {
		tint = solid[0]
	}
	t.Selection = t.Surface.Mix(tint, 0.12)
	readable := func(color ui.Color, ratio float64) ui.Color {
		for step := 0; step <= 100; step++ {
			c := color.Mix(pole, float32(step)/100)
			if contrastRatio(c, t.Surface) >= ratio && contrastRatio(c, t.Background) >= ratio && contrastRatio(c, t.Selection) >= ratio {
				return c
			}
		}
		return pole
	}
	t.Text, t.TextMuted = readable(ui.Hex(ink), 4.55), readable(ui.Hex(secondary), 4.55)
	t.Accent, t.Success, t.Danger = readable(ui.Hex(raw), 4.55), readable(ui.Hex(aux), 4.55), readable(ui.Hex(danger), 4.55)
	t.Focus, t.Border = readable(ui.Hex(raw), 3.1), readable(t.Surface.Mix(ui.Hex(ink), 0.46), 3.1)
	t.SurfaceHover = t.Surface.Mix(ui.Hex(ink), 0.055)
	t.SurfacePressed = t.Selection
	t.AccentText = t.Surface
	t.AccentHover, t.AccentPressed = t.Accent.Mix(pole, 0.10), t.Accent.Mix(pole, 0.18)
	t.InactiveAccent = t.Accent
	t.Radius = 7
	t.TooltipDelay = 450 * time.Millisecond
	setScrollbarColors(&t)
	query := queryPalette(name, t)
	if len(solid) > 0 {

		query.SurfaceHover = t.Surface.Mix(tint, 0.135)
		query.SurfacePressed = t.Surface.Mix(tint, 0.15)
	}
	return themeVersion{name: name, theme: t, query: query}
}

func queryPalette(version string, t ui.Theme) ui.Theme {
	t.SurfaceHover = t.Surface.Mix(t.Accent, 0.16)
	t.SurfacePressed = t.Surface.Mix(t.Accent, 0.20)

	switch version {
	case "Latte":
		t.Surface, t.Background, t.Text = ui.Hex("#f5f6fa"), ui.Hex("#e9ebf2"), ui.Hex("#3c3e53")
		t.Accent, t.Selection, t.Focus = ui.Hex("#6320bc"), ui.Hex("#e4dcf4"), ui.Hex("#7734d5")
		t.Border, t.Danger = ui.Hex("#74788d"), ui.Hex("#b20f36")
		t.SurfaceHover, t.SurfacePressed = ui.Hex("#dbcfef"), ui.Hex("#d1c1ea")
	case "Mocha":
		t.Surface, t.Background, t.Text, t.TextMuted = ui.Hex("#232334"), ui.Hex("#2b2a3d"), ui.Hex("#d9dcf4"), ui.Hex("#aeb3cd")
		t.Accent, t.Selection, t.Focus = ui.Hex("#d3b3fa"), ui.Hex("#373044"), ui.Hex("#cba6f7")
		t.Border = ui.Hex("#8f93a9")
		t.SurfaceHover, t.SurfacePressed = ui.Hex("#473a55"), ui.Hex("#554365")
	}
	t.ScrollbarStyle = ui.ScrollbarStyle{TrackWidth: 8, ThumbWidth: 4, MinLength: 18}
	setScrollbarColors(&t)
	return t
}

func setScrollbarColors(t *ui.Theme) {
	thumb := t.Accent
	for step := 1; step < 20; step++ {
		tint := t.Surface.Mix(t.Accent, float32(step)/20)
		if contrastRatio(tint, t.Surface) >= 3 && contrastRatio(tint, t.Background) >= 3 {
			thumb = tint
			break
		}
	}
	t.Scrollbar = thumb
	t.ScrollbarStyle.Thumb = thumb
	t.ScrollbarStyle.Hover = thumb.Mix(t.Accent, 0.4)
	t.ScrollbarStyle.Active = t.Accent
}
