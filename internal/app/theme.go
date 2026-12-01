package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *Application) darkAppearance() bool {
	if a.prefs.Appearance == "dark" {
		return true
	}
	if a.prefs.Appearance == "light" {
		return false
	}
	return a.systemDark
}

func (a *Application) theme(c *ui.Context) *ui.Theme {
	return a.applyTheme(c, familyNamed(a.prefs.ThemeFamily).version(a.prefs, a.darkAppearance()).theme)
}
func (a *Application) queryTheme(c *ui.Context) {
	a.applyTheme(c, familyNamed(a.prefs.ThemeFamily).version(a.prefs, a.darkAppearance()).query)
}

func (a *Application) textScale() float32 {
	scale := float32(a.system.TextScale)
	if scale <= 0 {
		scale = 1
	}
	return scale * a.prefs.FontScale()
}

func (a *Application) applyTheme(c *ui.Context, theme ui.Theme) *ui.Theme {
	theme.Font = systemFont()
	theme.FontSize = baseFontSize * a.textScale()
	if a.system.HighContrast || c.Preferences().HighContrast {
		theme = *c.Theme()
		theme.FontSize *= a.prefs.FontScale()
	}
	if a.fontSet[a.prefs.Font] {
		theme.Font = a.prefs.Font
	}
	c.SetTheme(&theme)
	return &theme
}

func queryLine(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return c.Theme().Border
	}
	return c.Theme().Surface.Mix(c.Theme().Text, 0.23)
}

func contrastRatio(a, b ui.Color) float64 {
	luminance := func(c ui.Color) float64 {
		channel := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
	}
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func accentInk(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return c.Theme().Text
	}
	return c.Theme().Accent
}

func accentSurface(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return c.Theme().Surface
	}
	return c.Theme().Selection
}

func accentSurfaceHover(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return c.Theme().SurfaceHover
	}
	return c.Theme().SurfacePressed
}

func controlBorder(c *ui.Context) ui.Color { return c.Theme().Border }

func inputSurface(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return c.Theme().Surface
	}
	return c.Theme().Background
}

func separatorColor(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return c.Theme().Border
	}
	return c.Theme().Surface.Mix(c.Theme().Text, 0.22)
}

const (
	baseFontSize    = 14
	cardHeadingSize = 21
	cardBodySize    = 13
	cardCaptionSize = 11
	inputBodySize   = 13
)

func textSize(c *ui.Context, size float32) float32 { return c.Theme().Rem(size / baseFontSize) }

func controlIconSize(c *ui.Context, base float32) float32 {
	return max(base, min(24, textSize(c, base)))
}

type colorMotionState struct {
	text, accent, surface ui.Color
	changedAt             time.Time
}

func calmColorMotion(c *ui.Context, element ui.Element) ui.ElementTransition {
	duration := 110 * time.Millisecond

	state := ui.Local(element, "color-motion", func() colorMotionState {
		return colorMotionState{text: c.Theme().Text, accent: c.Theme().Accent, surface: c.Theme().Surface}
	})
	if state.text != c.Theme().Text || state.accent != c.Theme().Accent || state.surface != c.Theme().Surface {
		state.text, state.accent, state.surface, state.changedAt = c.Theme().Text, c.Theme().Accent, c.Theme().Surface, c.Now()
	}
	if c.Preferences().ReduceMotion || state.changedAt.Equal(c.Now()) {
		duration = -1
	}
	return ui.ElementTransition{Duration: duration, Colors: true}
}

func calmRevealMotion(c *ui.Context, element ui.Element) ui.ElementTransition {
	motion := calmColorMotion(c, element)
	if motion.Duration > 0 {
		motion.Duration = 150 * time.Millisecond
	}
	motion.Ease, motion.Enter = ui.EaseOut, &ui.Motion{Y: 4}
	return motion
}

func note(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).FontSize(textSize(c, 12)).TextColor(c.Theme().TextMuted).LineHeight(1.65).FillWidth()
}

func scrollEdge(c *ui.Context, scrolled bool, rest ui.Color) ui.Color {
	if !scrolled {
		return rest
	}
	if c.Preferences().HighContrast {
		return c.Theme().Border
	}
	return c.Theme().Surface.Mix(c.Theme().Text, 0.32)
}

func enterMotion(c *ui.Context, e ui.Element, x, y float32, flip bool) ui.ElementTransition {
	motion := calmColorMotion(c, e)
	if motion.Duration > 0 {
		motion.Duration = 100 * time.Millisecond
	}
	motion.Ease = ui.EaseOut
	motion.Enter = &ui.Motion{X: x, Y: y, Flip: flip}
	return motion
}

func actionInk(c *ui.Context) ui.Color {
	ink := accentInk(c)
	if c.Preferences().HighContrast || contrastRatio(ink, c.Theme().SurfacePressed) >= 4.5 {
		return ink
	}
	if darker := c.Theme().AccentPressed; contrastRatio(darker, c.Theme().SurfacePressed) >= 4.5 {
		return darker
	}
	return c.Theme().Text
}
