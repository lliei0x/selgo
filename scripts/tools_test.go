package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatGoUsesCurrentModule(t *testing.T) {
	mod, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile("../go.sum")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(mod), "\n")
	const module = "example.com/other/project"
	const source = "package example\n\nimport (\n\t\"example.com/other/project/dependency\"\n\t\"golang.org/x/net/http2\"\n\t\"errors\"\n)\n"
	t.Chdir(t.TempDir())
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	for _, dir := range []string{".artifacts", "internal/vendor", "build"} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ignored.go"), []byte("not Go source"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"go.mod":     "module " + module + "\n" + rest,
		"go.sum":     string(sum),
		"example.go": source,
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := formatGo([]string{"-check", "."}); err == nil || err.Error() != "Go files require formatting" {
		t.Fatalf("check before formatting = %v", err)
	}
	if data, err := os.ReadFile("example.go"); err != nil || string(data) != source {
		t.Fatalf("check changed the input: %v", err)
	}
	if err := formatGo([]string{"."}); err != nil {
		t.Fatal(err)
	}
	want := "package example\n\nimport (\n\t\"errors\"\n\n\t\"golang.org/x/net/http2\"\n\n\t\"example.com/other/project/dependency\"\n)\n"
	if data, err := os.ReadFile("example.go"); err != nil || string(data) != want {
		t.Fatalf("formatted input = %q, %v", data, err)
	}
	if err := formatGo([]string{"-check", "."}); err != nil {
		t.Fatal(err)
	}
}

func TestMergeBuildTagsPreservesOtherGoFlags(t *testing.T) {
	got, err := mergeBuildTags(`-trimpath '-ldflags=-X name=value with space' -tags=previous "-tags=perf,mygo_nowebview"`, "mygo_nowebview")
	const want = `-trimpath '-ldflags=-X name=value with space' -tags=perf,mygo_nowebview`
	if err != nil || got != want {
		t.Fatalf("mergeBuildTags = %q, %v; want %q", got, err, want)
	}
	for _, invalid := range []string{"-modfile=other.mod", "-tags", "'-tags=perf"} {
		if _, err := mergeBuildTags(invalid, "mygo_nowebview"); err == nil {
			t.Errorf("accepted invalid flags %q", invalid)
		}
	}
}

func TestPortableZipContainsOnlyExecutable(t *testing.T) {
	dir := t.TempDir()
	exe, destination := filepath.Join(dir, "selgo.exe"), filepath.Join(dir, "portable.zip")
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(exe, "new executable")
	write(destination, "old output")
	if err := portableZip(exe, destination); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.OpenReader(destination)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if len(archive.File) != 1 || archive.File[0].Name != "selgo.exe" {
		t.Fatal("portable archive does not contain exactly selgo.exe")
	}
	entry, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer entry.Close()
	content, err := io.ReadAll(entry)
	if err != nil || string(content) != "new executable" {
		t.Fatalf("archive payload = %q, %v", content, err)
	}
}

func TestPerformanceReportAndBudgetRejectMissingEvidence(t *testing.T) {
	dir := t.TempDir()
	result := filepath.Join(dir, "result.json")
	raw := perfRun{Mode: "suite", LogicalProcessors: 4, Events: []perfEvent{
		{Phase: "dictionary_cache", Name: "result_applied_ms", MS: 40},
		{Phase: "dictionary_cache", Name: "result_applied_ms", MS: 2},
	}, Samples: []perfSampleData{
		{Phase: "warmed_idle", PrivateWS: 20 << 20, WorkingSet: 100 << 20},
		{Phase: "warmed_idle", AtMS: 60000, CPU100NS: 12e6, PrivateWS: 24 << 20, WorkingSet: 110 << 20},
	}}
	if err := writeNewJSON(result, raw); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stderr.log"), []byte("PERF_PHASE warmed_idle\nmygo: frame 1 took 55.0 ms: build 10.0, layout 3.0, paint 4.0, present 5.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	report, err := summarizeRun(result)
	if err != nil {
		t.Fatal(err)
	}
	memory := report.Resources["warmed_idle"]
	if report.Timings["dictionary_cache, cache_hit_applied_ms"].P95 != 2 || memory.PrivateWS.P95 != 24 ||
		memory.WorkingSet.P95 != 110 || memory.CPUMachine == nil || *memory.CPUMachine != 0.5 || report.Frames["warmed_idle"].Over50 != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	problems := strings.Join(checkPerfBudgets([]runSummary{report}, true), "\n")
	for _, expected := range []string{"initial_idle has insufficient sampling", "missing or repeated contract result", "cold launch coverage", "lifecycle coverage"} {
		if !strings.Contains(problems, expected) {
			t.Errorf("missing failure %q in %q", expected, problems)
		}
	}
}

func TestPerformanceBudgetRequiresCompleteResultTimings(t *testing.T) {
	const key = "cycle_block_1, result_applied_ms"
	report := runSummary{Mode: "suite", Timings: map[string]distribution{
		"cycle_block_1, dispatch_to_responsive_ms": {N: 100},
	}}
	for _, count := range []int{1, 9, 10, 11} {
		report.Timings[key] = distribution{N: count, P95: 320}
		failures := strings.Join(checkPerfBudgets([]runSummary{report}, false), "\n")
		rejected := strings.Contains(failures, "cycle_block_1 deterministic result timing count")
		if rejected != (count != 10) {
			t.Errorf("%d result samples: rejected = %v, failures = %s", count, rejected, failures)
		}
	}
}

func TestPerformanceBudgetRequiresCompleteCacheTimings(t *testing.T) {
	const key = "dictionary_cache, cache_hit_applied_ms"
	report := runSummary{Mode: "suite", Timings: map[string]distribution{}}
	for _, metric := range []distribution{{N: 1, P95: 2}, {N: 20, P95: 5}, {N: 20, P95: 6}, {N: 21, P95: 2}} {
		report.Timings[key] = metric
		failures := strings.Join(checkPerfBudgets([]runSummary{report}, false), "\n")
		rejected := strings.Contains(failures, "cache hit timing")
		if rejected != (metric.N != 20 || metric.P95 > 5) {
			t.Errorf("%d cache hits at p95=%g: rejected = %v", metric.N, metric.P95, rejected)
		}
	}
}

func TestReleaseNotesExtractMatchingVersion(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("mygo.json", []byte(`{"name":"selgo","version":"0.1.1","out":"build"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("CHANGELOG.md", []byte("# 更新日志\n\n## [0.1.10]\n\nOther release\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := releaseVerify([]string{"-tag", "v0.1.1"}); err == nil || !strings.Contains(err.Error(), "missing release notes for v0.1.1") {
		t.Fatalf("releaseVerify with notes for another version = %v", err)
	}
	const heading = "## [0.1.1](https://github.com/lliei0x/selgo/releases/tag/v0.1.1)"
	if err := os.WriteFile("CHANGELOG.md", []byte("## [0.1.1](https://github.com/lliei0x/selgo/releases/tag/v0.1.0)\nWrong link\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := releaseVerify([]string{"-tag", "v0.1.1"}); err == nil || !strings.Contains(err.Error(), "must link to") {
		t.Fatalf("releaseVerify with wrong version link = %v", err)
	}
	if err := os.WriteFile("CHANGELOG.md", []byte(heading+"\n \r\n## [0.1.0]\nPrevious release\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := releaseDraft([]string{"-tag", "v0.1.1", "-packages", "packages"}); err == nil || !strings.Contains(err.Error(), "release notes for v0.1.1 in CHANGELOG.md are empty") {
		t.Fatalf("releaseDraft with empty notes = %v", err)
	}
	const changelog = "# 更新日志\r\n## [0.1.2]\r\nLater release\r\n" + heading + " - 2026-12-01\r\n\r\n### 修复\r\n\r\n- New release\r\n\r\n## [0.1.0]\r\nPrevious release"
	if err := os.WriteFile("CHANGELOG.md", []byte(changelog), 0600); err != nil {
		t.Fatal(err)
	}
	const want = "### 修复\n\n- New release\n"
	if got, err := releaseNotes("v0.1.1"); got != want || err != nil {
		t.Fatalf("releaseNotes = %q, %v; want %q", got, err, want)
	}
	if err := os.WriteFile("CHANGELOG.md", []byte(changelog+"\n"+heading+"\nDuplicate"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := releaseNotes("v0.1.1"); err == nil || !strings.Contains(err.Error(), "duplicate release notes for v0.1.1") {
		t.Fatalf("releaseNotes with duplicate version = %v", err)
	}
}

func TestCollectReleaseAssetsRejectsModifiedPackage(t *testing.T) {
	root := t.TempDir()
	const version = "0.1.0"
	var lastAsset string
	for _, platform := range []string{"windows/amd64", "darwin/arm64", "darwin/amd64"} {
		dir := filepath.Join(root, strings.ReplaceAll(platform, "/", "-"))
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		var manifest strings.Builder
		for _, name := range packageNames(version, platform) {
			lastAsset = filepath.Join(dir, name)
			if err := os.WriteFile(lastAsset, []byte(name), 0600); err != nil {
				t.Fatal(err)
			}
			digest, err := sha256File(lastAsset)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&manifest, "%x  %s\n", digest, name)
		}
		if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS.txt"), []byte(manifest.String()), 0600); err != nil {
			t.Fatal(err)
		}
	}
	assets, manifest, err := collectReleaseAssets(root, version)
	if err != nil || len(assets) != 4 || strings.Count(manifest, "\n") != 4 {
		t.Fatalf("collectReleaseAssets = %v, %q, %v", assets, manifest, err)
	}
	if err := os.WriteFile(lastAsset, []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := collectReleaseAssets(root, version); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("accepted modified package: %v", err)
	}
}
