package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func perfSample(args []string) error {
	flags := flag.NewFlagSet("perf-sample", flag.ContinueOnError)
	pid := flags.Uint("pid", 0, "target Windows process ID")
	seconds := flags.Int("seconds", 60, "sampling duration in seconds")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *pid == 0 || *pid > math.MaxUint32 || *seconds < 1 || flags.NArg() != 0 {
		return errors.New("perf-sample requires -pid and a positive duration")
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ|windows.SYNCHRONIZE, false, uint32(*pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	path := make([]uint16, 32768)
	length := uint32(len(path))
	if err := windows.QueryFullProcessImageName(process, 0, &path[0], &length); err != nil {
		return err
	}
	cpuTime := func() (uint64, error) {
		var created, exited, kernel, user windows.Filetime
		err := windows.GetProcessTimes(process, &created, &exited, &kernel, &user)
		ticks := func(t windows.Filetime) uint64 { return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime) }
		return ticks(kernel) + ticks(user), err
	}
	initialCPU, err := cpuTime()
	if err != nil {
		return err
	}
	readMemory := windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	start := time.Now()
	var total, peak uint64
	samples := 0
	for time.Since(start).Seconds() < float64(*seconds) {

		var memory struct {
			Size, Faults                                                                                                        uint32
			PeakWS, WS, PeakPaged, Paged, PeakNonPaged, NonPaged, Pagefile, PeakPagefile, PrivateUsage, PrivateWS, SharedCommit uintptr
		}
		memory.Size = uint32(unsafe.Sizeof(memory))
		ok, _, err := readMemory.Call(uintptr(process), uintptr(unsafe.Pointer(&memory)), uintptr(memory.Size))
		if ok == 0 {
			return fmt.Errorf("read private working set: %w", err)
		}
		private := uint64(memory.PrivateWS)
		total += private
		peak = max(peak, private)
		samples++
		result, err := windows.WaitForSingleObject(process, 1000)
		if err != nil {
			return err
		}
		if result == windows.WAIT_OBJECT_0 {
			return errors.New("target process ended during sampling")
		}
	}
	elapsed := time.Since(start).Seconds()
	finalCPU, err := cpuTime()
	if err != nil {
		return err
	}
	processors := windows.GetActiveProcessorCount(0xffff)
	if processors == 0 {
		return errors.New("cannot determine logical processor count")
	}
	const mib = 1 << 20
	round := func(value, scale float64) float64 { return math.Round(value*scale) / scale }
	result := struct {
		Executable string  `json:"executable"`
		Seconds    float64 `json:"seconds"`
		Processors uint32  `json:"logicalProcessors"`
		CPU        float64 `json:"averageCPUPercent"`
		Average    float64 `json:"averagePrivateWorkingSetMiB"`
		Peak       float64 `json:"peakPrivateWorkingSetMiB"`
		Samples    int     `json:"samples"`
	}{
		windows.UTF16ToString(path[:length]), round(elapsed, 100), processors,
		round(float64(finalCPU-initialCPU)/1e7/elapsed/float64(processors)*100, 1000),
		round(float64(total)/float64(samples)/mib, 100), round(float64(peak)/mib, 100), samples,
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}
