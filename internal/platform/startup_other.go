//go:build !windows && !darwin

package platform

func ShowStartupError(title, message string) error { return nil }
