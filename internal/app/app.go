package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"selgo/icon"
	"selgo/internal/config"
	"selgo/internal/hotkey"
	"selgo/internal/platform"
	"selgo/internal/translate"
	_ "selgo/locales"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type shortcutBackend struct{}

const (
	selectionButtonWidth  = 22
	selectionButtonHeight = 22
)

func (shortcutBackend) Register(key string, fn func()) error {
	return mygo.GlobalShortcut.Register(key, fn)
}
func (shortcutBackend) Unregister(key string) { mygo.GlobalShortcut.Unregister(key) }

type Application struct {
	prefs                                                 config.Preferences
	login                                                 loginSetting
	store                                                 *config.Store
	service                                               *translate.Service
	desktop                                               platform.Desktop
	regionOCR                                             platform.RegionOCR
	ocr                                                   *ocrJob
	hotkeys                                               *hotkey.Manager
	settings                                              *settingsWindow
	query                                                 *queryWindow
	button                                                *mygo.Window
	buttonSnapshot                                        platform.Snapshot
	tray                                                  *mygo.Tray
	icon                                                  []byte
	selectionLogo                                         *ui.SVG
	logo                                                  *ui.SVG
	version, repository                                   string
	configError, shortcutError, platformError, saveStatus string
	ocrShortcutError                                      string
	configBlocked                                         bool
	saveFailed                                            bool
	featuresApplying                                      bool
	settingsApplying                                      bool
	captureCancel                                         context.CancelFunc
	selectionCancel                                       context.CancelFunc
	system                                                mygo.ThemePreferences
	systemDark                                            bool
	fontNames                                             []string
	fontSet                                               map[string]bool
	fontsReady                                            bool
	captureVersion                                        uint64
	selectionVersion                                      uint64
	lastMouseUp                                           time.Time
	persistVersion                                        uint64
	persistMu                                             sync.Mutex
	configJobs                                            []*configJob
	dispatch                                              func(func())
	quit                                                  bool
	events                                                chan platform.Event
	done                                                  chan struct{}
}

var repository string

func Run(version string) error {
	if err := run(version, icon.AppLogo, icon.SelectionLogo); err != nil {
		_ = platform.ShowStartupError("无法启动 selgo", err.Error())
		return fmt.Errorf("selgo 启动失败：%w", err)
	}
	return nil
}

func run(version string, logo, selection []byte) error {
	selectionLogo, err := ui.ParseSVG(selection)
	if err != nil {
		return fmt.Errorf("decode selection logo: %w", err)
	}
	appLogo, err := ui.ParseSVG(logo)
	if err != nil {
		return fmt.Errorf("decode application logo: %w", err)
	}
	if err := configureRendering(); err != nil {
		return err
	}
	mygo.App.SetName("selgo")
	mygo.App.SetVersion(version)
	store, err := config.UserStore()
	if err != nil {
		return err
	}

	if runtime.GOOS == "windows" {
		dir := filepath.Dir(store.Path)
		if len(filepath.Join(dir, "mygo--1-000000000000.sock")) >= 100 {
			return errors.New("应用数据文件夹的路径过长，请使用路径较短的用户数据文件夹后重试")
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return config.ErrSave
		}
		if err := os.Setenv("XDG_RUNTIME_DIR", dir); err != nil {
			return config.ErrSave
		}
	}
	if !requestSingleInstanceLock() {
		return nil
	}
	prefs, first, loadErr := store.Load()
	service := translate.NewService()
	a := &Application{prefs: prefs, store: store, service: service, desktop: platform.New(), regionOCR: platform.NewRegionOCR(), icon: icon.Tray, selectionLogo: selectionLogo, logo: appLogo, version: version, repository: strings.TrimSuffix(repository, "/"), fontSet: map[string]bool{}, events: make(chan platform.Event, 256), done: make(chan struct{})}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		a.login.read = mygo.App.OpenAtLogin
		a.login.write = mygo.App.SetOpenAtLogin
	}
	if loadErr != nil {
		a.configError = loadErr.Error()
		a.configBlocked = true
	}
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		if !isForwardedLogin(args) {
			a.openSettings("general")
		}
	})
	mygo.App.OnActivate(func(visible bool) {
		if !visible && a.settings != nil {
			a.openSettings("general")
		}
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.shutdown() })
	mygo.App.WhenReady(func() { a.start(first, mygo.App.WasOpenedAtLogin()) })
	configurePerformance(a)
	return mygo.App.Run()
}
func (a *Application) start(first, atLogin bool) {
	if runtime.GOOS == "darwin" {
		mygo.App.Dock.Hide()
	}
	a.applySystemTheme()
	mygo.Theme.OnUpdated(func() { a.system = mygo.Theme.Preferences(); a.systemDark = mygo.Theme.IsDark(); a.redraw() })
	mygo.Screen.OnDisplaysChanged(a.displaysChanged)
	a.hotkeys = &hotkey.Manager{Backend: shortcutBackend{}, Selection: a.selectionAction, Input: func() { a.openInput("") }, OCR: a.ocrAction}
	if err := a.restoreBindings(); err != nil {
		a.shortcutError = err.Error()
	}
	if err := a.desktop.Start(func(event platform.Event) {
		select {
		case a.events <- event:
		default:
		}
	}); err != nil {
		a.platformError = "自动划词暂时不可用"
	}
	go func() {
		for {
			select {
			case event := <-a.events:
				mygo.RunOnMain(func() {
					if !a.quit {
						a.desktopEvent(event)
					}
				})
			case <-a.done:
				return
			}
		}
	}()
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{ID: "selgo", Icon: a.icon, ToolTip: "selgo"})
	if err != nil {
		a.platformError = "无法显示托盘图标"
	} else {
		a.refreshTray()
	}
	go func() {
		families := ui.FontFamilies()
		mygo.RunOnMain(func() {
			if a.quit {
				return
			}
			a.fontNames = nil
			for _, f := range families {
				a.fontNames = append(a.fontNames, f.Name)
				a.fontSet[f.Name] = true
			}
			a.fontsReady = true
			a.redraw()
		})
	}()
	if first && !a.configBlocked {
		a.persist(nil)
	}
	if a.shouldOpenSettingsOnStart(first, atLogin) {
		a.openSettings("general")
	}
}

func (a *Application) shouldOpenSettingsOnStart(first, atLogin bool) bool {
	return !atLogin && (first || a.configBlocked || a.shortcutError != "" || a.ocrShortcutError != "" || a.platformError != "" ||
		(a.prefs.SelectionEnabled && !a.desktop.Permission()))
}
func (a *Application) shutdown() {
	if a.quit {
		return
	}
	a.finishConfigJobs()
	a.quit = true
	close(a.done)
	a.closeTransient()
	a.desktop.Close()
	a.hotkeys.Close()
	a.service.Close()
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
}
func (a *Application) trayInputItem() *mygo.MenuItem {
	item := &mygo.MenuItem{Label: "输入翻译", Click: func(*mygo.MenuItem, *mygo.Window) { a.openInput("") }}
	if a.hotkeys != nil {
		item.Badge = platformShortcut(a.hotkeys.Active.Input)
	}
	return item
}

func (a *Application) refreshTray() {
	if a.tray == nil {
		return
	}
	items := []*mygo.MenuItem{}
	if a.prefs.InputEnabled {
		items = append(items, a.trayInputItem())
	}
	items = append(items, &mygo.MenuItem{Label: "设置", Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings("general") }})
	if a.shortcutError != "" || a.ocrShortcutError != "" {
		items = append(items, &mygo.MenuItem{Label: "检查快捷键", Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings("general") }})
		a.tray.SetToolTip("selgo — 请检查快捷键")
	} else {
		a.tray.SetToolTip("selgo")
	}
	items = append(items, mygo.Separator(), &mygo.MenuItem{Label: "退出 selgo", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }})
	a.tray.SetMenu(mygo.NewMenu(items))
}
func (a *Application) applySystemTheme() {
	if a.desktop == nil {
		return
	}
	source := mygo.ThemeSystem
	if a.prefs.Appearance == "light" {
		source = mygo.ThemeLight
	} else if a.prefs.Appearance == "dark" {
		source = mygo.ThemeDark
	}
	mygo.Theme.SetSource(source)
	a.system = mygo.Theme.Preferences()
	a.systemDark = mygo.Theme.IsDark()
}
func (a *Application) redraw() {
	if a.settings != nil && a.settings.win != nil && !a.settings.win.IsDestroyed() {
		a.settings.win.Invalidate()
	}
	if a.query != nil && !a.query.win.IsDestroyed() {
		a.query.win.Invalidate()
	}
	if a.button != nil && !a.button.IsDestroyed() {
		a.button.Invalidate()
	}
}
func (a *Application) persist(done func(error)) {
	if a.quit {
		return
	}
	a.saveFailed = false
	if a.store == nil {
		if done != nil {
			done(nil)
		}
		return
	}
	a.persistVersion++
	revision := a.persistVersion
	prefs := a.prefs
	a.saveStatus = ""
	var err error
	a.runConfigJob(func() { err = a.store.Save(prefs, revision) }, func() {
		if revision == a.persistVersion {
			a.saveFailed = err != nil
			if err != nil {
				a.saveStatus = err.Error()
			} else {
				a.saveStatus = ""
			}
		}
		if done != nil {
			done(err)
		}
	})
}
func (a *Application) preferencesChanged() {
	if !a.prefs.SelectionButton || !a.prefs.SelectionEnabled {
		a.hideButton()
	}
	a.persist(nil)
	a.redraw()
}

func (a *Application) updateFeatures(previous config.Preferences) {
	if a.quit || a.configBlocked || a.featuresApplying || a.settingsApplying {
		a.prefs.SelectionEnabled = previous.SelectionEnabled
		a.prefs.InputEnabled = previous.InputEnabled
		a.prefs.OCREnabled = previous.OCREnabled
		return
	}
	if a.hotkeys != nil {
		if err := a.applyBindings(a.prefs, a.prefs.OCREnabled != previous.OCREnabled); err != nil {
			a.prefs.SelectionEnabled = previous.SelectionEnabled
			a.prefs.InputEnabled = previous.InputEnabled
			a.prefs.OCREnabled = previous.OCREnabled
			a.shortcutError = err.Error()
			key := hotkey.Normalize(a.prefs.Shortcuts.Input)
			if errors.Is(err, hotkey.ErrInvalid) && key != "" && key == hotkey.Normalize(a.prefs.Shortcuts.Selection) {
				edited := "input"
				if !previous.SelectionEnabled {
					edited = "selection"
				}
				a.shortcutError = conflictingShortcut(edited, previous)
			}
			a.refreshTray()
			a.redraw()
			return
		}
	}
	a.featuresApplying = true
	a.stopDisabledFeatures()
	a.refreshTray()
	a.persist(func(err error) {
		a.finishFeatureUpdate(previous, err)
	})
	a.redraw()
}

func (a *Application) finishFeatureUpdate(previous config.Preferences, err error) {
	a.featuresApplying = false
	if err != nil {
		a.prefs.SelectionEnabled = previous.SelectionEnabled
		a.prefs.InputEnabled = previous.InputEnabled
		a.prefs.OCREnabled = previous.OCREnabled
		a.stopDisabledFeatures()
		a.shortcutError = "功能开关未保存，已恢复原设置"
		if a.hotkeys != nil {
			if rollback := a.restoreBindings(); rollback != nil {
				a.shortcutError = "功能开关未保存，部分快捷键无法恢复，请换一个组合"
			}
		}
	} else {
		a.shortcutError = ""
	}
	a.refreshTray()
	a.redraw()
}

func (a *Application) stopDisabledFeatures() {
	if !a.prefs.SelectionEnabled {
		a.cancelSelection()
		a.hideButton()
	}
	if !a.prefs.OCREnabled {
		a.cancelOCR(true)
		if a.query != nil {
			a.query.ocrCaptureFailed = false
		}
	}
	if a.query != nil && a.query.featureDisabled(a.prefs) {
		q := a.query
		a.query = nil
		q.close()
	}
}

func (a *Application) shortcutRecording() bool {
	return a.settings != nil && a.settings.recording != ""
}
func (a *Application) selectionAvailable() bool {
	return !a.quit && a.prefs.SelectionEnabled && !a.shortcutRecording()
}
func (a *Application) inputAvailable() bool {
	return !a.quit && a.prefs.InputEnabled && !a.shortcutRecording()
}
func (a *Application) automaticSelectionAvailable() bool {
	return a.selectionAvailable() && a.prefs.SelectionButton
}

func (a *Application) hideButton() {
	a.captureVersion++
	if a.captureCancel != nil {
		a.captureCancel()
		a.captureCancel = nil
	}
	if a.button != nil {
		window := a.button
		a.button = nil
		a.buttonSnapshot = platform.Snapshot{}
		window.Destroy()
	}
}
func (a *Application) cancelSelection() {
	a.selectionVersion++
	if a.selectionCancel != nil {
		a.selectionCancel()
		a.selectionCancel = nil
	}
}
func (a *Application) closeTransient() {
	a.cancelOCR(false)
	a.cancelSelection()
	a.hideButton()
	if a.query != nil {
		q := a.query
		a.query = nil
		q.close()
	}
}

func (a *Application) desktopEvent(event platform.Event) {
	if a.ocr != nil && a.ocr.selecting {
		if event.Kind == platform.Escape {
			a.cancelOCR(true)
		}
		return
	}
	own := event.ProcessID == os.Getpid() || (event.Window != 0 && a.desktop.IsOwnWindow(event.Window))
	switch event.Kind {
	case platform.PointerDown:
		if a.button != nil && event.Window != a.button.NativeHandle() {
			a.hideButton()
		}
		if a.query != nil && !a.query.pinned && event.Window != a.query.win.NativeHandle() {
			q := a.query
			if q.mode == translate.Input && q.composing && a.desktop.InputStillActive(q.win.NativeHandle()) {
				return
			}
			a.query = nil
			q.close()
		}
	case platform.PointerUp:
		if !own && a.automaticSelectionAvailable() && a.query == nil {
			a.lastMouseUp = time.Now()
			a.scheduleSelection()
		}
	case platform.Scroll:
		if !own {
			a.hideButton()
		}
	case platform.Key:
		a.lastMouseUp = time.Time{}
		a.hideButton()
	case platform.Escape:
		a.lastMouseUp = time.Time{}
		a.cancelSelection()
		a.hideButton()
		if a.query != nil && a.query.ocr && a.query.win != nil && event.Window == a.query.win.NativeHandle() {
			return
		}
		if q := a.query; q != nil && !q.composing {
			if q.ocrEditing {
				q.endOCREdit()
				q.invalidate()
			} else {
				a.query = nil
				q.close()
			}
		}
	case platform.Foreground:
		if !own {
			a.hideButton()
		}
		if a.query != nil && !a.query.pinned && a.query.mode == translate.Input && !a.desktop.InputStillActive(a.query.win.NativeHandle()) {
			q := a.query
			a.query = nil
			q.close()
		}
	case platform.SelectionChanged:
		if !own {
			a.hideButton()
			if a.automaticSelectionAvailable() && time.Since(a.lastMouseUp) < 400*time.Millisecond && a.query == nil {
				a.scheduleSelection()
			}
		}
	}
}
func (a *Application) scheduleSelection() {
	if !a.automaticSelectionAvailable() {
		return
	}
	if a.captureCancel != nil {
		a.captureCancel()
	}
	a.captureVersion++
	version := a.captureVersion
	jobCtx, jobCancel := context.WithCancel(context.Background())
	a.captureCancel = jobCancel
	go func() {
		timer := time.NewTimer(100 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-jobCtx.Done():
			return
		case <-timer.C:
		}
		ctx, cancel := context.WithTimeout(jobCtx, 750*time.Millisecond)
		defer cancel()
		snapshot, err := a.desktop.Capture(ctx)
		if jobCtx.Err() != nil {
			return
		}
		mygo.RunOnMain(func() {
			if jobCtx.Err() != nil || version != a.captureVersion || !a.automaticSelectionAvailable() || a.query != nil {
				return
			}
			if err == nil && strings.TrimSpace(snapshot.Text) != "" {
				a.showButton(snapshot)
			}
		})
	}()
}
func (a *Application) selectionAction() {
	if !a.selectionAvailable() || (a.query != nil && a.query.composing) {
		return
	}
	a.closeTransient()
	a.selectionVersion++
	version := a.selectionVersion
	jobCtx, jobCancel := context.WithCancel(context.Background())
	a.selectionCancel = jobCancel
	go func() {
		ctx, cancel := context.WithTimeout(jobCtx, time.Second)
		defer cancel()
		snapshot, err := a.desktop.Capture(ctx)
		if jobCtx.Err() != nil {
			return
		}
		a.onMain(func() {
			if jobCtx.Err() != nil || version != a.selectionVersion || !a.selectionAvailable() {
				return
			}
			a.selectionCancel = nil
			jobCancel()
			if err != nil {
				a.openSelectionError(selectionMessage(err))
				if a.query != nil && errors.Is(err, platform.ErrPermission) {
					a.query.errorKind = "permission"
				}
				return
			}
			a.openCard(snapshot)
		})
	}()
}
func selectionMessage(err error) string {
	switch {
	case errors.Is(err, platform.ErrNoSelection):
		return "未读取到选中文字"
	case errors.Is(err, platform.ErrPermission):
		if runtime.GOOS == "darwin" {
			return "请在系统设置的辅助功能中允许 selgo 读取选中文字。"
		}
		return "无法读取此窗口中的文字，请在非管理员窗口中重试。"
	case errors.Is(err, platform.ErrTimeout):
		return "读取文字超时，请重新选词。"
	case errors.Is(err, platform.ErrOwnWindow):
		return "请在其他应用中选择文字。"
	case errors.Is(err, platform.ErrUnsupported):
		return "无法读取这个应用中选中的文字。"
	case errors.Is(err, platform.ErrIncompleteSelection):
		return platform.ErrIncompleteSelection.Error()
	}
	return "暂时无法读取所选文字。"
}
func (a *Application) showButton(snapshot platform.Snapshot) {
	if !a.automaticSelectionAvailable() {
		return
	}
	a.hideButton()
	a.buttonSnapshot = snapshot
	options := selectionButtonOptions()
	options.Content = ui.View(a.selectionButtonView)
	a.button = mygo.NewWindow(options)
	a.desktop.ButtonWindow(a.button.NativeHandle())
	cursor := mygo.Screen.CursorScreenPoint()
	work := mygo.Screen.DisplayNearestPoint(cursor).WorkArea
	bounds := platform.PlacePopup(platform.Point(cursor), platform.Rect(work), selectionButtonWidth, selectionButtonHeight)
	a.button.SetMinimumSize(1, 1)
	setPopupBounds(a.button, bounds)
	a.button.ShowInactive()
}

func selectionButtonOptions() mygo.WindowOptions {
	return mygo.WindowOptions{
		Title: "selgo 译", Width: selectionButtonWidth, Height: selectionButtonHeight,
		Hidden: true, Frameless: true, Panel: true, AlwaysOnTop: true, SkipTaskbar: true,
		DisableResize: true, DisableMove: true, DisableShadow: true, Transparent: true,
		BackgroundColor: "#00000000",
	}
}

func (a *Application) selectionButtonView(c *ui.Context) {
	a.theme(c)
	c.Root().Background(ui.Transparent)
	ui.ButtonBase(c.Key("selection-translate")).Label("翻译所选文字").Fill().OnClick(func() { captured := a.buttonSnapshot; a.openCard(captured) }).Children(func() {
		ui.Image(c, a.selectionLogo).Size(selectionButtonWidth, selectionButtonHeight).Shrink(0).AccessHidden(true)
	})
}
func (a *Application) openInput(hint string) {
	if !a.inputAvailable() {
		return
	}
	if a.ocr == nil && a.query != nil && a.query.mode == translate.Input {
		a.query.win.Show()
		a.query.win.Focus()
		return
	}
	a.closeTransient()
	a.newQuery(translate.Input, "", hint)
}
func (a *Application) openCard(snapshot platform.Snapshot) {
	if !a.selectionAvailable() {
		return
	}
	a.closeTransient()
	a.newQuery(translate.Selection, snapshot.Text, "")
}

func (a *Application) openSelectionError(message string) {
	if !a.selectionAvailable() {
		return
	}
	a.closeTransient()
	a.newQuery(translate.Selection, "", "")
	a.query.errorText = message
	a.query.errorKind = "selection"
	a.query.win.Invalidate()
}
func platformShortcut(key string) string {
	if runtime.GOOS == "darwin" {
		key = strings.ReplaceAll(key, "Alt", "Option")
		key = strings.ReplaceAll(key, "Super", "Command")
	} else if runtime.GOOS == "windows" {
		key = strings.ReplaceAll(key, "Super", "Win")
	}
	return key
}
