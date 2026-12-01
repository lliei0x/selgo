package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func formatGo(args []string) error {
	flags := flag.NewFlagSet("fmt", flag.ContinueOnError)
	check := flags.Bool("check", false, "list files that need formatting without writing")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "usage: go run ./scripts fmt [-check] <file or directory>...")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return errors.New("fmt requires at least one file or directory")
	}

	module := exec.Command("go", "mod", "edit", "-json")
	module.Stderr = os.Stderr
	data, err := module.Output()
	if err != nil {
		return fmt.Errorf("read current go.mod: %w", err)
	}
	var config struct {
		Module struct{ Path string }
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return fmt.Errorf("decode current go.mod: %w", err)
	}
	if config.Module.Path == "" {
		return errors.New("current go.mod has no module path")
	}

	files, err := goSourceFiles(flags.Args())
	if err != nil {
		return err
	}
	mode := "-w"
	if *check {
		mode = "-l"
	}
	needsFormatting := false
	for batch := range slices.Chunk(files, 64) {
		options := []string{"tool", "goimports", "-format-only", "-local", config.Module.Path + "/", mode, "--"}
		command := exec.Command("go", append(options, batch...)...)
		command.Stderr = os.Stderr
		output, err := command.Output()
		fmt.Print(string(output))
		if err != nil {
			return fmt.Errorf("goimports: %w", err)
		}
		needsFormatting = needsFormatting || len(bytes.TrimSpace(output)) != 0
	}
	if *check && needsFormatting {
		return errors.New("Go files require formatting")
	}
	return nil
}

func goSourceFiles(targets []string) ([]string, error) {
	projectDir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	var files []string
	seen := map[string]bool{}
	for _, target := range targets {
		absolute, err := filepath.Abs(target)
		if err != nil {
			return nil, err
		}
		root, err := filepath.Rel(projectDir, absolute)
		if err != nil || root == ".." || strings.HasPrefix(root, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("formatting target is outside the current module: %s", target)
		}
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if path != root && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor" || path == "build" || path == "output") {
					return filepath.SkipDir
				}
				return nil
			}
			if entry.Type().IsRegular() && filepath.Ext(path) == ".go" && !seen[path] {
				seen[path] = true
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}
