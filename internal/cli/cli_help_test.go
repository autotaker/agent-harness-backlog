package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpAliasesProduceIdenticalRootText(t *testing.T) {
	var want string
	for _, args := range [][]string{{}, {"help"}, {"--help"}, {"-h"}} {
		stdout, stderr, err := runCLIForTest(args)
		if err != nil {
			t.Fatalf("Run(%v): %v", args, err)
		}
		if stderr != "" {
			t.Fatalf("Run(%v) stderr = %q", args, stderr)
		}
		if want == "" {
			want = stdout
		} else if stdout != want {
			t.Errorf("Run(%v) differs from root help", args)
		}
		if stdout == "" || stdout[len(stdout)-1] != '\n' {
			t.Errorf("Run(%v) did not end with a newline", args)
		}
	}
}

func TestHelpAliasesProduceIdenticalNestedText(t *testing.T) {
	for _, path := range []string{"epic", "epic create", "dependency list"} {
		canonical := append([]string{"help"}, splitHelpPath(path)...)
		longAlias := append(splitHelpPath(path), "--help")
		shortAlias := append(splitHelpPath(path), "-h")
		want, stderr, err := runCLIForTest(canonical)
		if err != nil {
			t.Fatalf("Run(%v): %v", canonical, err)
		}
		if stderr != "" {
			t.Fatalf("Run(%v) stderr = %q", canonical, stderr)
		}
		for _, args := range [][]string{longAlias, shortAlias} {
			got, gotStderr, gotErr := runCLIForTest(args)
			if gotErr != nil {
				t.Fatalf("Run(%v): %v", args, gotErr)
			}
			if got != want || gotStderr != "" {
				t.Errorf("Run(%v) does not match help %q", args, path)
			}
		}
	}
}

func TestHelpCommandCanDescribeItselfThroughItsAlias(t *testing.T) {
	want, stderr, err := runCLIForTest([]string{"help", "help"})
	if err != nil || stderr != "" {
		t.Fatalf("Run(help help): err=%v stderr=%q", err, stderr)
	}
	for _, args := range [][]string{{"help", "--help"}, {"help", "-h"}} {
		got, gotStderr, gotErr := runCLIForTest(args)
		if gotErr != nil || gotStderr != "" || got != want {
			t.Errorf("Run(%v) does not match help help: err=%v stderr=%q", args, gotErr, gotStderr)
		}
	}
}

func TestHelpIsDeterministicAndDoesNotUseDatabase(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	database := filepath.Join(root, "missing", "backlog.db")
	t.Setenv("BACKLOG_DB", database)

	for _, args := range [][]string{
		{"--db", database},
		{"--verbose"},
		{"help", "epic", "create"},
		{"epic", "create", "--help"},
		{"help", "epic", "missing"},
	} {
		first, firstStderr, firstErr := runCLIForTest(args)
		second, secondStderr, secondErr := runCLIForTest(args)
		if first != second || firstStderr != secondStderr || errorText(firstErr) != errorText(secondErr) {
			t.Errorf("Run(%v) is not deterministic", args)
		}
		if _, err := os.Stat(database); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Run(%v) touched database path: stat err = %v", args, err)
		}
		if _, err := os.Stat(filepath.Join(root, ".backlog")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Run(%v) created .backlog: stat err = %v", args, err)
		}
	}
}

func TestUnknownHelpTopicUsesStableExitError(t *testing.T) {
	stdout, stderr, err := runCLIForTest([]string{"help", "epic", "delete"})
	if stdout != "" || stderr != "" {
		t.Fatalf("unknown help wrote stdout=%q stderr=%q", stdout, stderr)
	}
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("error = %v, want ExitError", err)
	}
	if exitErr.Code != 2 {
		t.Fatalf("exit code = %d, want 2", exitErr.Code)
	}
	if got, want := err.Error(), `unknown help topic "epic delete"`; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func TestHelpRejectsOutputFormatsWithoutOpeningDatabase(t *testing.T) {
	root := t.TempDir()
	database := filepath.Join(root, "missing", "backlog.db")
	t.Setenv("BACKLOG_DB", database)
	for _, args := range [][]string{
		{"--json", "--help"},
		{"help", "epic", "--format", "table"},
		{"epic", "create", "--help", "--format", "json"},
	} {
		stdout, stderr, err := runCLIForTest(args)
		if stdout != "" || stderr != "" {
			t.Errorf("Run(%v) wrote stdout=%q stderr=%q", args, stdout, stderr)
		}
		var exitErr *ExitError
		if !errors.As(err, &exitErr) || exitErr.Code != 2 {
			t.Errorf("Run(%v) error = %v, want exit 2", args, err)
		}
		if _, statErr := os.Stat(database); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("Run(%v) touched database: %v", args, statErr)
		}
	}
}

func runCLIForTest(args []string) (string, string, error) {
	var stdout, stderr bytes.Buffer
	err := Run(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

func splitHelpPath(path string) []string {
	return strings.Fields(path)
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
