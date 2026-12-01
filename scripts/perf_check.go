package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"slices"
	"strings"
)

func perfCheck(args []string) error {
	flags := flag.NewFlagSet("perf-check", flag.ContinueOnError)
	summary := flags.String("summary", "", "summary JSON file")
	lowMemory := flags.Bool("low-memory", false, "apply 25/30 MiB private working set limits")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *summary == "" || flags.NArg() != 0 {
		return errors.New("perf-check requires -summary")
	}
	data, err := readJSON(*summary)
	if err != nil {
		return err
	}
	var reports []runSummary
	if err := json.Unmarshal(data, &reports); err != nil {
		return err
	}
	failures := checkPerfBudgets(reports, *lowMemory)
	if len(failures) != 0 {
		return errors.New("FAIL: " + strings.Join(failures, "\nFAIL: "))
	}
	fmt.Println("PASS: absolute Windows performance budgets. Review relative changes and CPU benchmarks separately.")
	return nil
}

func checkPerfBudgets(reports []runSummary, lowMemory bool) []string {
	var failures []string
	var cold []float64
	suites := 0
	for _, report := range reports {
		fail := func(message string, args ...any) {
			failures = append(failures, report.Source+": "+fmt.Sprintf(message, args...))
		}
		for _, issue := range report.Issues {
			if issue != "" {
				fail("run has issues")
				break
			}
		}
		if report.Mode == "cold" {
			launch := report.Timings["startup, launch_to_responsive_ms"]
			if launch.N == 0 {
				fail("missing cold launch timing")
			} else {
				cold = append(cold, launch.P50)
			}
		}
		if report.Mode != "suite" {
			continue
		}
		suites++
		for _, phase := range []string{"initial_idle", "warmed_idle", "final_idle", "visible_long_idle"} {
			metrics := report.Resources[phase]
			if metrics.Duration < 59.5 || metrics.CPUMachine == nil || metrics.PrivateWS.N == 0 {
				fail("%s has insufficient sampling (requires at least 59.5s and CPU/memory samples)", phase)
				continue
			}
			if metrics.PrivateWS.Max > 80 {
				fail("%s private working set >80 MiB", phase)
			}
			if *metrics.CPUMachine > 0.5 {
				fail("%s mean CPU >0.5%%", phase)
			}
			limit := 25.0
			if phase == "visible_long_idle" {
				limit = 30
			}
			if lowMemory && metrics.PrivateWS.P95 > limit {
				fail("%s private working set p95 >%g MiB", phase, limit)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(report.Timings)) {
			if strings.HasSuffix(name, "dispatch_to_responsive_ms") && report.Timings[name].P95 > 150 {
				fail("%s p95 >150 ms", name)
			}
		}
		for _, phase := range []string{"cycle_block_1", "cycle_block_2", "cycle_block_3"} {
			if report.Timings[phase+", dispatch_to_responsive_ms"].N != 100 {
				fail("%s incomplete", phase)
			}
			metric := report.Timings[phase+", result_applied_ms"]
			if metric.N != 10 {
				fail("%s deterministic result timing count is %d, want 10", phase, metric.N)
			} else if metric.P95 > 350 {
				fail("%s deterministic result timing p95 >350 ms", phase)
			}
		}
		cache := report.Timings["dictionary_cache, cache_hit_applied_ms"]
		if cache.N != 20 {
			fail("cache hit timing count is %d, want 20", cache.N)
		} else if cache.P95 > 5 {
			fail("cache hit timing p95 >5 ms")
		}
		before, after := report.Resources["warmed_idle"], report.Resources["final_idle"]
		for _, budget := range []struct {
			name          string
			before, after distribution
			limit         float64
		}{
			{"private_ws_mib", before.PrivateWS, after.PrivateWS, 10},
			{"private_bytes_mib", before.PrivateBytes, after.PrivateBytes, 10},
			{"handles", before.Handles, after.Handles, 20},
			{"gdi", before.GDI, after.GDI, 5},
			{"user", before.USER, after.USER, 5},
			{"goroutines", before.Goroutines, after.Goroutines, 2},
		} {
			if budget.before.N == 0 || budget.after.N == 0 {
				fail("missing retained %s samples", budget.name)
			} else if delta := budget.after.P50 - budget.before.P50; delta > budget.limit {
				fail("retained %s grew by %g (budget %g)", budget.name, delta, budget.limit)
			}
		}
		counts := map[string]int{}
		for _, contract := range report.Contracts {
			counts[contract.Name]++
			switch contract.Name {
			case "http_requests":
				if contract.MS != 1 {
					fail("100 rapid edits did not produce exactly one request")
				}
			case "cache_http_requests":
				if contract.MS != 0 {
					fail("cache hits sent HTTP requests")
				}
			case "audio_played":
				if contract.Detail != "true" {
					fail("audio playback did not advance")
				}
			}
		}
		for _, name := range []string{"http_requests", "cache_http_requests", "audio_played"} {
			if counts[name] != 1 {
				fail("missing or repeated contract result %s", name)
			}
		}
	}
	if len(cold) < 20 {
		failures = append(failures, "cold launch coverage: require >=20 runs")
	}
	if summarize(cold).P95 > 1000 {
		failures = append(failures, "cold launch p95 exceeds 1000 ms")
	}
	if suites < 2 {
		failures = append(failures, "lifecycle coverage: require >=2 runs")
	}
	return failures
}
