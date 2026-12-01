//go:build windows

package app

import (
	"os"
	"runtime"
)

func configureRendering() error {
	if err := os.Setenv("MYGO_GPU", "0"); err != nil {
		return err
	}

	if runtime.GOMAXPROCS(0) > 4 {
		runtime.GOMAXPROCS(4)
	}
	return nil
}
