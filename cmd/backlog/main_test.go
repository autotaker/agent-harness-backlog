package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/autotaker/agent-harness-backlog/internal/cli"
)

func TestReportErrorSuppressesCompletedDoctorResult(t *testing.T) {
	database := filepath.Join(t.TempDir(), "not-a-database.db")
	if err := os.WriteFile(database, []byte("not sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--db", database, "doctor"}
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
