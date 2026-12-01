//go:build windows

package platform

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

func ShowStartupError(title, message string) error {
	caption, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return err
	}
	text, err := syscall.UTF16PtrFromString(message)
	if err != nil {
		return err
	}
	result, _, callErr := u32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(caption)), 0x10|0x10000)
	runtime.KeepAlive(text)
	runtime.KeepAlive(caption)
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return callErr
		}
		return errors.New("无法显示启动错误")
	}
	return nil
}
