package app

import (
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"selgo/internal/config"
)

type settingsWindow struct {
	app             *Application
	win             *mygo.Window
	tab             string
	tabIndex        int
	draft           config.Shortcuts
	search          string
	searchBox       ui.Handle
	searchScroll    ui.ScrollState
	fontSearch      string
	showFonts       bool
	message         string
	messageKind     string
	recording       string
	fontPicker      ui.Handle
	fontSearchInput ui.Handle
	fontFocus       int
	revealFont      bool
	scrolls         map[string]*ui.ScrollState
}

func (a *Application) openSettings(tab string) {
	if a.quit {
		return
	}
	a.login.refresh()
	a.closeTransient()
	if a.settings != nil {
		a.settings.cancelRecording()
		a.settings.showFonts = false
		a.settings.search = ""
		a.settings.tab = tab
		a.settings.tabIndex = settingsTabIndex(tab)
		a.settings.win.Show()
		a.settings.win.Focus()
		a.settings.win.Invalidate()
		return
	}
	s := &settingsWindow{app: a, tab: tab, tabIndex: settingsTabIndex(tab), draft: a.prefs.Shortcuts}
	a.settings = s
	options := settingsWindowOptions()
	options.Content = ui.View(s.view)
	s.win = mygo.NewWindow(options)
	a.fitWindow(s.win)
	observePerformanceWindow(s.win)
	s.win.OnBlur(s.cancelRecording)
	s.win.OnFocus(func() {
		if a.login.refresh() {
			s.win.Invalidate()
		}
	})
	s.win.OnClosed(func() {
		s.cancelRecording()
		if a.settings == s {
			a.settings = nil
		}
		s.draft = config.Shortcuts{}
	})
	s.win.Show()
	s.win.Focus()
}

func settingsWindowOptions() mygo.WindowOptions {
	return mygo.WindowOptions{
		Title: "selgo 设置", Width: settingsWidth, Height: settingsHeight,
		MinWidth: settingsMinWidth, MinHeight: settingsMinHeight,
		TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true,
		DisableMinimize: true, DisableMaximize: true,
		Hidden: true,
	}
}

func (s *settingsWindow) locked() bool {
	return s.app.configBlocked || s.app.featuresApplying || s.app.settingsApplying
}
func (s *settingsWindow) scrollState(tab string) *ui.ScrollState {
	if s.scrolls == nil {
		s.scrolls = map[string]*ui.ScrollState{}
	}
	if s.scrolls[tab] == nil {
		s.scrolls[tab] = &ui.ScrollState{}
	}
	return s.scrolls[tab]
}
func (s *settingsWindow) view(c *ui.Context) {
	a := s.app
	t := a.theme(c)
	if s.tabIndex < 0 || s.tabIndex >= len(settingsTabs) || settingsTabs[s.tabIndex].id != s.tab {
		s.tabIndex = settingsTabIndex(s.tab)
	}
	c.Root().Background(t.Surface)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() { s.searchBox.Focus(c) })
	ui.Row(c.Key("settings")).Fill().Font(t.Font).FontSize(textSize(c, 13.5)).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c.Key("navigation")).Label("设置导航").Role(ui.RoleGroup).Width(settingsRailWidth).Shrink(0).Padding(14, 12).Gap(2).Background(inputSurface(c)).Children(func() {
			s.searchField(c)
			s.settingsNavigation(c)
		})
		ui.Box(c).Width(1).Shrink(0).Background(settingsLine(c))
		query := strings.ToLower(strings.TrimSpace(s.search))
		title := settingsTabs[s.tabIndex].title
		key := s.tab
		state := s.scrollState(s.tab)
		if query != "" {
			title, key, state = "搜索结果", "search", &s.searchScroll
		}
		ui.Column(c).Grow(1).MinWidth(0).Background(t.Surface).Children(func() {
			ui.Row(c).FillWidth().MinHeight(46).Padding(0, 6, 0, 32).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(scrollEdge(c, state.Y > 0, ui.Transparent)).DragWindow().Children(func() {
				ui.Text(c, title).FontSize(textSize(c, 15)).FontWeight(700).Grow(1).MinWidth(0)
				settingsCloseButton(c.Key("settings-close"), func() {
					if s.win != nil {
						s.win.Close()
					}
				})
			})
			if a.saveStatus != "" {
				ui.Row(c).FillWidth().Wrap().Padding(0, settingsGutter, 8, settingsGutter).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.saveStatus).Role(ui.RoleStatus).Grow(1).MinWidth(0).FontSize(textSize(c, 12))
					if a.configError == "" && a.saveFailed {
						settingsTextButton(c, "重试保存").Disabled(s.locked()).OnClick(func() { a.persist(nil) })
					}
				})
			}
			readingScroll(c.Key(key), state, "当前页设置内容").Grow(1).MinHeight(0).FillWidth().Padding(14, settingsGutter, 32, settingsGutter).Gap(16).Children(func() {
				if s.tab == "general" && query == "" {
					s.generalNotice(c)
				}
				found := false
				for _, tab := range settingsTabs {
					if query == "" && tab.id != s.tab {
						continue
					}
					if s.pageGroup(c, tab.id, tab.title, query) {
						found = true
					}
				}
				if !found {
					s.emptySearch(c, "没有找到匹配的设置", &s.search, &s.searchBox, false)
				}
			})
		})
	})
}

func (s *settingsWindow) searchField(c *ui.Context) {
	t := c.Theme()
	field := ui.Row(c.Key("settings-search")).FillWidth().Height(max(30, textSize(c, 13)*1.5+8)).Margin(0, 0, 10, 0).Radius(8).AlignItems(ui.Stretch).Background(sidebarFill(c, false)).Border(1, settingsLine(c))
	if s.searchBox.Focused(c) {
		field.Background(t.Surface).BorderColor(accentInk(c))
	}
	field.Children(func() {
		input := ui.TextInputBase(c.Key("search"), &s.search).Bind(&s.searchBox).Label("搜索设置").Placeholder("搜索").Grow(1).MinWidth(0).Padding(0, 9, 0, 29).FontSize(textSize(c, 13))
		if input.Changed() {
			s.searchScroll.Y = 0
			s.showFonts = false
			s.cancelRecording()
		}
		if input.Focused() && s.search != "" {
			input.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape {
					s.search = ""
					return true
				}
				return false
			})
		}
		interfaceIcon(c, settingsSearchIcon, 13, t.TextMuted).Absolute().Left(9).Top((max(30, textSize(c, 13)*1.5+8) - 13) / 2).IgnoreInput(true)
	})
}

func settingsLine(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return c.Theme().Border
	}
	return c.Theme().Surface.Mix(c.Theme().Text, 0.09)
}

func settingsTabIndex(id string) int {
	for i, item := range settingsTabs {
		if item.id == id {
			return i
		}
	}
	return 0
}

func (s *settingsWindow) settingsNavigation(c *ui.Context) {
	tabs := ui.TabsBase(c.Key("settings-tabs"), &s.tabIndex, len(settingsTabs))
	clearSearch := func() { s.cancelRecording(); s.showFonts = false; s.search = "" }
	tabs.List.Label("设置页面").Column().FocusGroup(ui.Vertical).FillWidth().Gap(2).OnChange(func() {
		s.tab = settingsTabs[s.tabIndex].id
		clearSearch()
	}).Children(func() {
		for i, item := range settingsTabs {
			selected := i == s.tabIndex && strings.TrimSpace(s.search) == ""
			tab := tabs.Tab(i).Label(item.title).FillWidth().MinHeight(max(32, textSize(c, 13)*1.45+8)).Padding(0, 9).Gap(9).AlignItems(ui.Center).Radius(8)
			tab.Checked(selected).OnClick(clearSearch)
			ink := c.Theme().TextMuted
			if selected {
				tab.Background(sidebarFill(c, true))
				ink = accentInk(c)
			} else if tab.Hovered() {
				tab.Background(sidebarFill(c, false))
			}
			tab.Transition(calmColorMotion(c, tab)).Children(func() {
				interfaceIcon(c, item.icon, controlIconSize(c, 15), ink)
				ui.Text(c, item.title).FontSize(textSize(c, 13)).FontWeight(500).TextColor(c.Theme().Text).MinWidth(0).AccessHidden(true)
			})
		}
	})
}

type preferenceGroup struct {
	key, label, terms string
	draw              func()
}

func (s *settingsWindow) pageGroup(c *ui.Context, id, title, query string) bool {
	var groups []preferenceGroup
	switch id {
	case "general":
		groups = s.generalGroups(c)
	case "appearance":
		groups = s.appearanceGroups(c)
	case "about":
		groups = s.aboutGroups(c)
	}
	found := false
	for _, group := range groups {
		if query != "" && !strings.Contains(strings.ToLower(title+" "+group.label+" "+group.terms), query) {
			continue
		}
		if query != "" && !found {
			s.matchText(c, title).FontSize(textSize(c, 12)).FontWeight(600).TextColor(c.Theme().TextMuted)
		}
		container := ui.Column(c.Key(group.key)).FillWidth().Role(ui.RoleGroup).Label(group.label)
		if group.key != "brand" {
			container.Radius(10).Border(1, settingsLine(c))
		}
		container.Children(group.draw)
		found = true
	}
	return found
}

func groupRule(c *ui.Context) {
	ui.Box(c).AlignSelf(ui.Stretch).Height(1).Margin(0, 16).Background(settingsLine(c)).AccessHidden(true)
}

func section(c *ui.Context, title string, body func()) {
	ui.Column(c).FillWidth().Padding(0, 0, 20, 0).Gap(10).BorderWidth(0, 0, 1, 0).BorderColor(separatorColor(c)).Children(func() {
		if title != "" {
			ui.Text(c, title).FontWeight(500).FontSize(textSize(c, 15))
		}
		body()
	})
}
func (s *settingsWindow) generalNotice(c *ui.Context) {
	a := s.app
	s.recovery(c)
	if a.platformError != "" {
		note(c, a.platformError)
	}
	if runtime.GOOS == "darwin" && a.prefs.SelectionEnabled && a.desktop != nil && !a.desktop.Permission() {
		section(c, "允许划词翻译", func() {
			note(c, "在系统设置中允许 selgo 使用辅助功能，即可读取选中的文字。")
			settingsTextButton(c, "打开系统设置").OnClick(func() {
				_ = mygo.Shell.OpenExternal("x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility")
			})
		})
	}
	if a.shortcutError != "" && (s.messageKind == "" || s.message != a.shortcutError) {
		note(c, a.shortcutError)
	}
	if a.ocrShortcutError != "" && a.ocrShortcutError != a.shortcutError {
		note(c, a.ocrShortcutError)
	}
	if s.message != "" && s.messageKind == "" && s.recording == "" {
		note(c, s.message)
	}
}
func displayBinding(key string) string {
	if key == "" {
		return "未设置"
	}
	return platformShortcut(key)
}
func (s *settingsWindow) generalGroups(c *ui.Context) []preferenceGroup {
	a := s.app
	feature := func(on *bool, label, desc string) {
		previous := a.prefs
		s.settingsSwitch(c, on, label, desc).Disabled(s.locked()).DimDisabled(a.configBlocked).OnClick(func() { s.cancelRecording(); a.updateFeatures(previous) })
	}
	var groups []preferenceGroup
	if a.login.read != nil {
		groups = append(groups, preferenceGroup{"login", "启动设置", "开机自启 登录 自动启动 托盘", func() {
			s.settingsSwitch(c, &a.login.enabled, "开机自启", "登录系统时启动 selgo，只驻留托盘。").OnClick(func() {
				s.cancelRecording()
				a.login.apply()
			})
			if a.login.status != "" {
				ui.Row(c).FillWidth().Padding(0, 16, 12, 16).Children(func() {
					note(c, a.login.status).Role(ui.RoleStatus)
				})
			}
		}})
	}
	groups = append(groups,
		preferenceGroup{"selection", "划词翻译设置", "显示浮动翻译按钮 划词快捷键 " + displayBinding(a.prefs.Shortcuts.Selection), func() {
			feature(&a.prefs.SelectionEnabled, "划词翻译", "")
			groupRule(c)
			disabled := !a.prefs.SelectionEnabled
			s.settingsSwitch(c, &a.prefs.SelectionButton, "显示浮动翻译按钮", "").Disabled(s.locked() || disabled).DimDisabled(a.configBlocked || disabled).OnClick(a.preferencesChanged)
			s.shortcut(c, "selection", "快捷键", a.prefs.Shortcuts.Selection)
		}},
		preferenceGroup{"input", "输入翻译设置", "输入快捷键 输入或粘贴文字，自动中英互译 " + displayBinding(a.prefs.Shortcuts.Input), func() {
			feature(&a.prefs.InputEnabled, "输入翻译", "输入或粘贴文字，自动中英互译。")
			groupRule(c)
			s.shortcut(c, "input", "快捷键", a.prefs.Shortcuts.Input)
		}},
	)
	if a.regionOCR != nil {
		groups = append(groups, preferenceGroup{"ocr", "框选查译设置", "中英文 OCR 框选快捷键 " + displayBinding(a.prefs.Shortcuts.OCR), func() {
			feature(&a.prefs.OCREnabled, "框选查译", "用本机 OCR 识别选区中的中文或英文并查译。")
			groupRule(c)
			s.shortcut(c, "ocr", "快捷键", a.prefs.Shortcuts.OCR)
		}})
	}
	return groups
}

func (s *settingsWindow) appearanceGroups(c *ui.Context) []preferenceGroup {
	a := s.app
	terms := "配色主题 明暗模式 跟随系统 浅色 深色 主题版本"
	for _, f := range families {
		terms += " " + f.name + " " + f.light.name
		for _, v := range f.dark {
			terms += " " + v.name
		}
	}
	return []preferenceGroup{
		{"family", "配色设置", terms, func() {
			ui.Column(c).FillWidth().Padding(12, 16).Gap(8).Children(func() { s.fieldLabel(c, "配色主题"); s.familyPicker(c) })
			groupRule(c)
			s.preferenceRow(c, "明暗模式", func() { s.appearanceMode(c) })
			s.preferenceRow(c, "主题版本", func() { s.versionPicker(c) })
		}},
		{"font", "字体设置", "字号 大 正常 小 系统默认 " + a.prefs.Font, func() {
			s.preferenceRow(c, "字体", func() { s.fontSelector(c) })
			if a.prefs.Font != "" && a.fontsReady && !a.fontSet[a.prefs.Font] {
				ui.Column(c).FillWidth().Padding(0, 16, 10, 16).Children(func() { note(c, "此字体已不可用，当前使用系统默认字体。") })
			}
			s.preferenceRow(c, "字号", func() { s.fontSize(c) })
		}},
	}
}

func (s *settingsWindow) fieldLabel(c *ui.Context, label string) {
	s.matchText(c, label).FontSize(textSize(c, 13.5)).FontWeight(500).TextColor(c.Theme().Text)
}
func (s *settingsWindow) preferenceRow(c *ui.Context, label string, control func()) {
	width := max(1, s.fieldWidth(c)-34)
	row := ui.Row(c).FillWidth().MinHeight(48).Padding(12, 16).Gap(16).AlignItems(ui.Center)
	controlWidth := min(textSize(c, 170), width*0.65)
	if width < textSize(c, 250) {
		row.Column().AlignItems(ui.Stretch).Gap(4)
		controlWidth = width
	}
	row.Children(func() {
		ui.Box(c).Grow(1).MinWidth(0).Children(func() { s.fieldLabel(c, label) })
		ui.Column(c).Width(controlWidth).MaxWidth(width).Children(control)
	})
}

func (s *settingsWindow) aboutBrand(c *ui.Context, versionLabel, repositoryAction string) {
	a := s.app
	ui.Column(c).FillWidth().Gap(8).Padding(4, 0).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Image(c, a.logo).Size(40, 40).Shrink(0).AccessHidden(true)
			ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
				s.matchText(c, "selgo").FontSize(textSize(c, 19)).FontWeight(500)
				s.matchText(c, "划词查词，输入翻译。")
				ui.Row(c).Wrap().Gap(16).Children(func() {
					s.matchText(c, versionLabel).FontSize(textSize(c, 11)).TextColor(c.Theme().TextMuted)
					s.matchText(c, "MIT 开源许可证").FontSize(textSize(c, 11)).TextColor(c.Theme().TextMuted)
				})
			})
		})
		if repositoryAction != "" {
			button := settingsButton(c, repositoryAction).AlignSelf(ui.Start)
			button.OnClick(func() { _ = mygo.Shell.OpenExternal(a.repository) }).Children(func() {
				s.matchText(c, repositoryAction)
			})
		}
	})
}

func (s *settingsWindow) aboutGroups(c *ui.Context) []preferenceGroup {
	const sources = "有道词典提供英文单词的释义与发音，微软翻译提供文字翻译。"
	const privacy = "查询文字会发送至对应服务。关闭查译窗口后，查询和译文随会话清空。"
	const clipboard = "复制和粘贴由你控制。"
	versionLabel := "版本 v" + s.app.version
	repositoryAction := ""
	if strings.HasPrefix(s.app.repository, "https://github.com/") {
		repositoryAction = "查看源代码"
	}
	details := func(title string, lines ...string) {
		ui.Column(c).FillWidth().Padding(12, 16).Gap(3).Children(func() {
			s.fieldLabel(c, title)
			for _, line := range lines {
				s.matchText(c, line).FillWidth().FontSize(textSize(c, 12)).LineHeight(1.4).TextColor(c.Theme().TextMuted)
			}
		})
	}
	return []preferenceGroup{
		{"brand", "产品信息", "selgo " + versionLabel + " MIT 开源许可证 划词查词，输入翻译。 " + repositoryAction, func() {
			s.aboutBrand(c, versionLabel, repositoryAction)
		}},
		{"sources", "翻译来源说明", sources, func() { details("翻译来源", sources) }},
		{"privacy", "隐私说明", privacy + clipboard, func() { details("隐私", privacy, clipboard) }},
	}
}

func matchSpans(label, query string) []ui.Span {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}
	runes := []rune(label)
	folded := []rune(strings.ToLower(label))
	needle := []rune(query)
	var spans []ui.Span
	start := 0
	for i := 0; i+len(needle) <= len(folded); {
		if !slices.Equal(folded[i:i+len(needle)], needle) {
			i++
			continue
		}
		if start < i {
			spans = append(spans, ui.Span{Text: string(runes[start:i])})
		}
		end := i + len(needle)
		spans = append(spans, ui.Span{Text: string(runes[i:end]), Weight: 700})
		i, start = end, end
	}
	if len(spans) > 0 && start < len(runes) {
		spans = append(spans, ui.Span{Text: string(runes[start:])})
	}
	return spans
}

func (s *settingsWindow) matchText(c *ui.Context, label string) ui.Element {
	if spans := matchSpans(label, s.search); len(spans) > 0 {
		return ui.RichText(c, spans...)
	}
	return ui.Text(c, label)
}

func (s *settingsWindow) emptySearch(c *ui.Context, message string, value *string, focus *ui.Handle, disabled bool) {
	ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, message).FontSize(textSize(c, 12)).TextColor(c.Theme().TextMuted)
		settingsSearchButton(c, "清除搜索").Disabled(disabled).OnClick(func() { *value = ""; focus.Focus(c) }).Children(func() {
			ui.Text(c, "清除搜索").FontSize(textSize(c, 12)).TextColor(accentInk(c))
		})
	})
}
