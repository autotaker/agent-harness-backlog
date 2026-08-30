package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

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
		if exitErr.Code == 8 && isDoctorInvocation(args) {
			return exitErr.Code
		}
		if isJSONInvocation(args) && !isHelpInvocation(args) {
			writeJSONError(stderr, exitErr.Code, exitErr.Error())
		} else {
			fmt.Fprintf(stderr, "backlog: %s\n", exitErr)
		}
		return exitErr.Code
	}
	if isJSONInvocation(args) && !isHelpInvocation(args) {
		writeJSONError(stderr, 1, err.Error())
	} else {
		fmt.Fprintf(stderr, "backlog: %s\n", err)
	}
	return 1
}

type jsonErrorEnvelope struct {
	Error jsonError `json:"error"`
}

// Use the existing CLI exit code; there is no separate semantic JSON code registry.
type jsonError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func writeJSONError(stderr io.Writer, code int, message string) {
	_ = json.NewEncoder(stderr).Encode(jsonErrorEnvelope{
		Error: jsonError{Code: code, Message: message},
	})
}

func isJSONInvocation(args []string) bool {
	for index, arg := range args {
		if arg == "--json" || arg == "--format=json" {
			return true
		}
		if arg == "--format" && index+1 < len(args) && args[index+1] == "json" {
			return true
		}
	}
	return false
}

func isHelpInvocation(args []string) bool {
	for _, arg := range args {
		if arg == "--help" || arg == "-h" {
			return true
		}
	}
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--db", "--actor", "--format":
			index++
		case "--json", "--no-color", "--quiet", "--verbose":
			continue
		default:
			if strings.HasPrefix(args[index], "--db=") || strings.HasPrefix(args[index], "--actor=") || strings.HasPrefix(args[index], "--format=") {
				continue
			}
			return args[index] == "help"
		}
	}
	return false
}

func isDoctorInvocation(args []string) bool {
	for _, arg := range args {
		if arg == "doctor" {
			return true
		}
	}
	return false
}
