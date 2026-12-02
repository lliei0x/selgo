package platform

import (
	"context"
	"image"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	regionGDI           = windows.NewLazySystemDLL("gdi32.dll")
	regionDWM           = windows.NewLazySystemDLL("dwmapi.dll")
	regionGetDC         = u32.NewProc("GetDC")
	regionReleaseDC     = u32.NewProc("ReleaseDC")
	regionDeleteObject  = regionGDI.NewProc("DeleteObject")
	regionDefWindowProc = u32.NewProc("DefWindowProcW")
	regionDestroyWindow = u32.NewProc("DestroyWindow")
	regionInvalidate    = u32.NewProc("InvalidateRect")
	regionRegisterKey   = u32.NewProc("RegisterHotKey")
	regionUnregisterKey = u32.NewProc("UnregisterHotKey")
)

const regionEscapeKey = 1

type windowsRegionOCR struct{}

func NewRegionOCR() RegionOCR {
	if windows.RtlGetVersion().BuildNumber >= 22000 {
		return windowsRegionOCR{}
	}
	return nil
}

func (windowsRegionOCR) Monitor() (image.Rectangle, int64, error) {
	var cursor winPoint
	if ok, _, _ := getCursor.Call(uintptr(unsafe.Pointer(&cursor))); ok == 0 {
		return image.Rectangle{}, 0, ErrOCRCapture
	}
	point := uintptr(uint64(uint32(cursor.X)) | uint64(uint32(cursor.Y))<<32)
	monitor, _, _ := u32.NewProc("MonitorFromPoint").Call(point, 2)
	info := struct {
		size         uint32
		bounds, work [4]int32
		flags        uint32
	}{}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := u32.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return image.Rectangle{}, 0, ErrOCRCapture
	}
	r := info.bounds
	return image.Rect(int(r[0]), int(r[1]), int(r[2]), int(r[3])), int64(monitor), nil
}

type regionBitmapInfo struct {
	size                     uint32
	width, height            int32
	planes, bits             uint16
	compression, imageSize   uint32
	xResolution, yResolution int32
	colors, important        uint32
}

func regionDIB(width, height int) regionBitmapInfo {
	return regionBitmapInfo{size: 40, width: int32(width), height: -int32(height), planes: 1, bits: 32}
}

func (windowsRegionOCR) Freeze(ctx context.Context, bounds image.Rectangle) (*OCRBitmap, error) {
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 || int64(width)*int64(height) > 40_000_000 {
		return nil, ErrOCRCapture
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	regionDWM.NewProc("DwmFlush").Call()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	screen, _, _ := regionGetDC.Call(0)
	if screen == 0 {
		return nil, ErrOCRCapture
	}
	defer regionReleaseDC.Call(0, screen)
	dc, _, _ := regionGDI.NewProc("CreateCompatibleDC").Call(screen)
	if dc == 0 {
		return nil, ErrOCRCapture
	}
	defer regionGDI.NewProc("DeleteDC").Call(dc)
	info := regionDIB(width, height)
	var pixels unsafe.Pointer
	bitmap, _, _ := regionGDI.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bitmap == 0 || pixels == nil {
		if bitmap != 0 {
			regionDeleteObject.Call(bitmap)
		}
		return nil, ErrOCRCapture
	}
	transferred := false
	defer func() {
		if !transferred {
			regionDeleteObject.Call(bitmap)
		}
	}()
	selectObject := regionGDI.NewProc("SelectObject")
	old, _, _ := selectObject.Call(dc, bitmap)
	if old == 0 || old == ^uintptr(0) {
		return nil, ErrOCRCapture
	}
	defer selectObject.Call(dc, old)
	if ok, _, _ := regionGDI.NewProc("BitBlt").Call(dc, 0, 0, uintptr(width), uintptr(height), screen, uintptr(bounds.Min.X), uintptr(bounds.Min.Y), 0x40CC0020); ok == 0 {
		return nil, ErrOCRCapture
	}
	if ok, _, _ := regionGDI.NewProc("GdiFlush").Call(); ok == 0 {
		return nil, ErrOCRCapture
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	transferred = true
	return &OCRBitmap{
		Pixels: unsafe.Slice((*byte)(pixels), width*height*4), Width: width, Height: height,
		release: func() { regionDeleteObject.Call(bitmap) },
	}, nil
}

type regionWindowClass struct {
	style                         uint32
	proc                          uintptr
	classExtra, windowExtra       int32
	instance, icon, cursor, brush uintptr
	menu, name                    *uint16
}

type regionOverlay struct {
	window     uintptr
	bounds     image.Rectangle
	screen     *OCRBitmap
	done       func(image.Rectangle, *OCRBitmap, error)
	start, end image.Point
	dragging   bool
}

var (
	regionClass      = syscall.StringToUTF16Ptr("selgo.RegionOCR")
	regionClassReady bool
	activeRegion     *regionOverlay
	regionHWND       atomic.Uintptr
)

func (windowsRegionOCR) Show(bounds image.Rectangle, screen *OCRBitmap, done func(image.Rectangle, *OCRBitmap, error)) (func(), error) {
	instance, _, _ := k32.NewProc("GetModuleHandleW").Call(0)
	if !regionClassReady {
		cursor, _, _ := u32.NewProc("LoadCursorW").Call(0, 32515)
		class := regionWindowClass{proc: syscall.NewCallback(regionWindowProc), instance: instance, cursor: cursor, name: regionClass}
		if atom, _, _ := u32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
			return nil, ErrOCRCapture
		}
		regionClassReady = true
	}
	window, _, _ := u32.NewProc("CreateWindowExW").Call(
		0x08000088, uintptr(unsafe.Pointer(regionClass)), 0, 0x80000000,
		uintptr(bounds.Min.X), uintptr(bounds.Min.Y), uintptr(bounds.Dx()), uintptr(bounds.Dy()), 0, 0, instance, 0)
	if window == 0 {
		return nil, ErrOCRCapture
	}

	if registered, _, _ := regionRegisterKey.Call(window, regionEscapeKey, 0x4000, 0x1b); registered == 0 {
		regionDestroyWindow.Call(window)
		return nil, ErrOCRCapture
	}
	overlay := &regionOverlay{window: window, bounds: bounds, screen: screen, done: done}
	activeRegion = overlay
	regionHWND.Store(window)
	u32.NewProc("ShowWindow").Call(window, 4)
	return overlay.close, nil
}

func (o *regionOverlay) close() {
	if o.window == 0 {
		return
	}
	window := o.window
	o.window = 0
	if o.screen.release != nil {
		regionGDI.NewProc("GdiFlush").Call()
	}
	o.screen.Close()
	o.screen = nil
	o.done = nil
	activeRegion = nil
	regionUnregisterKey.Call(window, regionEscapeKey)
	regionDestroyWindow.Call(window)
	regionHWND.Store(0)
}

func (o *regionOverlay) cursor() image.Point {
	var p winPoint
	getCursor.Call(uintptr(unsafe.Pointer(&p)))
	return image.Pt(int(p.X), int(p.Y)).Sub(o.bounds.Min)
}

func (o *regionOverlay) finish() {
	r := regionRect(o.start, o.end, o.screenBounds())

	pixels, done := o.screen.crop(r), o.done
	o.close()
	done(r, pixels, nil)
}

func (o *regionOverlay) abort(err error) {
	done := o.done
	o.close()
	done(image.Rectangle{}, nil, err)
}

func (o *regionOverlay) screenBounds() image.Rectangle {
	return image.Rectangle{Max: o.bounds.Size()}
}

func regionWindowProc(window uintptr, message uint32, wparam, lparam uintptr) uintptr {
	if o := activeRegion; o != nil && o.window == window {
		switch message {
		case 0x0312:
			if wparam == regionEscapeKey {
				o.abort(nil)
				return 0
			}
		case 0x0021:
			return 3
		case 0x0014:
			return 1
		case 0x000F:
			o.paint()
			return 0
		case 0x0201:
			o.start = image.Pt(int(int16(lparam)), int(int16(lparam>>16)))
			o.end = o.start
			o.dragging = true

			if id, _, _ := u32.NewProc("SetTimer").Call(window, 1, 16, 0); id == 0 {
				o.abort(ErrOCRCapture)
			}
			return 0
		case 0x0202:
			if o.dragging {
				o.end = image.Pt(int(int16(lparam)), int(int16(lparam>>16)))
				o.finish()
			}
			return 0
		case 0x0113:
			o.end = o.cursor()
			if down, _, _ := u32.NewProc("GetAsyncKeyState").Call(1); down&0x8000 == 0 {
				o.finish()
			} else {
				regionInvalidate.Call(window, 0, 0)
			}
			return 0
		}
	}
	result, _, _ := regionDefWindowProc.Call(window, uintptr(message), wparam, lparam)
	return result
}

func (o *regionOverlay) paint() {
	var paint struct {
		dc              uintptr
		erase           int32
		rect            [4]int32
		restore, update int32
		reserved        [32]byte
	}
	dc, _, _ := u32.NewProc("BeginPaint").Call(o.window, uintptr(unsafe.Pointer(&paint)))
	defer u32.NewProc("EndPaint").Call(o.window, uintptr(unsafe.Pointer(&paint)))
	if dc == 0 {
		return
	}
	w, h := uintptr(o.screen.Width), uintptr(o.screen.Height)
	dib := regionDIB(int(w), int(h))
	regionGDI.NewProc("StretchDIBits").Call(dc, 0, 0, w, h, 0, 0, w, h,
		uintptr(unsafe.Pointer(&o.screen.Pixels[0])), uintptr(unsafe.Pointer(&dib)), 0, 0x00CC0020)
	if r := regionRect(o.start, o.end, o.screenBounds()); o.dragging && !r.Empty() {
		rect := [4]int32{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
		u32.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&rect)))
	}
}
