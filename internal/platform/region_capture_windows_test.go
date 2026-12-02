package platform

import (
	"context"
	"image"
	"os"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func TestWindowsOCROverlayEscapeWithoutDesktopObserver(t *testing.T) {
	if os.Getenv("SELGO_NATIVE_TESTS") != "1" {
		t.Skip("set SELGO_NATIVE_TESTS=1 on an interactive Windows desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	bounds := image.Rect(-32000, -32000, -31968, -31968)
	send := u32.NewProc("SendMessageW")
	desktop := windowsRegionOCR{}
	monitor, _, err := desktop.Monitor()
	if err != nil {
		t.Fatal(err)
	}
	sample := image.Rectangle{Min: monitor.Min, Max: monitor.Min.Add(image.Pt(32, 32))}
	for i := 0; i < 2; i++ {
		calls := 0
		screen, err := desktop.Freeze(context.Background(), sample)
		if err != nil {
			t.Fatal(err)
		}
		closeOverlay, err := desktop.Show(bounds, screen, func(box image.Rectangle, crop *OCRBitmap, err error) {
			calls++
			if !box.Empty() || crop != nil || err != nil {
				t.Error("Escape confirmed a selection or returned a capture error", box, crop, err)
			}
		})
		if err != nil {
			screen.Close()
			t.Fatal("cannot register overlay Escape on the test desktop", err)
		}
		window := regionHWND.Load()
		send.Call(window, 0x0201, 0, 0)
		send.Call(window, 0x0312, regionEscapeKey, 0x001b0000)
		closeOverlay()
		if calls != 1 || regionHWND.Load() != 0 || activeRegion != nil || len(screen.Pixels) != 0 {
			t.Fatal("Escape did not release the active overlay and its bitmap exactly once", calls)
		}
	}
}

func TestWindowsOCRFreezePreservesUncoveredPixels(t *testing.T) {
	if os.Getenv("SELGO_NATIVE_TESTS") != "1" {
		t.Skip("set SELGO_NATIVE_TESTS=1 on an interactive Windows desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dpi := u32.NewProc("SetThreadDpiAwarenessContext")
	if old, _, _ := dpi.Call(^uintptr(3)); old != 0 {
		defer dpi.Call(old)
	}
	desktop := windowsRegionOCR{}
	monitor, _, err := desktop.Monitor()
	if err != nil {
		t.Fatal(err)
	}
	bounds := image.Rectangle{Min: monitor.Min.Add(image.Pt(100, 100)), Max: monitor.Min.Add(image.Pt(180, 180))}
	newFixture := func(name string, stockBrush uintptr) (uintptr, func()) {
		t.Helper()
		instance, _, _ := k32.NewProc("GetModuleHandleW").Call(0)
		brush, _, _ := regionGDI.NewProc("GetStockObject").Call(stockBrush)
		className := syscall.StringToUTF16Ptr(name)
		class := regionWindowClass{proc: regionDefWindowProc.Addr(), instance: instance, brush: brush, name: className}
		if atom, _, err := u32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
			t.Fatal(err)
		}
		window, _, err := u32.NewProc("CreateWindowExW").Call(0x08000088, uintptr(unsafe.Pointer(className)), 0, 0x80000000,
			uintptr(bounds.Min.X), uintptr(bounds.Min.Y), uintptr(bounds.Dx()), uintptr(bounds.Dy()), 0, 0, instance, 0)
		if window == 0 {
			u32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(className)), instance)
			t.Fatal(err)
		}
		return window, func() {
			regionDestroyWindow.Call(window)
			u32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(className)), instance)
		}
	}
	base, destroyBase := newFixture("selgo.OCRTestBase", 0)
	defer destroyBase()
	card, destroyCard := newFixture("selgo.OCRTestPinned", 4)
	defer destroyCard()
	show := u32.NewProc("ShowWindow")
	update := u32.NewProc("UpdateWindow")
	show.Call(base, 4)
	update.Call(base)
	show.Call(card, 4)
	update.Call(card)
	assertColor := func(frame *OCRBitmap, want byte) {
		t.Helper()
		i := ((frame.Height/2)*frame.Width + frame.Width/2) * 4
		if p := frame.Pixels[i : i+3]; p[0] != want || p[1] != want || p[2] != want {
			t.Fatalf("sample pixel %v, want %d", p, want)
		}
	}
	capture := func() *OCRBitmap {
		t.Helper()
		frame, err := desktop.Freeze(context.Background(), bounds)
		if err != nil {
			t.Fatal(err)
		}
		return frame
	}
	covered := capture()
	defer covered.Close()
	assertColor(covered, 0)
	covered.Close()
	show.Call(card, 0)
	update.Call(base)
	frozen := capture()
	defer frozen.Close()
	assertColor(frozen, 255)
	show.Call(card, 4)
	update.Call(card)
	var crop *OCRBitmap
	closeOverlay, err := desktop.Show(bounds, frozen, func(_ image.Rectangle, selected *OCRBitmap, err error) {
		if err != nil {
			t.Error(err)
		}
		crop = selected
	})
	if err != nil {
		t.Fatal(err)
	}
	defer closeOverlay()
	send := u32.NewProc("SendMessageW")
	window := regionHWND.Load()
	send.Call(window, 0x0201, 0, 10|10<<16)
	send.Call(window, 0x0202, 0, 70|70<<16)
	if crop == nil || len(frozen.Pixels) != 0 {
		t.Fatal("confirmation did not transfer an independent crop and release the frame")
	}
	assertColor(crop, 255)
}
