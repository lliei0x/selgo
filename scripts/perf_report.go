package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type perfEvent struct {
	AtMS   float64 `json:"at_ms"`
	Phase  string  `json:"phase"`
	Name   string  `json:"name"`
	MS     float64 `json:"ms,omitempty"`
	Detail string  `json:"detail,omitempty"`
}

type perfSampleData struct {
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

type perfRun struct {
	Mode              string           `json:"mode"`
	GCProbe           bool             `json:"gc_probe"`
	Issues            []string         `json:"issues"`
	Events            []perfEvent      `json:"events"`
	Samples           []perfSampleData `json:"samples"`
	LogicalProcessors int              `json:"logical_processors"`
}

type distribution struct {
	N    int     `json:"n"`
	Mean float64 `json:"mean"`
	P50  float64 `json:"p50"`
	P95  float64 `json:"p95"`
	Max  float64 `json:"max"`
}

func summarize(values []float64) distribution {
	if len(values) == 0 {
		return distribution{}
	}
	slices.Sort(values)
	var sum float64
	for _, value := range values {
		sum += value
	}
	return distribution{
		N: len(values), Mean: sum / float64(len(values)), Max: values[len(values)-1],
		P50: values[int(math.Ceil(float64(len(values))*0.50))-1],
		P95: values[int(math.Ceil(float64(len(values))*0.95))-1],
	}
}

type perfResources struct {
	Duration      float64        `json:"duration_seconds"`
	Samples       int            `json:"samples"`
	CPUSingle     *float64       `json:"cpu_single_core_percent"`
	CPUMachine    *float64       `json:"cpu_machine_percent"`
	PrivateWS     distribution   `json:"private_ws_mib"`
	PrivateBytes  distribution   `json:"private_bytes_mib"`
	WorkingSet    distribution   `json:"working_set_mib"`
	Handles       distribution   `json:"handles"`
	GDI           distribution   `json:"gdi"`
	USER          distribution   `json:"user"`
	Goroutines    distribution   `json:"goroutines"`
	HeapAlloc     distribution   `json:"heap_alloc_mib"`
	HeapInuse     distribution   `json:"heap_inuse_mib"`
	HeapIdle      distribution   `json:"heap_idle_mib"`
	HeapReleased  distribution   `json:"heap_released_mib"`
	StackInuse    distribution   `json:"stack_inuse_mib"`
	GCCycles      uint32         `json:"gc_cycles"`
	GCPauseMillis float64        `json:"gc_pause_ms"`
	Last          perfSampleData `json:"last"`
}

type perfFrames struct {
	Total   distribution `json:"total_ms"`
	Build   distribution `json:"build_ms"`
	Layout  distribution `json:"layout_ms"`
	Paint   distribution `json:"paint_ms"`
	Present distribution `json:"present_ms"`
	Over16  int          `json:"over_16_67_ms"`
	Over50  int          `json:"over_50_ms"`
}

type runSummary struct {
	Source    string                   `json:"source"`
	Mode      string                   `json:"mode"`
	GCProbe   bool                     `json:"gc_probe"`
	Issues    []string                 `json:"issues"`
	Timings   map[string]distribution  `json:"timings"`
	Resources map[string]perfResources `json:"resources"`
	Frames    map[string]perfFrames    `json:"frames"`
	Contracts []perfEvent              `json:"contracts"`
}

func perfReport(args []string) error {
	flags := flag.NewFlagSet("perf-report", flag.ContinueOnError)
	out := flags.String("out", "", "new summary JSON file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *out == "" || flags.NArg() == 0 {
		return errors.New("perf-report requires -out and at least one result directory")
	}
	return generatePerfReport(flags.Args(), *out)
}

func generatePerfReport(dirs []string, out string) error {
	var reports []runSummary
	for _, directory := range dirs {
		root, err := filepath.Abs(directory)
		if err != nil {
			return err
		}
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.Type().IsRegular() || entry.Name() != "result.json" {
				return nil
			}
			report, err := summarizeRun(path)
			if err != nil {
				return fmt.Errorf("summarize %s: %w", path, err)
			}
			reports = append(reports, report)
			return nil
		})
		if err != nil {
			return err
		}
	}
	if len(reports) == 0 {
		return errors.New("no result.json files found")
	}
	return writeNewJSON(out, reports)
}

func readJSON(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	return bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))), err
}

func summarizeRun(path string) (runSummary, error) {
	result := runSummary{Source: path, Timings: map[string]distribution{}, Resources: map[string]perfResources{},
		Issues: []string{}, Contracts: []perfEvent{}}
	data, err := readJSON(path)
	if err != nil {
		return result, err
	}
	var run perfRun
	if err := json.Unmarshal(data, &run); err != nil {
		return result, err
	}
	if run.Mode == "" || run.LogicalProcessors <= 0 {
		return result, errors.New("result must include a mode and positive logical processor count")
	}
	result.Mode, result.GCProbe = run.Mode, run.GCProbe
	for _, issue := range run.Issues {
		if issue != "" {
			result.Issues = append(result.Issues, issue)
		}
	}
	timings := map[string][]float64{}
	for _, event := range run.Events {
		if strings.HasSuffix(event.Name, "_ms") {
			key := event.Phase + ", " + event.Name
			timings[key] = append(timings[key], event.MS)
		}
		switch event.Name {
		case "http_requests", "cache_http_requests", "audio_played":
			result.Contracts = append(result.Contracts, event)
		}
	}
	if missesAndHits := timings["dictionary_cache, result_applied_ms"]; len(missesAndHits) > 1 {
		timings["dictionary_cache, cache_hit_applied_ms"] = slices.Clone(missesAndHits[1:])
	}
	for key, values := range timings {
		result.Timings[key] = summarize(values)
	}
	samples := map[string][]perfSampleData{}
	for _, sample := range run.Samples {
		samples[sample.Phase] = append(samples[sample.Phase], sample)
	}
	for phase, entries := range samples {
		result.Resources[phase] = summarizeResources(entries, run.LogicalProcessors)
	}
	result.Frames, err = summarizeFrames(filepath.Join(filepath.Dir(path), "stderr.log"))
	return result, err
}

func summarizeResources(samples []perfSampleData, processors int) perfResources {
	slices.SortFunc(samples, func(a, b perfSampleData) int { return cmp.Compare(a.AtMS, b.AtMS) })
	first, last := samples[0], samples[len(samples)-1]
	const mib = 1 << 20
	stat := func(field func(perfSampleData) float64) distribution {
		values := make([]float64, 0, len(samples))
		for _, sample := range samples {
			values = append(values, field(sample))
		}
		return summarize(values)
	}
	result := perfResources{
		Duration: (last.AtMS - first.AtMS) / 1000, Samples: len(samples), Last: last,
		PrivateWS:    stat(func(s perfSampleData) float64 { return float64(s.PrivateWS) / mib }),
		PrivateBytes: stat(func(s perfSampleData) float64 { return float64(s.PrivateBytes) / mib }),
		WorkingSet:   stat(func(s perfSampleData) float64 { return float64(s.WorkingSet) / mib }),
		Handles:      stat(func(s perfSampleData) float64 { return float64(s.Handles) }),
		GDI:          stat(func(s perfSampleData) float64 { return float64(s.GDI) }),
		USER:         stat(func(s perfSampleData) float64 { return float64(s.USER) }),
		Goroutines:   stat(func(s perfSampleData) float64 { return float64(s.Goroutines) }),
		HeapAlloc:    stat(func(s perfSampleData) float64 { return float64(s.HeapAlloc) / mib }),
		HeapInuse:    stat(func(s perfSampleData) float64 { return float64(s.HeapInuse) / mib }),
		HeapIdle:     stat(func(s perfSampleData) float64 { return float64(s.HeapIdle) / mib }),
		HeapReleased: stat(func(s perfSampleData) float64 { return float64(s.HeapReleased) / mib }),
		StackInuse:   stat(func(s perfSampleData) float64 { return float64(s.StackInuse) / mib }),
		GCCycles:     last.GC - first.GC, GCPauseMillis: (float64(last.PauseNS) - float64(first.PauseNS)) / 1e6,
	}
	if result.Duration > 0 && last.CPU100NS >= first.CPU100NS {
		cpu := float64(last.CPU100NS-first.CPU100NS) / 1e7 / result.Duration * 100
		machine := cpu / float64(processors)
		result.CPUSingle, result.CPUMachine = &cpu, &machine
	}
	return result
}

var framePattern = regexp.MustCompile(`mygo: frame \d+ took ([\d.]+) ms: build ([\d.]+).*?, layout ([\d.]+), paint ([\d.]+), present ([\d.]+)`)

func summarizeFrames(path string) (map[string]perfFrames, error) {
	result := map[string]perfFrames{}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	values := map[string][5][]float64{}
	phase := "startup"
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if name, ok := strings.CutPrefix(line, "PERF_PHASE "); ok {
			phase = name
			continue
		}
		match := framePattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		counters := values[phase]
		for i, field := range match[1:] {
			value, err := strconv.ParseFloat(field, 64)
			if err != nil {
				return nil, err
			}
			counters[i] = append(counters[i], value)
		}
		values[phase] = counters
	}
	for phase, frames := range values {
		stats := perfFrames{Total: summarize(frames[0]), Build: summarize(frames[1]), Layout: summarize(frames[2]),
			Paint: summarize(frames[3]), Present: summarize(frames[4])}
		for _, duration := range frames[0] {
			if duration > 16.67 {
				stats.Over16++
			}
			if duration > 50 {
				stats.Over50++
			}
		}
		result[phase] = stats
	}
	return result, scanner.Err()
}
