package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autotaker/agent-harness-backlog/internal/cli"
)

func TestReportErrorSuppressesCompletedDoctorResult(t *testing.T) {
	database := filepath.Join(t.TempDir(), "not-a-database.db")
	if err := os.WriteFile(database, []byte("not sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--db", database, "--json", "doctor"}
	var stdout, stderr bytes.Buffer
	err := runWithStderr(args, &stdout, &stderr)
	var exitErr *cli.ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 8 {
		t.Fatalf("doctor error = %v, want exit 8", err)
	}
	if stdout.Len() == 0 {
		t.Fatal("doctor did not write its completed result")
	}
	if stderr.Len() != 0 {
		t.Fatalf("CLI stderr = %q, want empty before wrapper reporting", stderr.String())
	}

	stderr.Reset()
	if code := reportError(args, err, &stderr); code != 8 {
		t.Fatalf("reported exit code = %d, want 8", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("wrapper stderr = %q, want empty for completed doctor result", stderr.String())
	}
}

func TestReportErrorPreservesOtherDiagnostics(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		err  error
		code int
		want string
	}{
		{
			name: "other exit error",
			args: []string{"doctor"},
			err:  &cli.ExitError{Code: 6, Err: errors.New("database failure")},
			code: 6,
			want: "backlog: database failure\n",
		},
		{
			name: "non-doctor exit eight",
			args: []string{"backup"},
			err:  &cli.ExitError{Code: 8, Err: errors.New("unexpected integrity failure")},
			code: 8,
			want: "backlog: unexpected integrity failure\n",
		},
		{
			name: "non-exit error",
			args: []string{"doctor"},
			err:  errors.New("fatal failure"),
			code: 1,
			want: "backlog: fatal failure\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stderr bytes.Buffer
			if code := reportError(test.args, test.err, &stderr); code != test.code {
				t.Fatalf("reported exit code = %d, want %d", code, test.code)
			}
			if stderr.String() != test.want {
				t.Fatalf("stderr = %q, want %q", stderr.String(), test.want)
			}
		})
	}
}

func TestReportErrorJSONUsesErrorContract(t *testing.T) {
	for _, formatArgs := range [][]string{
		{"--json"},
		{"--format", "json"},
		{"--format=json"},
	} {
		t.Run(strings.Join(formatArgs, "-"), func(t *testing.T) {
			database := filepath.Join(t.TempDir(), "backlog.db")
			args := append([]string{"--db", database, "--actor", "qa"}, formatArgs...)
			args = append(args, "evidence", "add", "BL-8", "--commit", "short")

			var stdout, stderr bytes.Buffer
			err := runWithStderr(args, &stdout, &stderr)
			if stdout.Len() != 0 || stderr.Len() != 0 {
				t.Fatalf("CLI before wrapper reporting wrote stdout=%q stderr=%q", stdout.String(), stderr.String())
			}

			if code := reportError(args, err, &stderr); code != 2 {
				t.Fatalf("reported exit code = %d, want 2", code)
			}
			if got, want := stderr.String(), `{"error":{"code":2,"message":"invalid input: commit must be a complete commit hash"}}`+"\n"; got != want {
				t.Fatalf("stderr = %q, want %q", got, want)
			}
			var envelope struct {
				Error struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal(stderr.Bytes(), &envelope); err != nil {
				t.Fatalf("stderr is not one JSON error object: %v; stderr=%q", err, stderr.String())
			}
			if got, want := envelope.Error.Code, 2; got != want {
				t.Fatalf("error code = %d, want %d", got, want)
			}
			if got, want := envelope.Error.Message, "invalid input: commit must be a complete commit hash"; got != want {
				t.Fatalf("error message = %q, want %q", got, want)
			}
		})
	}
}
