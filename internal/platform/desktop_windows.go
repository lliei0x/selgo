//go:build windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	u32           = syscall.NewLazyDLL("user32.dll")
	ole32         = syscall.NewLazyDLL("ole32.dll")
	oleaut        = syscall.NewLazyDLL("oleaut32.dll")
	k32           = syscall.NewLazyDLL("kernel32.dll")
	getForeground = u32.NewProc("GetForegroundWindow")
	getPID        = u32.NewProc("GetWindowThreadProcessId")
	getAncestor   = u32.NewProc("GetAncestor")
	getCursor     = u32.NewProc("GetCursorPos")
	windowAt      = u32.NewProc("WindowFromPoint")
	callNext      = u32.NewProc("CallNextHookEx")
	setHook       = u32.NewProc("SetWindowsHookExW")
	unhook        = u32.NewProc("UnhookWindowsHookEx")
	postThread    = u32.NewProc("PostThreadMessageW")
)

func nativePointer(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

type winPoint struct{ X, Y int32 }
type winMessage struct {
	Window         uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Point          winPoint
	Private        uint32
}
type mouseData struct {
	Point             winPoint
	Data, Flags, Time uint32
	Extra             uintptr
}
type keyData struct {
	Key, Scan, Flags, Time uint32
	Extra                  uintptr
}
type captureJob struct {
	ctx   context.Context
	reply chan captureReply
}
type captureReply struct {
	snapshot Snapshot
	err      error
}

type windowsDesktop struct {
	jobs   chan captureJob
	stop   chan struct{}
	once   sync.Once
	thread uint32
	ready  chan error
}

func New() Desktop {
	return &windowsDesktop{jobs: make(chan captureJob), stop: make(chan struct{}), ready: make(chan error, 1)}
}

func (d *windowsDesktop) Start(emit func(Event)) error {
	go d.selectionWorker()
	go d.observe(emit)
	return <-d.ready
}

func (d *windowsDesktop) Close() {
	d.once.Do(func() {
		close(d.stop)
		if d.thread != 0 {
			postThread.Call(uintptr(d.thread), 0x12, 0, 0)
		}
	})
}

func (d *windowsDesktop) Capture(ctx context.Context) (Snapshot, error) {
	job := captureJob{ctx: ctx, reply: make(chan captureReply, 1)}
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

func pidOf(hwnd uintptr) int {
	var pid uint32
	getPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return int(pid)
}
func rootOf(hwnd uintptr) uintptr { r, _, _ := getAncestor.Call(hwnd, 2); return r }
func (d *windowsDesktop) IsOwnWindow(hwnd uintptr) bool {
	return hwnd != 0 && pidOf(hwnd) == os.Getpid()
}
func (d *windowsDesktop) Cursor() Point {
	var p winPoint
	getCursor.Call(uintptr(unsafe.Pointer(&p)))
	return Point{int(p.X), int(p.Y)}
}
func (d *windowsDesktop) WindowAt(p Point) uintptr {
	packed := uintptr(uint64(uint32(int32(p.X))) | uint64(uint32(int32(p.Y)))<<32)
	h, _, _ := windowAt.Call(packed)
	return rootOf(h)
}
func (d *windowsDesktop) Permission() bool { return true }
func (d *windowsDesktop) InputStillActive(hwnd uintptr) bool {
	fg, _, _ := getForeground.Call()
	if fg == hwnd || rootOf(fg) == rootOf(hwnd) {
		return true
	}

	owner, _, _ := u32.NewProc("GetWindow").Call(fg, 4)
	if owner == hwnd || (owner != 0 && rootOf(owner) == rootOf(hwnd)) {
		return true
	}

	var name [128]uint16
	u32.NewProc("GetClassNameW").Call(fg, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	class := syscall.UTF16ToString(name[:])
	return class == "MSCTFIME UI" || class == "IME" || class == "CiceroUIWndFrame"
}
func (d *windowsDesktop) ButtonWindow(hwnd uintptr) {
	style, _, _ := u32.NewProc("GetWindowLongPtrW").Call(hwnd, ^uintptr(19))
	u32.NewProc("SetWindowLongPtrW").Call(hwnd, ^uintptr(19), style|0x08000000|0x00000080)
	if err := configureButtonFrame(hwnd); err != nil {
		log.Printf("selgo: configure selection button frame: %v", err)
	}
}

func configureButtonFrame(hwnd uintptr) error {
	const (
		caption                  = 0x00C00000
		thickFrame               = 0x00040000
		systemMenu               = 0x00080000
		minimizeBox              = 0x00020000
		maximizeBox              = 0x00010000
		popup                    = 0x80000000
		noSizeMoveZActivateFrame = 0x0001 | 0x0002 | 0x0004 | 0x0010 | 0x0020
	)
	get := u32.NewProc("GetWindowLongPtrW")
	set := u32.NewProc("SetWindowLongPtrW")
	style, _, _ := get.Call(hwnd, ^uintptr(15))
	style = style&^(caption|thickFrame|systemMenu|minimizeBox|maximizeBox) | popup
	if previous, _, err := set.Call(hwnd, ^uintptr(15), style); previous == 0 && err != syscall.Errno(0) {
		return fmt.Errorf("set popup style: %w", err)
	}
	setAttribute := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	for _, attribute := range []struct{ id, value uint32 }{
		{33, 1},
		{34, 0xFFFFFFFE},
		{2, 1},
	} {
		value := attribute.value
		hr, _, _ := setAttribute.Call(hwnd, uintptr(attribute.id), uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
		if int32(hr) < 0 {
			return fmt.Errorf("DWM attribute %d: HRESULT %#x", attribute.id, hr)
		}
	}
	if ok, _, err := u32.NewProc("SetWindowPos").Call(hwnd, 0, 0, 0, 0, 0, noSizeMoveZActivateFrame); ok == 0 {
		return fmt.Errorf("refresh popup frame: %w", err)
	}
	return nil
}
func (d *windowsDesktop) observe(emit func(Event)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	id, _, _ := k32.NewProc("GetCurrentThreadId").Call()
	d.thread = uint32(id)

	var msg winMessage
	u32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
	mouseCallback := syscall.NewCallback(func(code int32, w, l uintptr) uintptr {
		if code >= 0 {
			data := (*mouseData)(nativePointer(l))
			p := Point{int(data.Point.X), int(data.Point.Y)}
			var kind EventKind
			relevant := true
			switch w {
			case 0x201, 0x204, 0x207:
				kind = PointerDown
			case 0x202:
				kind = PointerUp
			case 0x20a, 0x20e:
				kind = Scroll
			default:
				relevant = false
			}
			if relevant {
				h := d.WindowAt(p)
				if h == 0 || h != regionHWND.Load() {
					emit(Event{Kind: kind, Point: p, Window: h, ProcessID: pidOf(h)})
				}
			}
		}
		v, _, _ := callNext.Call(0, uintptr(code), w, l)
		return v
	})
	keyCallback := syscall.NewCallback(func(code int32, w, l uintptr) uintptr {
		if code >= 0 && (w == 0x100 || w == 0x104) {
			key := (*keyData)(nativePointer(l)).Key
			kind := Key
			if key == 0x1b {
				kind = Escape
			}
			if kind != Escape || regionHWND.Load() == 0 {
				h, _, _ := getForeground.Call()
				emit(Event{Kind: kind, Window: h, ProcessID: pidOf(h)})
			}
		}
		v, _, _ := callNext.Call(0, uintptr(code), w, l)
		return v
	})
	mouse, _, err := setHook.Call(14, mouseCallback, 0, 0)
	if mouse == 0 {
		d.ready <- err
		return
	}
	defer unhook.Call(mouse)
	keyboard, _, err := setHook.Call(13, keyCallback, 0, 0)
	if keyboard == 0 {
		d.ready <- err
		return
	}
	defer unhook.Call(keyboard)
	eventCallback := syscall.NewCallback(func(_ uintptr, event uint32, hwnd uintptr, object int32, child int32, thread uint32, timestamp uint32) uintptr {
		kind := Foreground
		if event == 0x8014 {
			kind = SelectionChanged
		}
		emit(Event{Kind: kind, Window: rootOf(hwnd), ProcessID: pidOf(hwnd)})
		return 0
	})
	setEvent := u32.NewProc("SetWinEventHook")
	fg, _, _ := setEvent.Call(3, 3, 0, eventCallback, 0, 0, 0)
	selection, _, _ := setEvent.Call(0x8014, 0x8014, 0, eventCallback, 0, 0, 0)
	defer u32.NewProc("UnhookWinEvent").Call(fg)
	defer u32.NewProc("UnhookWinEvent").Call(selection)
	d.ready <- nil
	for {
		r, _, _ := u32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		u32.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&msg)))
		u32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (d *windowsDesktop) selectionWorker() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := ole32.NewProc("CoInitializeEx").Call(0, 0)
	if int32(hr) < 0 {
		for {
			select {
			case j := <-d.jobs:
				j.reply <- captureReply{err: ErrUnsupported}
			case <-d.stop:
				return
			}
		}
	}
	defer ole32.NewProc("CoUninitialize").Call()
	for {
		select {
		case j := <-d.jobs:
			if j.ctx.Err() == nil {
				s, err := d.readSelection()
				j.reply <- captureReply{s, err}
			}
		case <-d.stop:
			return
		}
	}
}

type guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}
type comObject struct{ table *[64]uintptr }

func comCall(object uintptr, method int, args ...uintptr) uintptr {
	if object == 0 {
		return 0x80004003
	}
	v := (*comObject)(nativePointer(object)).table[method]
	all := append([]uintptr{object}, args...)
	r, _, _ := syscall.SyscallN(v, all...)
	return r
}
func release(object uintptr) {
	if object != 0 {
		comCall(object, 2)
	}
}
func ok(hr uintptr) bool { return int32(hr) >= 0 }

const (
	textPatternID                    = 10014
	isTextPatternAvailablePropertyID = 30040
	treeScopeDescendants             = 4
	maxSelectionRanges               = 64
	maxTextPatternCandidates         = 256
)

func textPatternSelection(element uintptr) (string, Rect, error) {
	var pattern uintptr
	hr := comCall(element, 16, textPatternID, uintptr(unsafe.Pointer(&pattern)))
	if !ok(hr) || pattern == 0 {
		if uint32(hr) == 0x80070005 {
			return "", Rect{}, ErrPermission
		}
		return "", Rect{}, fmt.Errorf("%w (TextPattern: %08x)", ErrUnsupported, uint32(hr))
	}
	defer release(pattern)
	var ranges uintptr
	if !ok(comCall(pattern, 5, uintptr(unsafe.Pointer(&ranges)))) || ranges == 0 {
		return "", Rect{}, ErrNoSelection
	}
	defer release(ranges)
	var count int32
	if !ok(comCall(ranges, 3, uintptr(unsafe.Pointer(&count)))) || count == 0 {
		return "", Rect{}, ErrNoSelection
	}
	return readSelectionRanges(count, func(index int32) (string, Rect, error) {
		var textRange uintptr
		if !ok(comCall(ranges, 4, uintptr(index), uintptr(unsafe.Pointer(&textRange)))) || textRange == 0 {
			return "", Rect{}, ErrIncompleteSelection
		}
		defer release(textRange)
		return textRangeSelection(textRange)
	})
}

func readSelectionRanges(count int32, read func(int32) (string, Rect, error)) (string, Rect, error) {
	if count < 0 || count > maxSelectionRanges {
		return "", Rect{}, ErrIncompleteSelection
	}
	texts := make([]string, 0, count)
	var bounds Rect
	for index := int32(0); index < count; index++ {
		text, currentBounds, err := read(index)
		if err != nil {
			return "", Rect{}, ErrIncompleteSelection
		}
		if text == "" {
			continue
		}
		texts = append(texts, text)
		if currentBounds.Width > 0 && currentBounds.Height > 0 && strings.TrimSpace(text) != "" {
			bounds = currentBounds
		}
	}
	text := strings.Join(texts, "\n")
	if strings.TrimSpace(text) == "" {
		return "", Rect{}, ErrNoSelection
	}
	return text, bounds, nil
}

func textRangeSelection(textRange uintptr) (string, Rect, error) {
	var str uintptr
	if !ok(comCall(textRange, 12, 6002, uintptr(unsafe.Pointer(&str)))) {
		return "", Rect{}, ErrIncompleteSelection
	}
	if str == 0 {
		return "", Rect{}, nil
	}
	length, _, _ := oleaut.NewProc("SysStringLen").Call(str)
	text := string(utf16.Decode(unsafe.Slice((*uint16)(nativePointer(str)), int(length))))
	oleaut.NewProc("SysFreeString").Call(str)
	var bounds Rect
	var array uintptr
	if ok(comCall(textRange, 10, uintptr(unsafe.Pointer(&array)))) && array != 0 {
		defer oleaut.NewProc("SafeArrayDestroy").Call(array)
		var lo, hi int32
		var data uintptr
		oleaut.NewProc("SafeArrayGetLBound").Call(array, 1, uintptr(unsafe.Pointer(&lo)))
		oleaut.NewProc("SafeArrayGetUBound").Call(array, 1, uintptr(unsafe.Pointer(&hi)))
		if hi-lo+1 >= 4 && hi-lo+1 < 10000 {
			hr, _, _ := oleaut.NewProc("SafeArrayAccessData").Call(array, uintptr(unsafe.Pointer(&data)))
			if ok(hr) && data != 0 {
				values := unsafe.Slice((*float64)(nativePointer(data)), int(hi-lo+1))
				last := values[len(values)-4:]
				bounds = Rect{int(last[0]), int(last[1]), int(last[2]), int(last[3])}
				oleaut.NewProc("SafeArrayUnaccessData").Call(array)
			}
		}
	}
	return text, bounds, nil
}

func probeSelection(element uintptr, text *string, bounds *Rect, best *error) bool {
	if element == 0 {
		return false
	}

	var pid int32
	hr := comCall(element, 20, uintptr(unsafe.Pointer(&pid)))
	if !ok(hr) {
		if uint32(hr) == 0x80070005 {
			*best = ErrPermission
		}
		return false
	}
	if pid <= 0 || int(pid) == os.Getpid() {
		return false
	}
	selected, selectedBounds, err := textPatternSelection(element)

	if errors.Is(err, ErrIncompleteSelection) {
		*best = err
		return true
	}
	if err == nil {
		*text, *bounds = selected, selectedBounds
		return true
	}
	if errors.Is(err, ErrPermission) || errors.Is(err, ErrNoSelection) && !errors.Is(*best, ErrPermission) {
		*best = err
	}
	return false
}

func probeParents(walker, element uintptr, text *string, bounds *Rect, best *error) bool {
	current := element
	for depth := 0; depth < 16; depth++ {
		var parent uintptr
		if !ok(comCall(walker, 3, current, uintptr(unsafe.Pointer(&parent)))) || parent == 0 {
			break
		}
		if current != element {
			release(current)
		}
		current = parent
		if probeSelection(current, text, bounds, best) {
			release(current)
			return true
		}
	}
	if current != element {
		release(current)
	}
	return false
}

func probeTextPatternDescendants(automation, root uintptr, text *string, bounds *Rect, best *error) bool {
	var property [24]byte
	*(*uint16)(unsafe.Pointer(&property[0])) = 11
	*(*int16)(unsafe.Pointer(&property[8])) = -1
	var condition uintptr
	if !ok(comCall(automation, 23, isTextPatternAvailablePropertyID, uintptr(unsafe.Pointer(&property[0])), uintptr(unsafe.Pointer(&condition)))) || condition == 0 {
		return false
	}
	defer release(condition)
	var elements uintptr
	if !ok(comCall(root, 6, treeScopeDescendants, condition, uintptr(unsafe.Pointer(&elements)))) || elements == 0 {
		return false
	}
	defer release(elements)
	var count int32
	if !ok(comCall(elements, 3, uintptr(unsafe.Pointer(&count)))) {
		return false
	}
	count = min(count, maxTextPatternCandidates)
	for index := int32(0); index < count; index++ {
		var element uintptr
		if !ok(comCall(elements, 4, uintptr(index), uintptr(unsafe.Pointer(&element)))) || element == 0 {
			continue
		}
		found := probeSelection(element, text, bounds, best)
		release(element)
		if found {
			return true
		}
	}
	return false
}

func (d *windowsDesktop) readSelection() (Snapshot, error) {
	foreground, _, _ := getForeground.Call()
	if d.IsOwnWindow(foreground) {
		return Snapshot{}, ErrOwnWindow
	}
	s := Snapshot{Source: foreground, Cursor: d.Cursor(), ProcessID: pidOf(foreground)}
	clsid := guid{0xff48dba4, 0x60ef, 0x4201, [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	iid := guid{0x30cbe57d, 0xd9d0, 0x452a, [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}
	var automation, element uintptr
	hr, _, _ := ole32.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&automation)))
	if !ok(hr) {
		return s, fmt.Errorf("%w (create UIA: %08x)", ErrUnsupported, uint32(hr))
	}
	defer release(automation)
	hr = comCall(automation, 8, uintptr(unsafe.Pointer(&element)))
	if !ok(hr) || element == 0 {
		return s, ErrNoSelection
	}
	defer release(element)
	var pid int32
	if ok(comCall(element, 20, uintptr(unsafe.Pointer(&pid)))) && int(pid) == os.Getpid() {
		return s, ErrOwnWindow
	}

	var property [24]byte
	if ok(comCall(element, 10, 30019, uintptr(unsafe.Pointer(&property[0])))) {
		if *(*uint16)(unsafe.Pointer(&property[0])) == 11 && *(*int16)(unsafe.Pointer(&property[8])) != 0 {
			return s, ErrPermission
		}
		oleaut.NewProc("VariantClear").Call(uintptr(unsafe.Pointer(&property[0])))
	}
	best := error(ErrUnsupported)
	var walker, pointed, root uintptr
	cursor := winPoint{int32(s.Cursor.X), int32(s.Cursor.Y)}
	if probeSelection(element, &s.Text, &s.Bounds, &best) {
		goto selected
	}
	if ok(comCall(automation, 16, uintptr(unsafe.Pointer(&walker)))) && walker != 0 {
		defer release(walker)
		if probeParents(walker, element, &s.Text, &s.Bounds, &best) {
			goto selected
		}
	}
	if ok(comCall(automation, 7, *(*uintptr)(unsafe.Pointer(&cursor)), uintptr(unsafe.Pointer(&pointed)))) && pointed != 0 {
		if probeSelection(pointed, &s.Text, &s.Bounds, &best) || walker != 0 && probeParents(walker, pointed, &s.Text, &s.Bounds, &best) {
			release(pointed)
			goto selected
		}
		release(pointed)
	}
	if ok(comCall(automation, 6, foreground, uintptr(unsafe.Pointer(&root)))) && root != 0 {
		if probeSelection(root, &s.Text, &s.Bounds, &best) || probeTextPatternDescendants(automation, root, &s.Text, &s.Bounds, &best) {
			release(root)
			goto selected
		}
		release(root)
	}
	return s, best

selected:
	if errors.Is(best, ErrIncompleteSelection) {
		return Snapshot{}, best
	}
	current, _, _ := getForeground.Call()
	if current != foreground {
		return Snapshot{}, ErrNoSelection
	}
	return s, nil
}
