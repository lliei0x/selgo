package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

type projectConfig struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Out     string `json:"out"`
}

var (
	versionPattern    = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?$`)
	repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
)

func readProjectConfig() (projectConfig, error) {
	var project projectConfig
	data, err := os.ReadFile("mygo.json")
	if err != nil {
		return project, err
	}
	if err := json.Unmarshal(data, &project); err != nil {
		return project, fmt.Errorf("mygo.json: %w", err)
	}
	if project.Name != "selgo" || project.Out == "" || !versionPattern.MatchString(project.Version) {
		return project, errors.New("invalid name, output directory or version in mygo.json")
	}
	return project, nil
}

func build(args []string) error {
	flags := flag.NewFlagSet("build", flag.ContinueOnError)
	platform := flags.String("platform", runtime.GOOS+"/"+runtime.GOARCH, "windows/amd64, darwin/arm64 or darwin/amd64")
	out := flags.String("out", "", "new output directory (default from mygo.json)")
	repository := flags.String("repository", os.Getenv("GITHUB_REPOSITORY"), "source repository in owner/name form")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("build accepts only options")
	}
	switch *platform {
	case "windows/amd64":
	case "darwin/arm64", "darwin/amd64":
		if runtime.GOOS != "darwin" {
			return errors.New("DMG packaging requires macOS")
		}
	default:
		return fmt.Errorf("unsupported packaging target %q", *platform)
	}
	project, err := readProjectConfig()
	if err != nil {
		return err
	}
	if *repository != "" && !repositoryPattern.MatchString(*repository) {
		return errors.New("repository must be owner/name")
	}
	if *out != "" {
		if _, err := os.Lstat(*out); !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return err
			}
			return errors.New("output directory must be new")
		}
	}
	goFlags, err := buildGoFlags("mygo_nowebview")
	if err != nil {
		return err
	}
	ldflags := ""
	if *repository != "" {
		ldflags = "-X selgo/internal/app.repository=https://github.com/" + *repository
	}
	env := append(os.Environ(), "GOFLAGS="+goFlags, "MYGO_LDFLAGS="+ldflags, "CGO_ENABLED=0")
	buildArgs := []string{"tool", "mygo", "build", "-platform", *platform}
	if *out != "" {
		buildArgs = append(buildArgs, "-o", *out)
	}
	if err := execute(env, "go", buildArgs...); err != nil {
		return err
	}
	directory := filepath.Join(*out, strings.ReplaceAll(*platform, "/", "-"))
	if *out == "" {
		directory = filepath.Join(project.Out, strings.ReplaceAll(*platform, "/", "-"))
	}
	packages := packageNames(project.Version, *platform)
	if *platform == "windows/amd64" {
		executable := filepath.Join(directory, project.Name+".exe")
		if _, err := os.Stat(filepath.Join(directory, packages[1])); err != nil {
			return fmt.Errorf("Windows installer: %w", err)
		}
		if err := portableZip(executable, filepath.Join(directory, packages[0])); err != nil {
			return err
		}
	}
	slices.Sort(packages)
	var manifest strings.Builder
	for _, name := range packages {
		sum, err := sha256File(filepath.Join(directory, name))
		if err != nil {
			return err
		}
		fmt.Fprintf(&manifest, "%x  %s\n", sum, name)
	}
	return os.WriteFile(filepath.Join(directory, "SHA256SUMS.txt"), []byte(manifest.String()), 0600)
}

func packageNames(version, platform string) []string {
	if platform == "windows/amd64" {
		return []string{"selgo-" + version + "-windows-amd64-portable.zip", "selgo-setup-" + version + "-amd64.exe"}
	}
	_, arch, _ := strings.Cut(platform, "/")
	return []string{"selgo-" + version + "-" + arch + ".dmg"}
}

func sha256File(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return nil, err
	}
	return digest.Sum(nil), nil
}

func portableZip(executable, destination string) error {
	source, err := os.Open(executable)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.CreateTemp(filepath.Dir(destination), ".portable-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(target.Name())
	archive := zip.NewWriter(target)
	entry, err := archive.Create(filepath.Base(executable))
	if err == nil {
		_, err = io.Copy(entry, source)
	}
	if err := errors.Join(err, archive.Close(), target.Close()); err != nil {
		return err
	}
	return os.Rename(target.Name(), destination)
}

func buildGoFlags(required ...string) (string, error) {
	raw, err := exec.Command("go", "env", "GOFLAGS").Output()
	if err != nil {
		return "", fmt.Errorf("read GOFLAGS: %w", err)
	}
	return mergeBuildTags(string(bytes.TrimSpace(raw)), required...)
}

func mergeBuildTags(raw string, required ...string) (string, error) {
	var flags, tags []string
	for raw = strings.TrimSpace(raw); raw != ""; raw = strings.TrimSpace(raw) {
		end := strings.IndexAny(raw, " \t\r\n")
		if raw[0] == '\'' || raw[0] == '"' {
			end = strings.IndexByte(raw[1:], raw[0])
			if end < 0 {
				return "", errors.New("unclosed quote in GOFLAGS")
			}
			end += 2
		}
		if end < 0 {
			end = len(raw)
		}
		token := raw[:end]
		raw = raw[end:]
		value := token
		if token[0] == '\'' || token[0] == '"' {
			value = token[1 : len(token)-1]
		}
		name, argument, hasValue := strings.Cut(strings.TrimLeft(value, "-"), "=")
		switch name {
		case "modfile":
			return "", errors.New("packaging uses the repository go.mod")
		case "tags":
			if !hasValue {
				return "", errors.New("GOFLAGS tags require an equals sign and value")
			}
			tags = strings.FieldsFunc(argument, func(r rune) bool {
				return r == ',' || r == '\'' || r == ' ' || r == '\t'
			})
		default:
			flags = append(flags, token)
		}
	}
	tags = append(tags, required...)
	var unique []string
	for _, tag := range tags {
		if !slices.Contains(unique, tag) {
			unique = append(unique, tag)
		}
	}
	return strings.Join(append(flags, "-tags="+strings.Join(unique, ",")), " "), nil
}
