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
	if err := run(os.Args[1:], os.Stdout); err != nil {
		var exitErr *cli.ExitError
		if errors.As(err, &exitErr) {
			fmt.Fprintf(os.Stderr, "backlog: %s\n", exitErr)
			os.Exit(exitErr.Code)
		}
		fmt.Fprintf(os.Stderr, "backlog: %s\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	return cli.RunWithVersion(args, stdout, os.Stderr, cli.VersionInfo{
		Version:   version,
		Commit:    commit,
		BuildTime: buildTime,
	})
}
