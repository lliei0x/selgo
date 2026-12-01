//go:build darwin

package platform

import (
	"errors"
	"fmt"

	"github.com/ebitengine/purego"
)

func ShowStartupError(title, message string) error {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	defer purego.Dlclose(lib)
	var create func(uintptr, string, uint32) uintptr
	var release func(uintptr)
	var alert func(float64, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, *uintptr) int32
	for _, symbol := range []struct {
		name string
		fn   any
	}{{"CFStringCreateWithCString", &create}, {"CFRelease", &release}, {"CFUserNotificationDisplayAlert", &alert}} {
		address, err := purego.Dlsym(lib, symbol.name)
		if err != nil {
			return err
		}
		purego.RegisterFunc(symbol.fn, address)
	}
	const utf8 = 0x08000100
	refs := []uintptr{create(0, title, utf8), create(0, message, utf8), create(0, "好", utf8)}
	defer func() {
		for _, ref := range refs {
			if ref != 0 {
				release(ref)
			}
		}
	}()
	for _, ref := range refs {
		if ref == 0 {
			return errors.New("无法创建启动错误提示")
		}
	}
	var response uintptr
	if code := alert(0, 0, 0, 0, 0, refs[0], refs[1], refs[2], 0, 0, &response); code != 0 {
		return fmt.Errorf("无法显示启动错误：%d", code)
	}
	return nil
}
