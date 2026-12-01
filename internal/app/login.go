package app

import (
	"os"
	"runtime"
	"slices"

	"github.com/egoist/mygo"
)

const forwardedLoginArg = "--selgo-forwarded-login"

func requestSingleInstanceLock() bool {
	if runtime.GOOS != "windows" || !mygo.App.WasOpenedAtLogin() {
		return mygo.App.RequestSingleInstanceLock()
	}

	args := os.Args
	os.Args = append(slices.Clone(args), forwardedLoginArg)
	defer func() { os.Args = args }()
	return mygo.App.RequestSingleInstanceLock()
}

func isForwardedLogin(args []string) bool {
	return slices.Contains(args, forwardedLoginArg)
}

type loginSetting struct {
	read    func() bool
	write   func(bool) error
	enabled bool
	status  string
}

func (s *loginSetting) refresh() bool {
	if s.read == nil {
		return false
	}
	enabled := s.read()
	if enabled == s.enabled {
		return false
	}
	s.enabled = enabled
	s.status = ""
	return true
}

func (s *loginSetting) apply() {
	requested := s.enabled
	err := s.write(requested)
	s.enabled = s.read()
	s.status = ""
	if err != nil || s.enabled != requested {
		s.status = "未能更改开机自启。请检查系统的启动应用设置后重试。"
		if runtime.GOOS == "darwin" {
			s.status = "未能更改开机自启。请检查「系统设置 → 通用 → 登录项与扩展」后重试。"
		}
	}
}
