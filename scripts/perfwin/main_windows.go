package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"selgo/internal/config"
)

func main() {
	exe := flag.String("exe", "", "explicit perf build executable")
	mode := flag.String("mode", "cold", "cold, suite, frames, resources or memory (diagnostic only)")
	blocks := flag.Int("blocks", 3, "100-window blocks for resources mode (1-20)")
	gcProbe := flag.Bool("gc-probe", false, "memory diagnosis only: collect explicit GC reachability probes")
	runs := flag.Int("runs", 1, "number of fresh processes")
	out := flag.String("out", "build/performance", "new output directory")
	flag.Parse()
	if *exe == "" || *runs < 1 || *blocks < 1 || *blocks > 20 || *gcProbe && *mode != "memory" {
		panic("exe and positive runs required")
	}
	binary, err := filepath.Abs(*exe)
	must(err)
	output, err := filepath.Abs(*out)
	must(err)
	if _, err = os.Stat(output); !os.IsNotExist(err) {
		panic("output path must be new")
	}
	must(os.MkdirAll(output, 0700))
	must(os.MkdirAll("build", 0700))
	failed := false
	for i := 1; i <= *runs; i++ {
		dir := filepath.Join(output, fmt.Sprintf("run-%02d", i))
		must(os.Mkdir(dir, 0700))
		profile, err := os.MkdirTemp("build", "perf-profile-")
		must(err)
		profile, err = filepath.Abs(profile)
		must(err)
		if *mode != "cold" {
			store := config.Store{Path: filepath.Join(profile, "selgo", "config.json")}
			must(store.Save(config.Defaults(), 1))
		}
		stderr, err := os.Create(filepath.Join(dir, "stderr.log"))
		must(err)
		cmd := exec.Command(binary)

		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
		cmd.Stderr = stderr
		env := make([]string, 0, len(os.Environ())+6)
		for _, v := range os.Environ() {
			key, _, _ := strings.Cut(v, "=")
			if strings.EqualFold(key, "APPDATA") || strings.HasPrefix(key, "SELGO_PERF_") || key == "MYGO_FRAME_STATS" || key == "MYGO_AUTOMATION" {
				continue
			}
			env = append(env, v)
		}
		var tick int64
		syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceCounter").Call(uintptr(unsafe.Pointer(&tick)))
		cmd.Env = append(env, "APPDATA="+profile, "SELGO_PERF_MODE="+*mode, "SELGO_PERF_DIR="+dir, "SELGO_PERF_LAUNCH_QPC="+strconv.FormatInt(tick, 10))
		cmd.Env = append(cmd.Env, "SELGO_PERF_BLOCKS="+strconv.Itoa(*blocks))
		if *gcProbe {
			cmd.Env = append(cmd.Env, "SELGO_PERF_GC_PROBE=1")
		}
		if *mode == "frames" {
			cmd.Env = append(cmd.Env, "MYGO_FRAME_STATS=all")
		}
		must(cmd.Start())
		fmt.Printf("%s run %d pid=%d\n", *mode, i, cmd.Process.Pid)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err = <-done:
		case <-time.After(12 * time.Minute):
			_ = cmd.Process.Kill()
			<-done
			err = fmt.Errorf("performance child timeout")
		}
		stderr.Close()
		must(err)
		b, err := os.ReadFile(filepath.Join(dir, "result.json"))
		must(err)
		var result struct {
			Issues []string `json:"issues"`
		}
		must(json.Unmarshal(b, &result))
		if len(result.Issues) > 0 {
			fmt.Printf("issues: %v\n", result.Issues)
			failed = true
		}
	}
	fmt.Println("Reports:", output)
	if failed {
		os.Exit(1)
	}
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
