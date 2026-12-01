package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

var settingsTabs = []struct {
	id, title string
	icon      *ui.SVG
}{
	{"general", "常规", settingsGeneralIcon},
	{"appearance", "外观", settingsAppearanceIcon},
	{"about", "关于", settingsBookIcon},
}

const (
	settingsRailWidth = 200
	settingsGutter    = 28
)

func sidebarFill(c *ui.Context, selected bool) ui.Color {
	t := c.Theme()
	if c.Preferences().HighContrast {
		if selected {
			return t.Selection
		}
		return t.SurfaceHover
	}
	amount := float32(0.05)
	if selected {
		amount = 0.10
	}
	return t.Background.Mix(t.Text, amount)
}

func (s *settingsWindow) settingsSwitch(c *ui.Context, on *bool, label, description string) ui.Element {
	t := c.Theme()
	control := ui.SwitchBase(c.Key("switch-"+label), on).Label(label).FillWidth().MinHeight(48).Padding(12, 16).Gap(16).AlignItems(ui.Center)
	target := float32(0)
	if *on {
		target = 1
	}
	control.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			s.matchText(c, label).FontSize(textSize(c, 13.5)).FontWeight(500).AccessHidden(true)
			if description != "" {
				control.Description(description)
				s.matchText(c, description).FontSize(textSize(c, 12)).LineHeight(1.4).TextColor(t.TextMuted).FillWidth().AccessHidden(true)
			}
		})
		fill, knob := t.TextMuted.Mix(t.Surface, 0.48), t.Surface
		if *on {
			fill, knob = s.app.solidAccent(c)
		}
		if control.Hovered() {
			fill = fill.Mix(t.Text, 0.1)
		}
		track := ui.Box(c).Size(36, 20).Shrink(0).Radius(10).Background(fill).AccessHidden(true)
		if c.Preferences().HighContrast {
			track.Border(1, controlBorder(c))
		}
		track.Transition(calmColorMotion(c, track)).Children(func() {
			ui.Box(c).Absolute().Left(2).Top(2).Size(16, 16).Radius(8).Background(knob).AnimatePose(ui.Pose{X: 16 * target}, ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut})
		})
	})
	return control
}

func settingsButton(c *ui.Context, label string) ui.Element {
	return settingsControl(c, ui.ButtonBase(c).Label(label).Padding(7, 12))
}

func settingsControl(c *ui.Context, button ui.Element) ui.Element {
	button.Radius(8).Border(1, controlBorder(c)).Background(c.Theme().Surface)
	if button.Hovered() {
		button.Background(c.Theme().SurfaceHover)
	}
	if button.Pressed() {
		button.Background(c.Theme().SurfacePressed)
	}
	return button.Transition(calmColorMotion(c, button))
}

func settingsPopup(c *ui.Context, panel ui.Element) {
	panel.AttachedOrigin().Transition(enterMotion(c, panel, 0, -2, true)).Padding(4).Gap(2).Radius(10).Background(c.Theme().Surface).Border(1, separatorColor(c)).NoShadow().Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.12))
}

func settingsOption(c *ui.Context, option ui.Element, selected bool) {
	option.Padding(8, 10).Gap(10).Radius(6).TextColor(c.Theme().Text)
	if selected {
		option.Background(accentSurface(c)).TextColor(accentInk(c))
	}
	if option.Hovered() || option.Highlighted() {
		if selected {
			option.Background(accentSurfaceHover(c))
		} else {
			option.Background(c.Theme().SurfaceHover)
		}
	}
	if option.Pressed() {
		option.Background(c.Theme().SurfacePressed)
	}
}

func settingsTextButton(c *ui.Context, label string) ui.Element {
	button := settingsButton(c, label)
	button.Children(func() { ui.Text(c, label) })
	return button
}

func (s *settingsWindow) appearanceMode(c *ui.Context) {
	choices := []segmentChoice{{"system", "跟随系统", 2}, {"light", "浅色", 1}, {"dark", "深色", 1}}
	if s.choiceSegments(c, "明暗模式", &s.app.prefs.Appearance, choices) {
		s.app.applySystemTheme()
		s.app.preferencesChanged()
	}
}

func (s *settingsWindow) fontSize(c *ui.Context) {
	choices := []segmentChoice{{"large", "大", 1}, {"normal", "正常", 1}, {"small", "小", 1}}
	if s.choiceSegments(c, "字号", &s.app.prefs.FontSize, choices) {
		s.app.preferencesChanged()
	}
}

type segmentChoice struct {
	value, label string
	weight       float32
}

func (s *settingsWindow) choiceSegments(c *ui.Context, label string, value *string, choices []segmentChoice) bool {
	selected := 0
	for i, choice := range choices {
		if *value == choice.value {
			selected = i
			break
		}
	}
	t := c.Theme()
	parts := ui.SegmentedBase(c.Key(label), &selected, len(choices))
	parts.Track.Label(label).FillWidth().AlignItems(ui.Stretch).Padding(3).Gap(2).Radius(7).Background(inputSurface(c)).Disabled(s.locked()).Children(func() {
		for i, choice := range choices {
			segment := parts.Segment(i).Label(choice.label).Grow(choice.weight).MinWidth(0).Padding(5, 3).MinHeight(29).Radius(4)
			segment.Transition(calmColorMotion(c, segment))
			ink := t.Text
			if i == selected {
				segment.Background(t.Surface)
				if c.Preferences().HighContrast {
					segment.Border(1, t.Focus)
				}
			} else if segment.Hovered() {
				segment.Background(t.SurfaceHover)
			}
			if segment.Pressed() {
				segment.Background(t.SurfacePressed)
			}
			segment.Row().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				text := s.matchText(c, choice.label).MinWidth(0).TextAlign(ui.Center).FontSize(textSize(c, 13)).TextColor(ink).LineHeight(1.5)
				if i == selected {
					text.FontWeight(600)
				}
			})
		}
	})
	if !parts.Track.Changed() || *value == choices[selected].value {
		return false
	}
	*value = choices[selected].value
	return true
}

func (s *settingsWindow) fieldWidth(c *ui.Context) float32 {
	width, _ := c.Size()
	return max(1, width-settingsRailWidth-1-2*settingsGutter)
}

func (s *settingsWindow) familyPicker(c *ui.Context) {
	a := s.app
	width := max(1, s.fieldWidth(c)-34)
	font := c.Theme().Font
	fontSize := textSize(c, 15)
	minCell := float32(98)
	for _, f := range families {
		labelWidth, _ := c.MeasureText(0, ui.Span{Text: f.name, Font: font, Size: fontSize, Weight: 700})
		minCell = max(minCell, labelWidth+44)
	}
	columns := max(1, int((width+8)/(minCell+8)))

	switch {
	case columns >= 6:
		columns = 6
	case columns >= 3:
		columns = 3
	}
	ui.RadioGroup(c.Key("theme-families"), func() {
		ui.Grid(c).FillWidth().Columns(columns).Gap(8).Padding(4, 0, 8, 0).Children(func() {
			for i := range families {
				f := &families[i]
				selected := a.prefs.ThemeFamily == f.name
				sample := f.version(a.prefs, a.darkAppearance()).theme
				if a.system.HighContrast || c.Preferences().HighContrast {
					sample = *c.Theme()
				}
				option := ui.RadioBase(c.Key(f.name), &a.prefs.ThemeFamily, f.name).Label(f.name).Column().FillWidth().MinWidth(0).MinHeight(54).Justify(ui.Center).AlignItems(ui.Start).Padding(9, 26, 9, 8).Radius(6).Background(sample.Surface).Disabled(s.locked()).OnClick(a.preferencesChanged)
				edge, stroke := sample.Surface.Mix(sample.Text, 0.22), float32(1)
				if option.Hovered() {
					edge = c.Theme().Border
				}
				if selected {
					edge, _ = a.solidAccent(c)
					stroke = 2
				}
				option.Border(stroke, edge).Children(func() {
					s.matchText(c, f.name).Font(font).FontSize(fontSize).FontWeight(500).TextColor(sample.Accent).MinWidth(0).AccessHidden(true)
					if selected {
						fill, ink := a.solidAccent(c)
						ui.Box(c).Absolute().Top(5).Right(5).Size(18, 18).Radius(9).Center().Background(fill).AccessHidden(true).Children(func() { interfaceIcon(c, popupCheck, 13, ink) })
					}
				})
			}
		})
	}).Label("配色主题").FillWidth().FocusGroup(ui.Horizontal | ui.Vertical)
}

func (s *settingsWindow) versionPicker(c *ui.Context) {
	a := s.app
	f := familyNamed(a.prefs.ThemeFamily)
	dark := a.darkAppearance()
	name := f.version(a.prefs, dark).name
	if !dark || len(f.dark) == 1 {
		s.matchText(c, name).Padding(0, 8)
		return
	}
	selected := &a.prefs.CatppuccinDark
	if f.name == "Rosé Pine" {
		selected = &a.prefs.RosePineDark
	}
	picker := ui.SelectBase(c.Key(f.name), selected)
	trigger := settingsControl(c, picker.Trigger.Label("选择主题版本").Value(name).FillWidth().Padding(5, 8).Disabled(s.locked()))
	trigger.Children(func() {
		s.matchText(c, name).Grow(1)
		interfaceIcon(c, chevronDown, 14, c.Theme().TextMuted)
	})
	picker.Popup(func(panel ui.Element) {
		settingsPopup(c, panel)
		for _, v := range f.dark {
			item := picker.Item(v.name).Label(v.name)
			settingsOption(c, item, v.name == name)
			item.Children(func() { s.matchText(c, v.name) })
		}
	})
	if trigger.Changed() {
		a.preferencesChanged()
	}
}

func (s *settingsWindow) fontSelector(c *ui.Context) {
	a := s.app
	name := a.prefs.Font
	if name == "" {
		name = "系统默认"
	}
	trigger := settingsButton(c.Key("font-picker"), "选择字体").Role(ui.RolePopUpButton).Value(name).FillWidth().Bind(&s.fontPicker).Expanded(s.showFonts).Disabled(!a.fontsReady || s.locked()).OnClick(func() {
		s.showFonts = !s.showFonts
		if s.showFonts {
			s.fontSearch = ""
			s.fontFocus = 0
			s.revealFont = true
			s.fontSearchInput.Focus(c)
		}
	})
	trigger.Gap(8).Children(func() {
		s.matchText(c, name).Grow(1).MinWidth(0).LineHeight(1.5)
		interfaceIcon(c, chevronDown, controlIconSize(c, detailIconSize), c.Theme().TextMuted)
	})
	_, height := c.Size()
	panel := ui.Popover(c, trigger, &s.showFonts, func() {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			input := ui.TextInput(c.Key("font-search"), &s.fontSearch).Label("搜索字体").Placeholder("搜索字体").Bind(&s.fontSearchInput).Disabled(s.locked()).FillWidth()
			names := s.matchingFonts()
			composing := input.Composing()
			input.OnTextKey(func(key ui.TextKey) bool {
				if composing || key.Mods != 0 || len(names) == 0 {
					return false
				}
				switch key.Key {
				case ui.KeyDown:
					s.fontFocus = 1
				case ui.KeyUp:
					s.fontFocus = len(names)
				default:
					return false
				}
				return true
			})
			ui.Scroll(c.Key("fonts")).FillWidth().MaxHeight(min(200, max(80, height-110))).Gap(2).Children(func() {
				for i, value := range names {
					label := value
					if value == "" {
						label = "系统默认"
					}
					option := s.fontOption(c, value, label).FocusBind(&s.fontFocus, i+1)
					option.HandleInput(func(ev ui.InputEvent) bool {
						if ev.Kind != ui.InputKeyDown || ev.Mods != 0 || s.locked() {
							return false
						}
						switch ev.Key {
						case ui.KeyDown:
							s.fontFocus = min(len(names), i+2)
						case ui.KeyUp:
							if i == 0 {
								s.fontSearchInput.Focus(c)
							} else {
								s.fontFocus = i
							}
						case ui.KeyHome:
							s.fontFocus = 1
						case ui.KeyEnd:
							s.fontFocus = len(names)
						default:
							return false
						}
						return true
					})
					if s.revealFont && value == a.prefs.Font {
						option.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter})
					}
				}
				if len(names) == 0 {
					s.emptySearch(c, "没有找到此字体", &s.fontSearch, &s.fontSearchInput, s.locked())
				}
				s.revealFont = false
			})
		})
	})
	if panel.Valid() && panel.Dismissed() {
		s.fontPicker.Focus(c)
	}
	if panel.Valid() {
		settingsPopup(c, panel)
	}
}

func (s *settingsWindow) matchingFonts() []string {
	term := strings.ToLower(strings.TrimSpace(s.fontSearch))
	var names []string
	if strings.Contains("系统默认", term) {
		names = append(names, "")
	}
	for _, name := range s.app.fontNames {
		if name != "" && strings.Contains(strings.ToLower(name), term) {
			names = append(names, name)
		}
	}
	return names
}

func (s *settingsWindow) fontOption(c *ui.Context, value, label string) ui.Element {
	option := ui.ButtonBase(c.Key("font-" + value)).Role(ui.RoleRadio).Checked(s.app.prefs.Font == value).Label(label).AlignSelf(ui.Start).Disabled(s.locked()).OnClick(func() {
		s.showFonts = false
		s.app.prefs.Font = value
		s.app.preferencesChanged()
		s.fontPicker.Focus(c)
	})
	settingsOption(c, option, s.app.prefs.Font == value)
	option.Children(func() {
		ui.Text(c, label).MinWidth(0).LineHeight(1.5)
		check := interfaceIcon(c, popupCheck, controlIconSize(c, detailIconSize), accentInk(c))
		if s.app.prefs.Font != value {
			check.Opacity(0)
		}
	})
	return option
}

func settingsCloseButton(c *ui.Context, action func()) {
	size := controlIconSize(c, primaryIconSize)
	button := ui.ButtonBase(c).Label("关闭设置").Tooltip("关闭设置").Size(32, 32).Shrink(0).Padding((32 - size) / 2).Radius(5).OnClick(action)
	ink := c.Theme().TextMuted
	if button.Hovered() || button.Focused() {
		ink = accentInk(c)
		button.Background(accentSurface(c))
	}
	if button.Pressed() {
		button.Background(c.Theme().SurfacePressed)
	}
	button.Transition(calmColorMotion(c, button)).Children(func() {
		glyph := interfaceIcon(c, popupClose, size, ink)
		if button.Pressed() && !c.Preferences().ReduceMotion {
			glyph.Translate(0, 1)
		}
		glyph.Transition(calmRevealMotion(c, glyph))
	})
}

func settingsSearchButton(c *ui.Context, label string) ui.Element {
	button := ui.ButtonBase(c).Label(label).AlignSelf(ui.Start).Padding(6, 8).Radius(6)
	if button.Hovered() {
		button.Background(c.Theme().SurfaceHover)
	}
	if button.Pressed() {
		button.Background(c.Theme().SurfacePressed)
	}
	return button.Transition(calmColorMotion(c, button))
}
