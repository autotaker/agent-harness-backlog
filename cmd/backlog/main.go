package main

import (
	"encoding/json"
	"errors"
	"flag"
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

type buildInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"build_time"`
}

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
	if len(args) == 0 {
		writeUsage(stdout)
		return nil
	}

	switch args[0] {
	case "version":
		return runVersion(args[1:], stdout)
	case "init":
		return cli.Run(args, stdout, os.Stderr)
	default:
		return cli.Run(args, stdout, os.Stderr)
	}
}

func runVersion(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("version", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	jsonOutput := flags.Bool("json", false, "output build information as JSON")

	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("version accepts no positional arguments")
	}

	info := buildInfo{
		Version:   version,
		Commit:    commit,
		BuildTime: buildTime,
	}
	if *jsonOutput {
		return json.NewEncoder(stdout).Encode(info)
	}

	_, err := fmt.Fprintln(stdout, info.Version)
	return err
}

const usage = `Usage:
  backlog version [--json]
  backlog init
`

func writeUsage(stdout io.Writer) {
	_, _ = io.WriteString(stdout, usage)
}
