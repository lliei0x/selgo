//go:build !perf || !windows

package app

import "github.com/egoist/mygo"

func configurePerformance(*Application)     {}
func observePerformanceWindow(*mygo.Window) {}
func observePerformanceResult(*queryWindow) {}
