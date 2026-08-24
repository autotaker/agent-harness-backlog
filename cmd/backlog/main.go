package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/autotaker/agent-harness-backlog/internal/cli"
)

var (
	version   = "dev"
	commit    = "unknown"
	buildTime = "unknown"
)

func main() {
	args := os.Args[1:]
	if err := run(args, os.Stdout); err != nil {
		os.Exit(reportError(args, err, os.Stderr))
	}
}

func run(args []string, stdout io.Writer) error {
	return runWithStderr(args, stdout, os.Stderr)
}

func runWithStderr(args []string, stdout, stderr io.Writer) error {
	return cli.RunWithVersion(args, stdout, stderr, cli.VersionInfo{
		Version:   version,
		Commit:    commit,
		BuildTime: buildTime,
	})
}

func reportError(args []string, err error, stderr io.Writer) int {
	var exitErr *cli.ExitError
	if errors.As(err, &exitErr) {
		if !(exitErr.Code == 8 && isDoctorInvocation(args)) {
			fmt.Fprintf(stderr, "backlog: %s\n", exitErr)
		}
		return exitErr.Code
	}
	fmt.Fprintf(stderr, "backlog: %s\n", err)
	return 1
}

func isDoctorInvocation(args []string) bool {
	for _, arg := range args {
		if arg == "doctor" {
			return true
		}
	}
	return false
}
