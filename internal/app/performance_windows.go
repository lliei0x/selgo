//go:build perf && windows

package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"

	"selgo/internal/config"
	"selgo/internal/platform"
	"selgo/internal/translate"
)

var perf *performanceRun

type performanceEvent struct {
	AtMS   float64 `json:"at_ms"`
	Phase  string  `json:"phase"`
	Name   string  `json:"name"`
	MS     float64 `json:"ms,omitempty"`
	Detail string  `json:"detail,omitempty"`
}
type performanceSample struct {
	AtMS         float64 `json:"at_ms"`
	Phase        string  `json:"phase"`
	PrivateWS    uint64  `json:"private_ws"`
	WorkingSet   uint64  `json:"working_set"`
	PrivateBytes uint64  `json:"private_bytes"`
	CPU100NS     uint64  `json:"cpu_100ns"`
	Handles      uint32  `json:"handles"`
	GDI          uint32  `json:"gdi"`
	USER         uint32  `json:"user"`
	Goroutines   int     `json:"goroutines"`
	HeapAlloc    uint64  `json:"heap_alloc"`
	HeapSys      uint64  `json:"heap_sys"`
	HeapInuse    uint64  `json:"heap_inuse"`
	HeapIdle     uint64  `json:"heap_idle"`
	HeapReleased uint64  `json:"heap_released"`
	StackInuse   uint64  `json:"stack_inuse"`
	GC           uint32  `json:"gc"`
	PauseNS      uint64  `json:"pause_ns"`
}
type performanceRun struct {
	a         *Application
	mode, dir string
	start     int64
	freq      int64
	mu        sync.Mutex
	phase     string
	events    []performanceEvent
	samples   []performanceSample
	ready     map[*mygo.Window]chan int64
	results   chan performanceEvent
	stop      chan struct{}
	done      chan struct{}
	issues    []string
}

var perfKernel = syscall.NewLazyDLL("kernel32.dll")
var perfPSAPI = syscall.NewLazyDLL("psapi.dll")
var perfUser = syscall.NewLazyDLL("user32.dll")

func performanceClock() int64 {
	var n int64
	perfKernel.NewProc("QueryPerformanceCounter").Call(uintptr(unsafe.Pointer(&n)))
	return n
}

func configurePerformance(a *Application) {
	mode := os.Getenv("SELGO_PERF_MODE")
	dir := os.Getenv("SELGO_PERF_DIR")
	if mode == "" || dir == "" {
		return
	}
	if mode != "cold" && mode != "suite" && mode != "frames" && mode != "resources" && mode != "memory" {
		panic("invalid performance mode")
	}
	start, err := strconv.ParseInt(os.Getenv("SELGO_PERF_LAUNCH_QPC"), 10, 64)
	if err != nil {
		panic(err)
	}
	var freq int64
	perfKernel.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&freq)))
	perf = &performanceRun{a: a, mode: mode, dir: dir, start: start, freq: freq, phase: "startup", ready: map[*mygo.Window]chan int64{}, results: make(chan performanceEvent, 128), stop: make(chan struct{}), done: make(chan struct{})}

	a.prefs.Shortcuts = config.Shortcuts{Selection: "Ctrl+Alt+F11", Input: "Ctrl+Alt+F12"}
	a.prefs.OCREnabled = false
	if mode == "memory" {

		a.prefs.SelectionButton = false
	}
	mygo.App.WhenReady(func() { go perf.run() })
}
func observePerformanceWindow(w *mygo.Window) {
	if perf == nil {
		return
	}
	ch := make(chan int64, 1)
	perf.ready[w] = ch
	w.OnReadyToShow(func() { ch <- performanceClock(); perf.event("window_ready", 0, "") })
	foreground := func() string {
		hwnd, _, _ := perfUser.NewProc("GetForegroundWindow").Call()
		var pid uint32
		perfUser.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		return fmt.Sprintf("foreground_pid=%d own=%t", pid, pid == uint32(os.Getpid()))
	}
	w.OnBlur(func() { perf.event("window_blur", 0, foreground()) })
	w.OnClosed(func() { delete(perf.ready, w); perf.event("window_closed", 0, foreground()) })
}
func observePerformanceResult(q *queryWindow) {
	if perf == nil {
		return
	}
	e := performanceEvent{AtMS: perf.elapsed(), Name: "result_applied", Detail: q.errorText}
	select {
	case perf.results <- e:
	default:
	}
}
func (p *performanceRun) elapsed() float64 {
	return float64(performanceClock()-p.start) * 1000 / float64(p.freq)
}
func (p *performanceRun) event(name string, ms float64, detail string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, performanceEvent{p.elapsed(), p.phase, name, ms, detail})
}
func (p *performanceRun) stage(phase string) {
	p.mu.Lock()
	p.phase = phase
	p.mu.Unlock()
	p.event("phase", 0, phase)
	fmt.Fprintln(os.Stderr, "PERF_PHASE", phase)
}
func (p *performanceRun) main(fn func()) {
	done := make(chan any, 1)
	mygo.RunOnMain(func() {
		defer func() { done <- recover() }()
		fn()
	})
	select {
	case err := <-done:
		if err != nil {
			panic(err)
		}
	case <-time.After(15 * time.Second):
		panic("UI dispatcher timeout")
	}
}
func (p *performanceRun) closeWindows() {
	p.main(func() {
		p.a.closeTransient()
		if p.a.settings != nil {
			p.a.settings.win.Destroy()
		}
	})
}
func (p *performanceRun) waitWindow(open func() *mygo.Window) float64 {

	var foregroundThread, currentThread uintptr
	p.main(func() {
		foreground, _, _ := perfUser.NewProc("GetForegroundWindow").Call()
		foregroundThread, _, _ = perfUser.NewProc("GetWindowThreadProcessId").Call(foreground, 0)
		currentThread, _, _ = perfKernel.NewProc("GetCurrentThreadId").Call()
		if foregroundThread != 0 && foregroundThread != currentThread {
			perfUser.NewProc("AttachThreadInput").Call(currentThread, foregroundThread, 1)
		}
	})
	defer p.main(func() {
		if foregroundThread != 0 && foregroundThread != currentThread {
			perfUser.NewProc("AttachThreadInput").Call(currentThread, foregroundThread, 0)
		}
	})
	start := performanceClock()
	var w *mygo.Window
	var ready chan int64
	p.main(func() {
		w = open()
		ready = p.ready[w]
		if ready == nil {
			panic("window closed while opening")
		}
	})
	var end int64
	select {
	case end = <-ready:
	case <-time.After(15 * time.Second):
		p.main(func() {
			p.event("window_timeout", 0, fmt.Sprintf("destroyed=%t visible=%t", w.IsDestroyed(), w.IsVisible()))
		})
		panic("first frame timeout")
	}

	p.main(func() {
		if w.IsDestroyed() || !w.IsVisible() {
			panic("window lost before becoming interactive")
		}
	})
	ms := float64(end-start) * 1000 / float64(p.freq)
	p.event("first_frame_ms", ms, "")
	p.event("dispatch_to_responsive_ms", float64(performanceClock()-start)*1000/float64(p.freq), "")
	return ms
}
func (p *performanceRun) result(start float64) float64 {
	select {
	case e := <-p.results:
		if e.Detail != "" {
			p.issues = append(p.issues, p.phase+": "+e.Detail)
		}
		p.event("result_applied_ms", e.AtMS-start, e.Detail)
		return e.AtMS - start
	case <-time.After(12 * time.Second):
		panic("result timeout")
	}
}
func (p *performanceRun) drain() {
	for {
		select {
		case <-p.results:
		default:
			return
		}
	}
}

type performanceMemory struct {
	Size, Faults                                                                                                        uint32
	PeakWS, WS, PeakPaged, Paged, PeakNonPaged, NonPaged, Pagefile, PeakPagefile, PrivateUsage, PrivateWS, SharedCommit uintptr
}

func (p *performanceRun) sample() {
	process := ^uintptr(0)
	m := performanceMemory{}
	m.Size = uint32(unsafe.Sizeof(m))
	ok, _, err := perfPSAPI.NewProc("GetProcessMemoryInfo").Call(process, uintptr(unsafe.Pointer(&m)), uintptr(m.Size))
	if ok == 0 {
		panic(err)
	}
	var created, exited, kernel, user syscall.Filetime
	perfKernel.NewProc("GetProcessTimes").Call(process, uintptr(unsafe.Pointer(&created)), uintptr(unsafe.Pointer(&exited)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	ticks := func(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	var handles uint32
	perfKernel.NewProc("GetProcessHandleCount").Call(process, uintptr(unsafe.Pointer(&handles)))
	gdi, _, _ := perfUser.NewProc("GetGuiResources").Call(process, 0)
	usr, _, _ := perfUser.NewProc("GetGuiResources").Call(process, 1)
	var heap runtime.MemStats
	runtime.ReadMemStats(&heap)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.samples = append(p.samples, performanceSample{
		AtMS: p.elapsed(), Phase: p.phase, PrivateWS: uint64(m.PrivateWS), WorkingSet: uint64(m.WS), PrivateBytes: uint64(m.PrivateUsage),
		CPU100NS: ticks(kernel) + ticks(user), Handles: handles, GDI: uint32(gdi), USER: uint32(usr), Goroutines: runtime.NumGoroutine(),
		HeapAlloc: heap.HeapAlloc, HeapSys: heap.HeapSys, HeapInuse: heap.HeapInuse, HeapIdle: heap.HeapIdle, HeapReleased: heap.HeapReleased,
		StackInuse: heap.StackInuse, GC: heap.NumGC, PauseNS: heap.PauseTotalNs,
	})
}
func (p *performanceRun) monitor() {
	defer close(p.done)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			p.sample()
		case <-p.stop:
			p.sample()
			return
		}
	}
}

func (p *performanceRun) run() {
	go p.monitor()
	defer func() {
		if err := recover(); err != nil {
			p.issues = append(p.issues, fmt.Sprint(err))
		}
		p.closeWindows()
		close(p.stop)
		<-p.done
		p.mu.Lock()
		data := map[string]any{"mode": p.mode, "gc_probe": p.mode == "memory" && os.Getenv("SELGO_PERF_GC_PROBE") == "1", "pid": os.Getpid(), "logical_processors": runtime.NumCPU(), "events": p.events, "samples": p.samples, "issues": p.issues}
		p.mu.Unlock()
		b, err := json.MarshalIndent(data, "", "  ")
		if err == nil {
			err = os.WriteFile(filepath.Join(p.dir, "result.json"), b, 0600)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		mygo.RunOnMain(func() { mygo.App.Quit() })
	}()
	var initial chan int64
	p.main(func() {
		if p.a.shortcutError != "" {
			panic("isolated shortcut registration failed")
		}
		if p.a.settings != nil {
			initial = p.ready[p.a.settings.win]
		}
	})
	if initial != nil {
		select {
		case tick := <-initial:
			p.event("launch_to_first_frame_ms", float64(tick-p.start)*1000/float64(p.freq), "")
		case <-time.After(15 * time.Second):
			panic("startup frame timeout")
		}
	}
	p.main(func() {})
	p.event("launch_to_responsive_ms", p.elapsed(), "")
	if p.mode == "cold" {
		return
	}
	if p.mode == "resources" {
		p.resourceCycles()
		return
	}
	if p.mode == "memory" {
		p.memoryStages()
		return
	}
	p.closeWindows()
	p.stage("initial_idle")
	if p.mode == "suite" {
		time.Sleep(61 * time.Second)
	}
	p.stage("input_first_use")
	p.waitWindow(func() *mygo.Window { p.a.openInput(""); return p.a.query.win })
	p.closeWindows()
	p.stage("input_reopen")
	for i := 0; i < 30; i++ {
		p.waitWindow(func() *mygo.Window { p.a.openInput(""); return p.a.query.win })
		p.closeWindows()
	}
	p.stage("settings_reopen")
	for i := 0; i < 15; i++ {
		p.waitWindow(func() *mygo.Window { p.a.openSettings("general"); return p.a.settings.win })
		p.closeWindows()
	}
	p.stage("live_dictionary")
	start := p.elapsed()
	p.waitWindow(func() *mygo.Window {
		p.a.openCard(platform.Snapshot{Text: "serendipity", Cursor: platform.Point{X: 240, Y: 240}})
		return p.a.query.win
	})
	p.result(start)
	time.Sleep(100 * time.Millisecond)
	p.stage("live_audio")
	p.main(func() {
		if p.a.query.page.Result.Dictionary != nil {
			p.a.query.play("美式", p.a.query.page.Result.Dictionary.USAudio)
		}
	})
	audioPlayed := false
	for i := 0; i < 160; i++ {
		p.main(func() {
			q := p.a.query
			if q != nil && q.player != nil && q.player.Position() > 0 {
				audioPlayed = true
			}
		})
		if audioPlayed {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !audioPlayed {
		p.issues = append(p.issues, "audio did not advance")
	}
	p.event("audio_played", 0, strconv.FormatBool(audioPlayed))
	p.closeWindows()
	for i := 0; i < 5; i++ {
		p.stage("live_input")
		p.waitWindow(func() *mygo.Window { p.a.openInput(""); return p.a.query.win })
		p.drain()
		start = p.elapsed()
		p.main(func() { p.a.query.text = "你好，世界"; p.a.query.inputChanged(); p.a.query.win.Invalidate() })
		p.result(start)
		time.Sleep(50 * time.Millisecond)
		p.closeWindows()
	}

	mock := &performanceTransport{}
	service := translate.NewServiceWithTransport(mock)
	p.main(func() { p.a.service.Close(); p.a.service = service })
	p.stage("long_input")
	p.waitWindow(func() *mygo.Window { p.a.openInput(""); return p.a.query.win })
	p.drain()
	start = p.elapsed()
	p.main(func() {
		p.a.query.text = strings.Repeat("译", 3000)
		p.a.query.inputChanged()
		p.a.query.win.Invalidate()
	})
	p.result(start)
	time.Sleep(150 * time.Millisecond)
	p.stage("visible_long_idle")
	if p.mode == "suite" {
		time.Sleep(61 * time.Second)
	}
	p.stage("rapid_edits")
	p.main(func() {
		if p.a.query == nil || p.a.query.closed {
			panic("input window closed during visible_long_idle; discard this run")
		}
	})
	p.drain()
	before := mock.requests.Load()
	start = p.elapsed()
	for i := 0; i < 100; i++ {
		index := i
		p.main(func() {
			p.a.query.text = "public benchmark " + strconv.Itoa(index)
			p.a.query.inputChanged()
			p.a.query.win.Invalidate()
		})
		time.Sleep(5 * time.Millisecond)
	}
	p.result(start)
	p.event("http_requests", float64(mock.requests.Load()-before), "100 edits, 5ms apart, 300ms debounce")
	p.closeWindows()
	p.stage("dictionary_cache")
	p.drain()
	start = p.elapsed()
	p.waitWindow(func() *mygo.Window {
		p.a.openCard(platform.Snapshot{Text: "hello", Cursor: platform.Point{X: 240, Y: 240}})
		return p.a.query.win
	})
	p.result(start)
	before = mock.requests.Load()
	for i := 0; i < 20; i++ {
		p.drain()
		start = p.elapsed()
		p.main(func() { p.a.query.lookup("hello"); p.a.query.win.Invalidate() })
		p.result(start)
		p.main(func() { p.a.query.back(); p.a.query.win.Invalidate() })
	}
	p.event("cache_http_requests", float64(mock.requests.Load()-before), "")
	p.closeWindows()
	p.stage("warmed_idle")
	p.diagnostics()
	if p.mode == "suite" {
		time.Sleep(61 * time.Second)
	}
	for block := 1; block <= 3; block++ {
		p.stage(fmt.Sprintf("cycle_block_%d", block))
		for i := 0; i < 100; i++ {
			p.drain()
			p.waitWindow(func() *mygo.Window { p.a.openInput(""); return p.a.query.win })
			start = p.elapsed()
			p.main(func() {
				p.a.query.text = strings.Repeat("benchmark ", 30)
				p.a.query.inputChanged()
				p.a.query.win.Invalidate()
			})
			if i%10 == 0 {
				p.result(start)
				time.Sleep(50 * time.Millisecond)
			}
			p.closeWindows()
		}
		p.stage(fmt.Sprintf("recovery_%d", block))
		time.Sleep(16 * time.Second)
		p.diagnostics()
	}
	p.stage("final_idle")
	if p.mode == "suite" {
		time.Sleep(61 * time.Second)
	}
}

type performanceTransport struct{ requests atomic.Int64 }

func (t *performanceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.requests.Add(1)
	select {
	case <-time.After(20 * time.Millisecond):
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
	body := `{"ec":{"word":[{"return-phrase":{"l":{"i":"hello"}},"trs":[{"tr":[{"l":{"i":["int. 你好；喂","n. 问候"]}}]}]}]}}`
	if req.URL.Host == "edge.microsoft.com" {
		b, _ := io.ReadAll(req.Body)
		var texts []string
		_ = json.Unmarshal(b, &texts)
		target := req.URL.Query().Get("to")
		result, longText := "Public benchmark translation.", "Long translated text for scroll performance. "
		if target == "zh-Hans" {
			result, longText = "公开测试译文。", "用于滚动检查的较长译文。"
		}
		if len(texts) > 0 && len([]rune(texts[0])) == 3000 {
			result = strings.Repeat(longText, 120)
		}
		payload, _ := json.Marshal([]any{map[string]any{"translations": []any{map[string]any{"text": result, "to": target}}}})
		body = string(payload)
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}
