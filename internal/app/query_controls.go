package app

import (
	"time"

	"selgo/internal/translate"

	"github.com/egoist/mygo/ui"
)

func styleFace(c *ui.Context, face, button ui.Element, selected bool) ui.Color {
	ink, fill := c.Theme().TextMuted, ui.Transparent
	if selected || button.FocusVisible() {
		ink, fill = actionInk(c), accentSurface(c)
	}
	if button.Hovered() {
		ink, fill = actionInk(c), c.Theme().SurfaceHover
	}
	if button.Pressed() {
		ink, fill = actionInk(c), c.Theme().SurfacePressed
	}
	face.Background(fill).Radius(4).Transition(calmColorMotion(c, face))
	if button.FocusVisible() {
		face.Shadow(0, 0, 0, 2, c.Theme().Focus)
	}
	return ink
}

func iconFace(c *ui.Context, button ui.Element, selected bool, paint func(float32, ui.Color), base, limit float32) {
	faceSize := max(float32(22), min(26, 18+textSize(c, 4)))
	button.Size(32, 32).Padding(0).Shrink(0).Center().FocusRing(false).Children(func() {
		face := ui.Box(c).Size(faceSize, faceSize).Center()
		ink := styleFace(c, face, button, selected)
		face.Children(func() { paint(min(limit, textSize(c, base)), ink) })
	})
}

func queryIcon(c *ui.Context, label string, icon *ui.SVG, size float32, selected bool, action func()) ui.Element {
	button := ui.ButtonBase(c).Label(label).Tooltip(label).OnClick(action)
	iconFace(c, button, selected, func(size float32, ink ui.Color) {
		glyph := interfaceIcon(c, icon, size, ink)
		if icon == popupBack && c.Direction() == ui.RightToLeft {
			glyph.Rotate(180)
		}
	}, size, 22)
	return button
}

func (a cardActions) backButton(c *ui.Context) {
	if a.Back != nil {
		queryIcon(c.Key("back"), a.BackLabel, popupBack, 20, false, a.Back)
	}
}

func textAction(c *ui.Context, label string, size float32, selected, disabled bool, action func(), chevron bool) ui.Element {
	button := ui.ButtonBase(c).Label(label).AlignSelf(ui.Start).MinHeight(28).Padding(0).Center().FocusRing(false).Disabled(disabled).OnClick(action)
	button.Children(func() {
		face := ui.Row(c).Padding(1, 4).Gap(2).Center()
		styleFace(c, face, button, selected)
		face.Children(func() {
			ui.Text(c, label).MinWidth(0).FontSize(textSize(c, size)).LineHeight(1.35).TextColor(actionInk(c))
			if chevron {
				rotation := float32(0)
				if c.Direction() == ui.RightToLeft {
					rotation = 180
				}
				if selected {
					rotation = -90
				}
				interfaceIcon(c, chevronRight, textSize(c, 11), actionInk(c)).Rotate(rotation)
			}
		})
	})
	return button
}

func retryButton(c *ui.Context, label string, size float32, disabled bool, action func()) ui.Element {
	return textAction(c, label, size, true, disabled, action, false).MinHeight(32)
}

func (q *queryWindow) railWidth(c *ui.Context) float32 {
	if q.page.Original && q.page.FullOriginal {
		return max(40, textSize(c, 20)+13)
	}
	return 40
}

func (q *queryWindow) rail(c *ui.Context, copyAction func()) {
	t := c.Theme()
	rail := ui.Scroll(c.Key("tools")).Label("窗口操作").Role(ui.RoleGroup).Width(q.railWidth(c)).FillHeight().Shrink(0).Padding(4, 0).Gap(2).AlignItems(ui.Center).Background(t.Surface.Mix(t.Background, 0.52)).BorderStartWidth(1).BorderColor(t.Surface.Mix(queryLine(c), 0.58))
	if q.pinned && q.mode == translate.Input {
		rail.KeepFocus()
	}
	q.dragSurface(rail).Children(func() {
		pin := ui.ToggleBase(c.Key("pin"), &q.pinned).Label("置顶窗口")
		tip, icon, rotation := "置顶窗口", popupPin, float32(35)
		if q.pinned {
			tip, icon, rotation = "取消置顶", popupPinned, 0
		}
		keyboard := pin.FocusVisible()
		pin.Tooltip(tip).OnChange(func() {
			if q.win != nil {
				q.win.SetAlwaysOnTop(q.pinned)
				q.win.SetMovable(q.pinned)
			}
			if q.mode == translate.Input && !keyboard {
				q.inputFocus.Focus()
			}
		})
		iconFace(c, pin, q.pinned, func(size float32, ink ui.Color) { interfaceIcon(c, icon, size, ink).Rotate(rotation) }, 16, 26)
		clearable := q.mode == translate.Input && q.text != "" && !q.composing
		if q.canCopy() {
			q.copyControl(c, copyAction)
		} else if clearable {
			ui.Box(c).Size(32, 32).Shrink(0)
		}
		if clearable {
			queryIcon(c.Key("clear"), "清空输入", popupClear, 14.5, false, q.clearInput).Margin(2, 0, 0, 0)
		}
	})
}

func (q *queryWindow) canCopy() bool {
	return !q.loading && q.errorText == "" && (q.page.Result.Text != "" || q.page.Result.Dictionary != nil)
}

func (q *queryWindow) copyControl(c *ui.Context, action func()) {
	label := "复制译文"
	if q.page.Result.Dictionary != nil {
		label = "复制全部释义"
	}
	if q.copied {
		label = "已复制"
	}
	button := ui.ButtonBase(c.Key("copy")).Label(label).Tooltip(label).Disabled(action == nil)
	keyboard := button.FocusVisible()
	button.OnClick(func() {
		action()
		if q.mode == translate.Input && !keyboard {
			q.inputFocus.Focus()
		}
	})
	target := float32(0)
	if q.copied {
		target = 1
	}
	mix := button.Animate("confirmation", target, 90*time.Millisecond)
	paint := func(size float32, ink ui.Color) {
		ui.Box(c).Size(size, size).Children(func() {
			interfaceIcon(c, popupCopy, size, ink).Absolute().Left(0).Top(0).Opacity(1 - mix)
			interfaceIcon(c, popupCheck, size, ink).Absolute().Left(0).Top(0).Opacity(mix)
		})
	}
	if q.page.Original && q.page.FullOriginal {
		button.FillWidth().MinHeight(32).Center().Padding(1, 0).FocusRing(false).Children(func() {
			face := ui.Column(c).Center().Padding(2, 4)
			ink := styleFace(c, face, button, q.copied)
			face.Children(func() {
				ui.Box(c).Size(22, 22).Center().Children(func() { paint(min(21, textSize(c, 14)), ink) })
				ui.Text(c, "译文").FontSize(textSize(c, 10)).FontWeight(500).LineHeight(1.16).TextColor(ink)
			})
		})
	} else {
		iconFace(c, button, q.copied, paint, 14, 21)
	}
}
