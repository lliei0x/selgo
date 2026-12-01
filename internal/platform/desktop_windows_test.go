//go:build windows

package platform

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestNativeSelection(t *testing.T) {
	if os.Getenv("SELGO_NATIVE_TESTS") != "1" {
		t.Skip("set SELGO_NATIVE_TESTS=1 for the controlled Windows UIA fixture")
	}
	command := exec.Command(os.Args[0], "-test.run=^TestNativeFixture$")
	command.Env = append(os.Environ(), "SELGO_NATIVE_FIXTURE=1")
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Kill(); _ = command.Wait() })
	ready := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			ready <- scanner.Text()
		}
	}()
	select {
	case line := <-ready:
		if !strings.HasPrefix(line, "READY ") {
			t.Fatal(line)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("fixture did not open")
	}
	fg, _, _ := getForeground.Call()
	if pidOf(fg) != command.Process.Pid {
		t.Fatal("fixture did not obtain foreground; refusing to query another application")
	}
	d := New()
	if err = d.Start(func(Event) {}); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	s, err := d.Capture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if s.Text != "hello" {
		t.Fatalf("fixture selection mismatch: %q", s.Text)
	}
	if s.ProcessID != command.Process.Pid {
		t.Fatal("selection did not originate in fixture")
	}
	if s.Bounds.Width <= 0 || s.Bounds.Height <= 0 {
		t.Fatalf("missing range geometry: %+v", s.Bounds)
	}
}

func TestNativeFixture(t *testing.T) {
	if os.Getenv("SELGO_NATIVE_FIXTURE") != "1" {
		t.Skip("child fixture only")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	class, _ := syscall.UTF16PtrFromString("SelgoNativeSelectionFixture")
	var button uintptr
	clicks := 0
	callback := syscall.NewCallback(func(h uintptr, msg uint32, w, l uintptr) uintptr {
		if msg == 0x111 && w&0xffff == 777 && w>>16 == 0 && l == button {
			clicks++
			label, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Clicks:%d", clicks))
			u32.NewProc("SetWindowTextW").Call(button, uintptr(unsafe.Pointer(label)))
		}
		r, _, _ := u32.NewProc("DefWindowProcW").Call(h, uintptr(msg), w, l)
		return r
	})
	windowClass := struct {
		Style                                        uint32
		Procedure                                    uintptr
		ClassExtra, WindowExtra                      int32
		Instance, Icon, Cursor, Background, MenuName uintptr
		Name                                         *uint16
	}{Procedure: callback, Background: 6, Name: class}
	if atom, _, err := u32.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&windowClass))); atom == 0 {
		fmt.Println("ERROR " + err.Error())
		return
	}
	text, _ := syscall.UTF16PtrFromString("selgo native selection fixture")
	hwnd, _, err := u32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(text)), 0x10cf0000, 120, 120, 600, 250, 0, 0, 0, 0)
	if hwnd == 0 {
		fmt.Println("ERROR " + err.Error())
		return
	}
	_ = syscall.NewLazyDLL("Msftedit.dll").Load()
	editClass, _ := syscall.UTF16PtrFromString("RICHEDIT50W")
	sample, _ := syscall.UTF16PtrFromString("hello selgo native selection fixture")
	edit, _, _ := u32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(editClass)), uintptr(unsafe.Pointer(sample)), 0x50010004, 10, 10, 500, 100, hwnd, 0, 0, 0)
	buttonClass, _ := syscall.UTF16PtrFromString("BUTTON")
	buttonText, _ := syscall.UTF16PtrFromString("Clicks:0")

	button, _, _ = u32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(buttonClass)), uintptr(unsafe.Pointer(buttonText)), 0x50010000, 10, 145, 160, 40, hwnd, 777, 0, 0)
	u32.NewProc("ShowWindow").Call(hwnd, 5)
	fg, _, _ := getForeground.Call()
	foregroundThread, _, _ := getPID.Call(fg, 0)
	thisThread, _, _ := k32.NewProc("GetCurrentThreadId").Call()
	u32.NewProc("AttachThreadInput").Call(thisThread, foregroundThread, 1)
	u32.NewProc("SetForegroundWindow").Call(hwnd)
	u32.NewProc("SetFocus").Call(edit)
	u32.NewProc("SendMessageW").Call(edit, 0xb1, 0, 5)
	u32.NewProc("AttachThreadInput").Call(thisThread, foregroundThread, 0)
	fmt.Println("READY " + strconv.FormatUint(uint64(hwnd), 10) + " " + strconv.FormatUint(uint64(edit), 10) + " " + strconv.FormatUint(uint64(button), 10))
	var msg winMessage
	for {
		r, _, _ := u32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		u32.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&msg)))
		u32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
	}
}
