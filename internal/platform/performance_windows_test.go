//go:build windows

package platform

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestNativeSelectionPerformance(t *testing.T) {
	dir := os.Getenv("SELGO_NATIVE_PERF_DIR")
	if dir == "" {
		t.Skip("set SELGO_NATIVE_PERF_DIR for controlled UIA performance measurement")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestNativeFixture$")
	cmd.Env = append(os.Environ(), "SELGO_NATIVE_FIXTURE=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	ready := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			ready <- scanner.Text()
		}
	}()
	select {
	case line := <-ready:
		if !strings.HasPrefix(line, "READY ") {
			t.Fatal("fixture startup failed")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("fixture startup timeout")
	}
	d := New()
	if err = d.Start(func(Event) {}); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	before := nativePerformanceMemory(t)
	var afterFirst map[string]uint64
	values := make([]float64, 0, 100)
	for i := 0; i < 100; i++ {
		fg, _, _ := getForeground.Call()
		if pidOf(fg) != cmd.Process.Pid {
			t.Fatal("fixture lost foreground; refusing to query another application")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		start := time.Now()
		snapshot, captureErr := d.Capture(ctx)
		elapsed := float64(time.Since(start)) / float64(time.Millisecond)
		cancel()
		if captureErr != nil {
			t.Fatal(captureErr)
		}
		if snapshot.ProcessID != cmd.Process.Pid || snapshot.Text != "hello" || snapshot.Bounds.Width <= 0 {
			t.Fatal("fixture result mismatch")
		}
		values = append(values, elapsed)
		if i == 0 {
			afterFirst = nativePerformanceMemory(t)
		}
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "uia.json")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	after := nativePerformanceMemory(t)
	if err = json.NewEncoder(f).Encode(map[string]any{"fixture": "RichEdit50W", "samples_ms": values, "memory_before": before, "memory_after_first": afterFirst, "memory_after_100": after}); err != nil {
		t.Fatal(err)
	}
	t.Logf("100 captures saved to %s", path)
	t.Logf("UIA first capture private working set: %.2f -> %.2f MiB; private commit: %.2f -> %.2f MiB", float64(before["private_ws"])/(1<<20), float64(afterFirst["private_ws"])/(1<<20), float64(before["private_commit"])/(1<<20), float64(afterFirst["private_commit"])/(1<<20))
}

func nativePerformanceMemory(t *testing.T) map[string]uint64 {
	t.Helper()
	var m struct {
		Size, Faults                                                                                                        uint32
		PeakWS, WS, PeakPaged, Paged, PeakNonPaged, NonPaged, Pagefile, PeakPagefile, PrivateUsage, PrivateWS, SharedCommit uintptr
	}
	m.Size = uint32(unsafe.Sizeof(m))
	process := ^uintptr(0)
	ok, _, err := syscall.NewLazyDLL("psapi.dll").NewProc("GetProcessMemoryInfo").Call(process, uintptr(unsafe.Pointer(&m)), uintptr(m.Size))
	if ok == 0 {
		t.Fatal(err)
	}
	var heap runtime.MemStats
	runtime.ReadMemStats(&heap)
	var handles uint32
	k32.NewProc("GetProcessHandleCount").Call(process, uintptr(unsafe.Pointer(&handles)))
	return map[string]uint64{"private_ws": uint64(m.PrivateWS), "total_ws": uint64(m.WS), "private_commit": uint64(m.PrivateUsage), "heap_alloc": heap.HeapAlloc, "handles": uint64(handles)}
}
