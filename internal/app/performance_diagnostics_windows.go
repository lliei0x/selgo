//go:build perf && windows

package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"selgo/internal/translate"
)

func (p *performanceRun) diagnostics() {
	if p.mode != "frames" && p.mode != "resources" && p.mode != "memory" {
		return
	}
	types, err := performanceHandleTypes()
	if err != nil {
		p.event("diagnostic_error", 0, err.Error())
		return
	}
	b, err := json.MarshalIndent(types, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(p.dir, p.phase+"-handles.json"), b, 0600)
	}
	if err != nil {
		p.event("diagnostic_error", 0, err.Error())
	}
	if modules, err := performanceModules(); err == nil {
		b, err := json.MarshalIndent(modules, "", "  ")
		if err == nil {
			err = os.WriteFile(filepath.Join(p.dir, p.phase+"-modules.json"), b, 0600)
		}
		if err != nil {
			p.event("diagnostic_error", 0, err.Error())
		}
	} else {
		p.event("diagnostic_error", 0, err.Error())
	}
	f, err := os.Create(filepath.Join(p.dir, p.phase+"-heap.pprof"))
	if err == nil {
		_ = pprof.WriteHeapProfile(f)
		_ = f.Close()
	}
}

func (p *performanceRun) memoryStages() {
	probeGC := os.Getenv("SELGO_PERF_GC_PROBE") == "1"
	observe := func(phase string, visible func() bool) {
		p.stage(phase)
		for range 16 {
			time.Sleep(time.Second)
			if visible != nil {
				p.main(func() {
					if !visible() {
						panic("memory diagnostic window closed; discard this run")
					}
				})
			}
		}
		p.diagnostics()
	}
	p.closeWindows()
	observe("memory_initial_idle", nil)
	for _, tab := range []string{"general", "appearance"} {
		p.waitWindow(func() *mygo.Window { p.a.openSettings(tab); return p.a.settings.win })
		observe("memory_settings_"+tab, func() bool { return p.a.settings != nil && p.a.settings.win.IsVisible() })
		p.closeWindows()
		observe("memory_settings_"+tab+"_closed", nil)
		if tab == "appearance" && probeGC {
			p.stage("memory_settings_gc_probe")
			runtime.GC()
			runtime.GC()
			observe("memory_settings_after_gc", nil)
		}
	}
	p.main(func() { p.a.service.Close(); p.a.service = translate.NewServiceWithTransport(&performanceTransport{}) })
	p.waitWindow(func() *mygo.Window { p.a.openInput(""); return p.a.query.win })
	observe("memory_input_empty", func() bool { return p.a.query != nil && p.a.query.win.IsVisible() })
	p.drain()
	start := p.elapsed()
	p.main(func() {
		p.a.query.text = strings.Repeat("译", 3000)
		p.a.query.inputChanged()
		p.a.query.win.Invalidate()
	})
	p.result(start)
	observe("memory_input_long", func() bool { return p.a.query != nil && p.a.query.win.IsVisible() })
	p.closeWindows()
	observe("memory_input_closed", nil)
	if probeGC {
		p.stage("memory_gc_probe")
		runtime.GC()
		runtime.GC()
		observe("memory_after_gc", nil)
	}
}

func performanceModules() (map[string]uint32, error) {
	process := ^uintptr(0)
	handles := make([]uintptr, 1024)
	var needed uint32
	ok, _, err := perfPSAPI.NewProc("EnumProcessModules").Call(process, uintptr(unsafe.Pointer(&handles[0])), uintptr(len(handles))*unsafe.Sizeof(handles[0]), uintptr(unsafe.Pointer(&needed)))
	if ok == 0 || uintptr(needed) > uintptr(len(handles))*unsafe.Sizeof(handles[0]) {
		return nil, fmt.Errorf("enumerate modules: %v", err)
	}
	out := map[string]uint32{}
	for _, handle := range handles[:uintptr(needed)/unsafe.Sizeof(handles[0])] {
		var name [256]uint16
		var info struct {
			Base  uintptr
			Size  uint32
			Entry uintptr
		}
		length, _, _ := perfPSAPI.NewProc("GetModuleBaseNameW").Call(process, handle, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		ok, _, _ := perfPSAPI.NewProc("GetModuleInformation").Call(process, handle, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
		if length > 0 && ok != 0 {
			out[syscall.UTF16ToString(name[:])] = info.Size
		}
	}
	return out, nil
}

func (p *performanceRun) resourceCycles() {
	openClose := func() {
		var w *mygo.Window
		p.waitWindow(func() *mygo.Window {
			w = mygo.NewWindow(mygo.WindowOptions{Width: 460, Height: 600, Hidden: true, Frameless: true, Panel: true, SkipTaskbar: true, Content: ui.View(func(c *ui.Context) {
				p.a.theme(c)
				ui.Column(c).Fill().Background(c.Theme().Background).Padding(20).Children(func() { ui.Text(c, "Resource lifecycle · 资源释放") })
			})})
			observePerformanceWindow(w)
			w.ShowInactive()
			return w
		})
		p.main(w.Destroy)
	}
	p.stage("warmup")
	for i := 0; i < 10; i++ {
		openClose()
	}
	p.stage("warmed_idle")
	time.Sleep(16 * time.Second)
	p.diagnostics()
	blocks := 3
	if value := os.Getenv("SELGO_PERF_BLOCKS"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 20 {
			panic("invalid resource block count")
		}
		blocks = n
	}
	for block := 1; block <= blocks; block++ {
		p.stage(fmt.Sprintf("cycle_block_%d", block))
		for i := 0; i < 100; i++ {
			openClose()
		}
		p.stage(fmt.Sprintf("recovery_%d", block))
		time.Sleep(16 * time.Second)
		p.diagnostics()
	}
}

type performanceHandleEntry struct {
	Handle, HandleCount, PointerCount  uintptr
	Access, Type, Attributes, Reserved uint32
}

func performanceHandleTypes() (map[string]int, error) {
	nt := syscall.NewLazyDLL("ntdll.dll")
	buf := make([]byte, 1<<20)
	var needed uint32
	status, _, _ := nt.NewProc("NtQueryInformationProcess").Call(^uintptr(0), 51, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&needed)))
	if int32(status) < 0 {
		return nil, fmt.Errorf("handle snapshot status %#x", uint32(status))
	}
	count := *(*uintptr)(unsafe.Pointer(&buf[0]))
	entrySize := unsafe.Sizeof(performanceHandleEntry{})
	if count > uintptr((len(buf)-16))/entrySize {
		return nil, fmt.Errorf("invalid handle snapshot length")
	}
	counts := map[uint32]int{}
	names := map[uint32]string{}
	for i := uintptr(0); i < count; i++ {
		e := *(*performanceHandleEntry)(unsafe.Pointer(&buf[16+i*entrySize]))
		counts[e.Type]++
		if _, ok := names[e.Type]; ok {
			continue
		}
		typeInfo := make([]byte, 4096)
		status, _, _ := nt.NewProc("NtQueryObject").Call(e.Handle, 2, uintptr(unsafe.Pointer(&typeInfo[0])), uintptr(len(typeInfo)), uintptr(unsafe.Pointer(&needed)))
		if int32(status) < 0 {
			continue
		}
		length := *(*uint16)(unsafe.Pointer(&typeInfo[0]))
		address := *(*uintptr)(unsafe.Pointer(&typeInfo[8]))
		base := uintptr(unsafe.Pointer(&typeInfo[0]))
		if address < base || address+uintptr(length) > base+uintptr(len(typeInfo)) {
			continue
		}
		units := unsafe.Slice((*uint16)(unsafe.Pointer(&typeInfo[address-base])), int(length)/2)
		names[e.Type] = syscall.UTF16ToString(units)
	}
	result := map[string]int{}
	for typ, n := range counts {
		name := names[typ]
		if name == "" {
			name = fmt.Sprintf("type_%d", typ)
		}
		result[name] = n
	}
	return result, nil
}
