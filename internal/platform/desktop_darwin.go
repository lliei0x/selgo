//go:build darwin

package platform

import (
	"context"
	"os"
	"strings"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type cocoaPoint struct {
	_    structs.HostLayout
	X, Y float64
}

type cfRange struct {
	_                structs.HostLayout
	Location, Length int64
}
type cocoaSize struct {
	_             structs.HostLayout
	Width, Height float64
}
type cocoaRect struct {
	_      structs.HostLayout
	Origin cocoaPoint
	Size   cocoaSize
}

type darwinDesktop struct {
	global, local           objc.ID
	globalBlock, localBlock objc.Block
	jobs                    chan darwinJob
	stop                    chan struct{}
	once                    sync.Once
	activationObserver      objc.ID
	activationBlock         objc.Block
}
type darwinJob struct {
	reply chan captureReply
	ctx   context.Context
}
type captureReply struct {
	snapshot Snapshot
	err      error
}

var (
	macOnce         sync.Once
	macError        error
	axTrusted       func() bool
	axSystem        func() uintptr
	axCopy          func(uintptr, uintptr, *uintptr) int32
	axParam         func(uintptr, uintptr, uintptr, *uintptr) int32
	axPID           func(uintptr, *int32) int32
	axTimeout       func(uintptr, float32) int32
	axValue         func(uintptr, int32, unsafe.Pointer) bool
	cfCreateString  func(uintptr, string, uint32) uintptr
	cfStringLength  func(uintptr) int64
	cfStringBytes   func(uintptr, cfRange, uint32, uint8, bool, *byte, int64, *int64) int64
	cfRelease       func(uintptr)
	cfType          func(uintptr) uintptr
	cfStringType    func() uintptr
	cgEventCreate   func(uintptr) uintptr
	cgEventLocation func(uintptr) cocoaPoint
	objectSetClass  func(uintptr, uintptr) uintptr
	buttonClass     objc.Class
	buttonClassOnce sync.Once
)

func macInit() error {
	macOnce.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			macError = err
			return
		}
		ax, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			macError = err
			return
		}
		purego.RegisterLibFunc(&axTrusted, ax, "AXIsProcessTrusted")
		purego.RegisterLibFunc(&axSystem, ax, "AXUIElementCreateSystemWide")
		purego.RegisterLibFunc(&axCopy, ax, "AXUIElementCopyAttributeValue")
		purego.RegisterLibFunc(&axParam, ax, "AXUIElementCopyParameterizedAttributeValue")
		purego.RegisterLibFunc(&axPID, ax, "AXUIElementGetPid")
		purego.RegisterLibFunc(&axTimeout, ax, "AXUIElementSetMessagingTimeout")
		purego.RegisterLibFunc(&axValue, ax, "AXValueGetValue")
		purego.RegisterLibFunc(&cfCreateString, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&cfStringLength, cf, "CFStringGetLength")
		purego.RegisterLibFunc(&cfStringBytes, cf, "CFStringGetBytes")
		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&cfType, cf, "CFGetTypeID")
		purego.RegisterLibFunc(&cfStringType, cf, "CFStringGetTypeID")
		purego.RegisterLibFunc(&cgEventCreate, ax, "CGEventCreate")
		purego.RegisterLibFunc(&cgEventLocation, ax, "CGEventGetLocation")
		obj, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			macError = err
			return
		}
		purego.RegisterLibFunc(&objectSetClass, obj, "object_setClass")
	})
	return macError
}
func sel(s string) objc.SEL { return objc.RegisterName(s) }
func cls(s string) objc.ID  { return objc.ID(objc.GetClass(s)) }
func attribute(element uintptr, name string) (uintptr, int32) {
	key := cfCreateString(0, name, 0x08000100)
	defer cfRelease(key)
	var value uintptr
	code := axCopy(element, key, &value)
	return value, code
}
func cfText(value uintptr) (string, error) {
	if value == 0 || cfType(value) != cfStringType() {
		return "", ErrUnsupported
	}
	n := cfStringLength(value)
	return readCFText(n, func(buffer []byte) (int64, int64) {
		var used int64
		converted := cfStringBytes(value, cfRange{Length: n}, 0x08000100, 0, false, &buffer[0], int64(len(buffer)), &used)
		return converted, used
	})
}

func New() Desktop                        { return &darwinDesktop{jobs: make(chan darwinJob), stop: make(chan struct{})} }
func (d *darwinDesktop) Permission() bool { return macInit() == nil && axTrusted() }

func (d *darwinDesktop) Start(emit func(Event)) error {
	if err := macInit(); err != nil {
		return err
	}
	go func() {
		for {
			select {
			case job := <-d.jobs:
				if job.ctx.Err() == nil {
					s, e := d.readSelection()
					job.reply <- captureReply{s, e}
				}
			case <-d.stop:
				return
			}
		}
	}()
	const mask = 1<<1 | 1<<2 | 1<<3 | 1<<25 | 1<<22 | 1<<10
	forward := func(ev objc.ID, local bool) {
		typ := objc.Send[int64](ev, sel("type"))
		kind := PointerDown
		switch typ {
		case 2:
			kind = PointerUp
		case 22:
			kind = Scroll
		case 10:
			kind = Key
			if objc.Send[uint16](ev, sel("keyCode")) == 53 {
				kind = Escape
			}
		}
		p := d.Cursor()
		var window uintptr
		pid := 0
		if local {
			window = uintptr(ev.Send(sel("window")))
			pid = os.Getpid()
		}
		emit(Event{Kind: kind, Point: p, Window: window, ProcessID: pid})
	}
	d.globalBlock = objc.NewBlock(func(_ objc.Block, ev objc.ID) { forward(ev, false) })
	d.localBlock = objc.NewBlock(func(_ objc.Block, ev objc.ID) objc.ID { forward(ev, true); return ev })
	d.global = cls("NSEvent").Send(sel("addGlobalMonitorForEventsMatchingMask:handler:"), uint64(mask), d.globalBlock)
	d.local = cls("NSEvent").Send(sel("addLocalMonitorForEventsMatchingMask:handler:"), uint64(mask), d.localBlock)
	center := cls("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("notificationCenter"))
	name := cfCreateString(0, "NSWorkspaceDidActivateApplicationNotification", 0x08000100)
	defer cfRelease(name)
	d.activationBlock = objc.NewBlock(func(_ objc.Block, notification objc.ID) {
		key := cfCreateString(0, "NSWorkspaceApplicationKey", 0x08000100)
		defer cfRelease(key)
		app := notification.Send(sel("userInfo")).Send(sel("objectForKey:"), key)
		emit(Event{Kind: Foreground, ProcessID: int(objc.Send[int32](app, sel("processIdentifier")))})
	})
	d.activationObserver = center.Send(sel("addObserverForName:object:queue:usingBlock:"), name, objc.ID(0), objc.ID(0), d.activationBlock)
	return nil
}
func (d *darwinDesktop) Close() {
	d.once.Do(func() {
		close(d.stop)
		if d.global != 0 {
			cls("NSEvent").Send(sel("removeMonitor:"), d.global)
		}
		if d.local != 0 {
			cls("NSEvent").Send(sel("removeMonitor:"), d.local)
		}
		d.globalBlock.Release()
		d.localBlock.Release()
		if d.activationObserver != 0 {
			cls("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("notificationCenter")).Send(sel("removeObserver:"), d.activationObserver)
			d.activationBlock.Release()
		}
	})
}
func (d *darwinDesktop) Capture(ctx context.Context) (Snapshot, error) {
	job := darwinJob{reply: make(chan captureReply, 1), ctx: ctx}
	select {
	case d.jobs <- job:
	case <-ctx.Done():
		return Snapshot{}, ErrTimeout
	case <-d.stop:
		return Snapshot{}, ErrUnsupported
	}
	select {
	case r := <-job.reply:
		return r.snapshot, r.err
	case <-ctx.Done():
		return Snapshot{}, ErrTimeout
	case <-d.stop:
		return Snapshot{}, ErrUnsupported
	}
}
func (d *darwinDesktop) readSelection() (Snapshot, error) {
	if !d.Permission() {
		return Snapshot{}, ErrPermission
	}
	system := axSystem()
	defer cfRelease(system)
	axTimeout(system, 0.5)
	element, code := attribute(system, "AXFocusedUIElement")
	if code != 0 || element == 0 {
		return Snapshot{}, ErrNoSelection
	}
	defer cfRelease(element)
	axTimeout(element, 0.5)
	var pid int32
	axPID(element, &pid)
	if int(pid) == os.Getpid() {
		return Snapshot{}, ErrOwnWindow
	}
	s := Snapshot{ProcessID: int(pid), Source: uintptr(pid), Cursor: d.Cursor()}
	role, _ := attribute(element, "AXSubrole")
	if role != 0 {
		text, _ := cfText(role)
		cfRelease(role)
		if text == "AXSecureTextField" {
			return s, ErrPermission
		}
	}
	text, code := attribute(element, "AXSelectedText")
	if code != 0 || text == 0 {
		if code == -25204 {
			return s, ErrTimeout
		}
		return s, ErrUnsupported
	}
	defer cfRelease(text)
	selected, readErr := cfText(text)
	if readErr != nil {
		return s, readErr
	}
	s.Text = selected
	if s.Text == "" {
		return s, ErrNoSelection
	}
	rangeValue, _ := attribute(element, "AXSelectedTextRange")
	if rangeValue != 0 {
		defer cfRelease(rangeValue)
		key := cfCreateString(0, "AXBoundsForRange", 0x08000100)
		defer cfRelease(key)
		var bounds uintptr
		if axParam(element, key, rangeValue, &bounds) == 0 && bounds != 0 {
			defer cfRelease(bounds)
			var r cocoaRect
			if axValue(bounds, 3, unsafe.Pointer(&r)) {
				s.Bounds = Rect{int(r.Origin.X), int(r.Origin.Y), int(r.Size.Width), int(r.Size.Height)}
			}
		}
	}
	return s, nil
}
func (d *darwinDesktop) Cursor() Point {
	if macInit() != nil {
		return Point{}
	}
	e := cgEventCreate(0)
	if e == 0 {
		return Point{}
	}
	defer cfRelease(e)
	p := cgEventLocation(e)
	return Point{int(p.X), int(p.Y)}
}

func (d *darwinDesktop) IsOwnWindow(window uintptr) bool { return window != 0 }
func mainScreenHeight() float64 {
	screens := cls("NSScreen").Send(sel("screens"))
	screen := screens.Send(sel("objectAtIndex:"), uint64(0))
	return objc.Send[cocoaRect](screen, sel("frame")).Size.Height
}
func (d *darwinDesktop) WindowAt(p Point) uintptr {
	point := cocoaPoint{X: float64(p.X), Y: mainScreenHeight() - float64(p.Y)}
	n := objc.Send[int64](cls("NSWindow"), sel("windowNumberAtPoint:belowWindowWithWindowNumber:"), point, int64(0))
	return uintptr(cls("NSApplication").Send(sel("sharedApplication")).Send(sel("windowWithWindowNumber:"), n))
}
func (d *darwinDesktop) InputStillActive(window uintptr) bool {
	key := cls("NSApplication").Send(sel("sharedApplication")).Send(sel("keyWindow"))
	if uintptr(key) == window {
		return true
	}
	if key != 0 && uintptr(key.Send(sel("parentWindow"))) == window {
		return true
	}
	app := cls("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("frontmostApplication"))
	bundle := app.Send(sel("bundleIdentifier"))
	name := objc.Send[string](bundle, sel("UTF8String"))
	return strings.HasPrefix(name, "com.apple.inputmethod.")
}
func (d *darwinDesktop) ButtonWindow(window uintptr) {

	buttonClassOnce.Do(func() {
		buttonClass, _ = objc.RegisterClass("SelgoPassiveButtonPanel", objc.GetClass("MyGoPanel"), nil, nil,
			[]objc.MethodDef{{Cmd: sel("canBecomeKeyWindow"), Fn: func(objc.ID, objc.SEL) bool { return false }}})
	})
	if buttonClass != 0 {
		objectSetClass(window, uintptr(buttonClass))
	}
	objc.ID(window).Send(sel("setHidesOnDeactivate:"), false)
}
