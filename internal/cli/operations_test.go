package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupAndDoctorCLIContracts(t *testing.T) {
	root := t.TempDir()
	database := filepath.Join(root, "source.db")
	if stdout, stderr, err := runCLIForTest([]string{"--db", database, "init"}); err != nil || stderr != "" || stdout == "" {
		t.Fatalf("init = stdout %q stderr %q err %v", stdout, stderr, err)
	}

	backupPath := filepath.Join(root, "backup.db")
	stdout, stderr, err := runCLIForTest([]string{"--db", database, "backup", "--output", backupPath})
	if err != nil || stderr != "" {
		t.Fatalf("backup table = stdout %q stderr %q err %v", stdout, stderr, err)
	}
	if stdout[:len("DB\tOUTPUT\tBYTES\n")] != "DB\tOUTPUT\tBYTES\n" {
		t.Fatalf("backup table header = %q", stdout)
	}

	jsonBackup, stderr, err := runCLIForTest([]string{"--db", database, "backup", "--output", filepath.Join(root, "backup-json.db"), "--json"})
	if err != nil || stderr != "" {
		t.Fatalf("backup json = stdout %q stderr %q err %v", jsonBackup, stderr, err)
	}
	var backup map[string]any
	if err := json.Unmarshal([]byte(jsonBackup), &backup); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"db", "output", "bytes"} {
		if _, ok := backup[key]; !ok {
			t.Fatalf("backup JSON missing %q: %s", key, jsonBackup)
		}
	}

	doctor, stderr, err := runCLIForTest([]string{"--db", database, "doctor"})
	if err != nil || stderr != "" {
		t.Fatalf("doctor table = stdout %q stderr %q err %v", doctor, stderr, err)
	}
	if want := "CHECK\tSTATUS\tISSUES\tUNKNOWN\n"; len(doctor) < len(want) || doctor[:len(want)] != want {
		t.Fatalf("doctor table header = %q", doctor)
	}

	doctorJSON, stderr, err := runCLIForTest([]string{"--db", database, "doctor", "--json"})
	if err != nil || stderr != "" {
		t.Fatalf("doctor json = stdout %q stderr %q err %v", doctorJSON, stderr, err)
	}
	var report struct {
		Schema int    `json:"schema"`
		DB     string `json:"db"`
		Status string `json:"status"`
		Checks []struct {
			ID string `json:"id"`
		} `json:"checks"`
	}
	if err := json.Unmarshal([]byte(doctorJSON), &report); err != nil {
		t.Fatal(err)
	}
	if report.Schema != 1 || report.DB != database || report.Status != "pass" || len(report.Checks) != 10 {
		t.Fatalf("doctor JSON = %#v", report)
	}
}

func TestBackupAndDoctorExitCodesAndMissingInput(t *testing.T) {
	root := t.TempDir()
	database := filepath.Join(root, "source.db")
	missing := filepath.Join(root, "missing.db")
	stdout, stderr, err := runCLIForTest([]string{"--db", missing, "doctor"})
	assertExitCode(t, err, 3)
	if stdout != "" || stderr != "" {
		t.Fatalf("missing doctor output = stdout %q stderr %q", stdout, stderr)
	}
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing doctor created input: %v", err)
	}

	if _, _, err := runCLIForTest([]string{"--db", database, "init"}); err != nil {
		t.Fatal(err)
	}
	_, _, err = runCLIForTest([]string{"--db", database, "backup", "--output", database})
	assertExitCode(t, err, 2)

	existing := filepath.Join(root, "existing.db")
	if err := os.WriteFile(existing, []byte("sentinel"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = runCLIForTest([]string{"--db", database, "backup", "--output", existing})
	assertExitCode(t, err, 5)
	if content, err := os.ReadFile(existing); err != nil || string(content) != "sentinel" {
		t.Fatalf("existing destination = %q, err %v", content, err)
	}

	_, _, err = runCLIForTest([]string{"--db", database, "backup", "--output", filepath.Join(root, "missing", "out.db")})
	assertExitCode(t, err, 6)
	if _, err := os.Stat(filepath.Join(root, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing output parent changed: %v", err)
	}

	_, _, err = runCLIForTest([]string{"--db", database, "backup"})
	assertExitCode(t, err, 2)
	_, _, err = runCLIForTest([]string{"--db", database, "backup", "--output", "-"})
	assertExitCode(t, err, 2)
}

func assertExitCode(t *testing.T, err error, want int) {
	t.Helper()
	var exitErr *ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != want {
		t.Fatalf("error = %v, want exit %d", err, want)
	}
}
