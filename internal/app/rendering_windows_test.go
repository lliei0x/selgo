//go:build windows

package app

import (
	"os"
	"runtime"
	"testing"
)

func TestWindowsRenderingAvoidsPerWindowDevice(t *testing.T) {
	previous := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(previous)

	t.Setenv("MYGO_GPU", "1")
	if err := configureRendering(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("MYGO_GPU") != "0" {
		t.Fatal("Windows low-memory rendering not configured")
	}
	if got := runtime.GOMAXPROCS(0); got != min(previous, 4) {
		t.Fatalf("parallelism = %d", got)
	}
}
