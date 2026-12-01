//go:build windows

package app

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"selgo/internal/platform"
)

func TestNativeSelectionButtonFrame(t *testing.T) {
	if os.Getenv("SELGO_NATIVE_TESTS") != "1" {
		t.Skip("set SELGO_NATIVE_TESTS=1 for the controlled Windows button fixture")
	}
	command := exec.Command(os.Args[0], "-test.run=^TestNativeSelectionButtonFrame$")
	command.Env = append(os.Environ(), "SELGO_BUTTON_FRAME_CHILD=1")

	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	err := command.Run()
	if err != nil {
		t.Fatal(err)
	}
}

func TestMain(m *testing.M) {
	if os.Getenv("SELGO_BUTTON_FRAME_CHILD") == "1" {
		if err := runNativeButtonFrameFixture(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runNativeButtonFrameFixture() error {
	if err := configureRendering(); err != nil {
		return err
	}
	var frameErr error
	mygo.App.SetName("selgo button frame fixture")
	mygo.App.WhenReady(func() {
		host := mygo.NewWindow(mygo.WindowOptions{Title: "selgo button frame test background", Width: 480, Height: 280, Hidden: true, Content: ui.View(func(c *ui.Context) {
			c.Root().Background(ui.Hex("#B9C6D6"))
			ui.Text(c, "Controlled 22px button fixture").Padding(20)
		})})
		host.SetPosition(500, 300)
		host.Show()
		a := testApp()
		a.prefs.SelectionEnabled = false
		options := selectionButtonOptions()
		options.Title = "selgo button frame fixture"
		options.Parent = host
		options.Content = ui.View(a.selectionButtonView)
		w := mygo.NewWindow(options)
		platform.New().ButtonWindow(w.NativeHandle())
		w.SetMinimumSize(1, 1)
		setPopupBounds(w, platform.Rect{X: 640, Y: 420, Width: 22, Height: 22})
		w.ShowInactive()
		mygo.RunOnMain(func() {
			get := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
			var rendering, corner uint32
			hrFrame, _, _ := get.Call(w.NativeHandle(), 1, uintptr(unsafe.Pointer(&rendering)), 4)
			hrCorner, _, _ := get.Call(w.NativeHandle(), 33, uintptr(unsafe.Pointer(&corner)), 4)
			fmt.Printf("Native frame: rendering=%d corner=%d bounds=%+v HRESULT=%#x/%#x\n", rendering, corner, w.Bounds(), hrFrame, hrCorner)
			style, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("GetWindowLongPtrW").Call(w.NativeHandle(), ^uintptr(15))
			fmt.Printf("Native style: %#x, HWND=%#x\n", style, w.NativeHandle())
			if hrFrame != 0 || hrCorner != 0 || rendering != 0 || corner != 1 || style&0x00C40000 != 0 || style&0x80000000 == 0 {
				frameErr = fmt.Errorf("native button frame not disabled: rendering=%d corner=%d style=%#x HRESULT=%#x/%#x", rendering, corner, style, hrFrame, hrCorner)
			}
			if b := w.Bounds(); b.Width != 22 || b.Height != 22 {
				frameErr = fmt.Errorf("native button must be 22x22 DIP: %+v", b)
			}
			seconds, _ := strconv.Atoi(os.Getenv("SELGO_BUTTON_FIXTURE_HOLD_SECONDS"))
			time.AfterFunc(time.Duration(min(max(seconds, 1), 60))*time.Second, func() {
				mygo.RunOnMain(func() { w.Destroy(); host.Destroy(); mygo.App.Quit() })
			})
		})
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	return frameErr
}
