package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
)

func main() {
	log.SetFlags(0)
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		log.Fatal(err)
	}
}

func run(args []string) error {
	const usage = "usage: go run ./scripts <build|fmt|perf-suite|perf-report|perf-check|perf-sample|release-verify|release-draft> [options]"
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "-h", "--help":
		fmt.Println(usage)
		return nil
	case "build":
		return build(args[1:])
	case "fmt":
		return formatGo(args[1:])
	case "perf-suite":
		return perfSuite(args[1:])
	case "perf-report":
		return perfReport(args[1:])
	case "perf-check":
		return perfCheck(args[1:])
	case "perf-sample":
		return perfSample(args[1:])
	case "release-verify":
		return releaseVerify(args[1:])
	case "release-draft":
		return releaseDraft(args[1:])
	default:
		return fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}
}

func execute(env []string, name string, args ...string) error {
	command := exec.Command(name, args...)
	command.Env = env
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, args[0], err)
	}
	return nil
}
