package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
)

func perfSuite(args []string) error {
	flags := flag.NewFlagSet("perf-suite", flag.ContinueOnError)
	out := flags.String("out", "", "new output directory")
	coldRuns := flags.Int("cold-runs", 20, "cold startup runs (1–100)")
	suiteRuns := flags.Int("suite-runs", 2, "lifecycle runs (1–10)")
	frames := flags.Bool("frames", false, "include frame diagnostics")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *out == "" || *coldRuns < 1 || *coldRuns > 100 || *suiteRuns < 1 || *suiteRuns > 10 {
		return errors.New("perf-suite requires -out and valid run counts")
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return errors.New("perf-suite requires an interactive Windows amd64 desktop")
	}
	output, err := filepath.Abs(*out)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(output), 0700); err != nil {
		return err
	}
	if err := os.Mkdir(output, 0700); err != nil {
		return fmt.Errorf("create new performance output: %w", err)
	}
	tempFlags, err := buildGoFlags("mygo_nowebview", "perf")
	if err != nil {
		return err
	}
	env := append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS="+tempFlags, "GOMAXPROCS=")
	buildDir := filepath.Join(output, "build")
	if err := execute(env, "go", "tool", "mygo", "build", "-platform", "windows/amd64", "-skip-installer", "-o", buildDir); err != nil {
		return err
	}
	env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=-tags=mygo_nowebview", "GOMAXPROCS=")
	runner := filepath.Join(output, "perfwin.exe")
	if err := execute(env, "go", "build", "-o", runner, "./scripts/perfwin"); err != nil {
		return err
	}
	executable := filepath.Join(buildDir, "windows-amd64", "selgo.exe")
	digest, err := sha256File(executable)
	if err != nil {
		return err
	}
	if err := writeNewJSON(filepath.Join(output, "binary.json"), map[string]string{
		"Algorithm": "SHA256", "Hash": fmt.Sprintf("%X", digest), "Path": executable,
	}); err != nil {
		return err
	}
	runs := []struct {
		mode  string
		count int
	}{{"cold", *coldRuns}, {"suite", *suiteRuns}}
	if *frames {
		runs = append(runs, struct {
			mode  string
			count int
		}{"frames", 1})
	}
	var dirs []string
	for _, run := range runs {
		directory := filepath.Join(output, run.mode)
		if err := execute(env, runner, "-exe", executable, "-mode", run.mode, "-runs", strconv.Itoa(run.count), "-out", directory); err != nil {
			return err
		}
		dirs = append(dirs, directory)
	}
	if err := generatePerfReport(dirs, filepath.Join(output, "summary.json")); err != nil {
		return err
	}
	benchmark, err := os.OpenFile(filepath.Join(output, "benchmarks.txt"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	command := exec.Command("go", "test", "./internal/app", "./internal/translate", "-run", "^$", "-bench",
		"Benchmark(View|InputCaretPaint|SettingsPaint|Provider|Route|SessionCache64|Validate3000)$", "-benchmem", "-count=6", "-benchtime=300ms")
	command.Env = append(env, "GOMAXPROCS=1")
	command.Stdout, command.Stderr = io.MultiWriter(os.Stdout, benchmark), os.Stderr
	if err := errors.Join(command.Run(), benchmark.Close()); err != nil {
		return fmt.Errorf("performance benchmarks: %w", err)
	}
	fmt.Println("Finished:", output)
	return nil
}

func writeNewJSON(path string, data any) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return errors.Join(encoder.Encode(data), file.Close())
}
