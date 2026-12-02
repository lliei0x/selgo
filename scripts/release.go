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

func validatedTag(tag string) (string, error) {
	project, err := readProjectConfig()
	if err != nil {
		return "", err
	}
	if tag != "v"+project.Version {
		return "", fmt.Errorf("release tag must match mygo.json (v%s)", project.Version)
	}
	return tag, nil
}

func releaseNotes(tag string) (string, error) {
	data, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		return "", fmt.Errorf("read release notes for %s: %w", tag, err)
	}
	want := "[" + strings.TrimPrefix(tag, "v") + "]"
	releaseLink := "(https://github.com/lliei0x/selgo/releases/tag/" + tag + ")"
	var notes strings.Builder
	found, inVersion := false, false
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if heading, ok := strings.CutPrefix(line, "## "); ok {
			version, _, _ := strings.Cut(strings.TrimSpace(heading), " - ")
			inVersion = version == want+releaseLink
			if strings.HasPrefix(version, want) && !inVersion {
				return "", fmt.Errorf("release notes for %s must link to %s in CHANGELOG.md", tag, releaseLink)
			}
			if inVersion && found {
				return "", fmt.Errorf("duplicate release notes for %s in CHANGELOG.md", tag)
			}
			found = found || inVersion
			continue
		}
		if inVersion {
			notes.WriteString(line)
			notes.WriteByte('\n')
		}
	}
	if !found {
		return "", fmt.Errorf("missing release notes for %s in CHANGELOG.md", tag)
	}
	body := strings.Trim(notes.String(), "\n")
	if strings.TrimSpace(body) == "" {
		return "", fmt.Errorf("release notes for %s in CHANGELOG.md are empty", tag)
	}
	return body + "\n", nil
}

func releaseVerify(args []string) error {
	flags := flag.NewFlagSet("release-verify", flag.ContinueOnError)
	tag := flags.String("tag", os.Getenv("SELGO_RELEASE_TAG"), "existing release tag")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("release-verify accepts only options")
	}
	if _, err := validatedTag(*tag); err != nil {
		return err
	}
	if _, err := releaseNotes(*tag); err != nil {
		return err
	}
	ref := "refs/tags/" + *tag
	if err := execute(nil, "git", "fetch", "--depth=1", "origin", ref+":"+ref); err != nil {
		return err
	}
	selected, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return err
	}
	tagged, err := exec.Command("git", "rev-parse", ref+"^{commit}").Output()
	if err != nil {
		return err
	}
	if !bytes.Equal(bytes.TrimSpace(selected), bytes.TrimSpace(tagged)) {
		return errors.New("release tag does not point to the selected commit")
	}
	if output := os.Getenv("GITHUB_OUTPUT"); output != "" {
		file, err := os.OpenFile(output, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(file, "tag="+*tag)
		return errors.Join(err, file.Close())
	}
	fmt.Println(*tag)
	return nil
}

func releaseDraft(args []string) error {
	flags := flag.NewFlagSet("release-draft", flag.ContinueOnError)
	tag := flags.String("tag", os.Getenv("SELGO_RELEASE_TAG"), "verified release tag")
	packages := flags.String("packages", "", "downloaded package directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *packages == "" || flags.NArg() != 0 {
		return errors.New("release-draft requires -tag and -packages")
	}
	if _, err := validatedTag(*tag); err != nil {
		return err
	}
	notes, err := releaseNotes(*tag)
	if err != nil {
		return err
	}
	assets, manifest, err := collectReleaseAssets(*packages, strings.TrimPrefix(*tag, "v"))
	if err != nil {
		return err
	}
	notesFile, err := os.CreateTemp("", "selgo-release-notes-*.md")
	if err != nil {
		return err
	}
	defer os.Remove(notesFile.Name())
	_, err = notesFile.WriteString(notes)
	if err := errors.Join(err, notesFile.Close()); err != nil {
		return err
	}
	summary := "SHA256SUMS.txt"
	file, err := os.OpenFile(summary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(summary)
	_, err = file.WriteString(manifest)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}

	var stderr bytes.Buffer
	view := exec.Command("gh", "release", "view", *tag, "--json", "isDraft")
	view.Stderr = &stderr
	state, err := view.Output()
	if err != nil {
		if !strings.Contains(strings.ToLower(stderr.String()), "release not found") {
			return fmt.Errorf("cannot verify release status: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
		if err := execute(nil, "gh", "release", "create", *tag, "--draft", "--prerelease", "--verify-tag",
			"--title", "selgo "+*tag+" · preview", "--notes-file", notesFile.Name()); err != nil {
			return err
		}
	} else {
		var current struct {
			Draft bool `json:"isDraft"`
		}
		if err := json.Unmarshal(state, &current); err != nil {
			return fmt.Errorf("invalid release status: %w", err)
		}
		if !current.Draft {
			return errors.New("refusing to modify a published release")
		}
		if err := execute(nil, "gh", "release", "edit", *tag, "--notes-file", notesFile.Name()); err != nil {
			return err
		}
	}
	upload := append([]string{"release", "upload", *tag}, assets...)
	upload = append(upload, summary, "--clobber")
	return execute(nil, "gh", upload...)
}

func collectReleaseAssets(root, version string) ([]string, string, error) {
	byName := map[string]string{}
	expected := append(packageNames(version, "windows/amd64"), packageNames(version, "darwin/arm64")...)
	expected = append(expected, packageNames(version, "darwin/amd64")...)
	manifests := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || entry.Name() != "SHA256SUMS.txt" {
			return err
		}
		manifests++
		data, err := readJSON(path)
		if err != nil {
			return err
		}
		if len(data) == 0 {
			return fmt.Errorf("empty checksum manifest %s", path)
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			sum, name, ok := strings.Cut(strings.TrimSpace(line), "  ")
			if !ok || !slices.Contains(expected, name) {
				return fmt.Errorf("invalid checksum entry in %s", path)
			}
			if _, exists := byName[name]; exists {
				return fmt.Errorf("duplicate release asset %q", name)
			}
			asset := filepath.Join(filepath.Dir(path), name)
			info, err := os.Lstat(asset)
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("release asset %s must be a regular file", asset)
			}
			actual, err := sha256File(asset)
			if err != nil {
				return err
			}
			if !strings.EqualFold(sum, fmt.Sprintf("%x", actual)) {
				return fmt.Errorf("checksum mismatch for %s", asset)
			}
			byName[name] = asset
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	if manifests != 3 || len(byName) != 4 {
		return nil, "", fmt.Errorf("expected three build manifests with four assets, got %d manifests and %d assets", manifests, len(byName))
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	slices.Sort(names)
	var assets []string
	var manifest strings.Builder
	for _, name := range names {
		path := byName[name]
		sum, err := sha256File(path)
		if err != nil {
			return nil, "", err
		}
		fmt.Fprintf(&manifest, "%x  %s\n", sum, name)
		assets = append(assets, path)
	}
	return assets, manifest.String(), nil
}
