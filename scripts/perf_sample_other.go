//go:build !windows

package main

import "errors"

func perfSample([]string) error {
	return errors.New("perf-sample uses Windows process counters")
}
