package app

import "runtime"

func systemFont() string {
	switch runtime.GOOS {
	case "windows":
		return "Segoe UI, Microsoft YaHei UI, system-ui"
	case "darwin":
		return "system-ui, PingFang SC"
	default:
		return "system-ui"
	}
}
