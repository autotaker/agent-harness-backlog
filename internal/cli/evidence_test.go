package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidenceCLIWarningOutputAndGitFreeList(t *testing.T) {
	root := newCLIGitRepository(t)
	t.Chdir(root)
	database := filepath.Join(root, ".backlog", "backlog.db")
	if stdout, stderr, err := runCLIForTest([]string{"--db", database, "init"}); err != nil || stdout == "" || stderr != "" {
		t.Fatalf("init = stdout %q stderr %q err %v", stdout, stderr, err)
	}
	if _, _, err := runCLIForTest([]string{"--db", database, "epic", "create", "--title", "Evidence"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCLIForTest([]string{"--db", database, "create", "--epic", "EP-1", "--title", "tracked", "--assignee", "worker", "--actor", "worker"}); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, err := runCLIForTest([]string{"--db", database, "start", "BL-1", "--actor", "worker", "--json"})
	if err != nil || stderr != "" {
		t.Fatalf("start = stdout %q stderr %q err %v", stdout, stderr, err)
	}
	var startMutation struct {
		Events []struct {
			EventType      string          `json:"event_type"`
			PayloadVersion int             `json:"payload_version"`
			Payload        json.RawMessage `json:"payload"`
		} `json:"events"`
	}
	if err := json.Unmarshal([]byte(stdout), &startMutation); err != nil {
		t.Fatal(err)
	}
	if len(startMutation.Events) != 1 || startMutation.Events[0].EventType != "status_changed" || startMutation.Events[0].PayloadVersion != 2 {
		t.Fatalf("start mutation = %#v, want one status_changed v2", startMutation)
	}
	var startPayload map[string]any
	if err := json.Unmarshal(startMutation.Events[0].Payload, &startPayload); err != nil {
		t.Fatal(err)
	}
	if _, ok := startPayload["start_head"]; !ok {
		t.Fatalf("start payload = %#v, want start_head", startPayload)
	}
	_, _, err = runCLIForTest([]string{"--db", database, "evidence", "add", "BL-1", "--commit", "short", "--actor", "worker"})
	assertExitCode(t, err, 2)

	writeCLIFile(t, root, "overlap.txt", "first\n")
	cliGitOutput(t, root, "add", "overlap.txt")
	cliGitOutput(t, root, "commit", "-m", "first")
	firstCommit := cliGitOutput(t, root, "rev-parse", "HEAD")
	if _, stderr, err := runCLIForTest([]string{"--db", database, "evidence", "add", "BL-1", "--commit", firstCommit, "--actor", "root", "--json"}); err != nil || stderr != "" {
		t.Fatalf("first evidence stderr %q err %v", stderr, err)
	}

	writeCLIFile(t, root, "overlap.txt", "second\n")
	cliGitOutput(t, root, "add", "overlap.txt")
	cliGitOutput(t, root, "commit", "-m", "second")
	secondCommit := cliGitOutput(t, root, "rev-parse", "HEAD")
	writeCLIFile(t, root, "overlap.txt", "local follow-up\n")
	stdout, stderr, err = runCLIForTest([]string{"--db", database, "evidence", "add", "BL-1", "--commit", secondCommit, "--actor", "root", "--json"})
	if err != nil {
		t.Fatalf("overlap evidence error = %v", err)
	}
	wantWarning := `{"code":"UNCOMMITTED_PATH_OVERLAP","commit":"` + secondCommit + `","paths":["overlap.txt"]}` + "\n"
	if stderr != wantWarning {
		t.Fatalf("overlap stderr = %q, want %q", stderr, wantWarning)
	}
	if strings.Contains(stdout, "UNCOMMITTED_PATH_OVERLAP") || strings.Contains(stdout, "overlap.txt") {
		t.Fatalf("overlap warning leaked into stdout: %q", stdout)
	}

	stdout, stderr, err = runCLIForTest([]string{"--quiet", "--db", database, "evidence", "replace", "BL-1", "--supersedes", "3", "--commit", secondCommit, "--actor", "root", "--json"})
	if err != nil || stderr != wantWarning {
		t.Fatalf("quiet replacement = stdout %q stderr %q err %v, want warning", stdout, stderr, err)
	}

	originalPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", ""); err != nil {
		t.Fatal(err)
	}
	listed, listStderr, listErr := runCLIForTest([]string{"--db", database, "evidence", "list", "BL-1", "--json"})
	if err := os.Setenv("PATH", originalPath); err != nil {
		t.Fatal(err)
	}
	if listErr != nil || listStderr != "" {
		t.Fatalf("list without git = stdout %q stderr %q err %v", listed, listStderr, listErr)
	}
	var records []struct {
		Kind       string `json:"kind"`
		Commit     string `json:"commit"`
		Superseded bool   `json:"superseded"`
	}
	if err := json.Unmarshal([]byte(listed), &records); err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[0].Commit != secondCommit || records[1].Commit != secondCommit || records[0].Superseded || records[1].Superseded {
		t.Fatalf("active evidence = %#v", records)
	}

	if _, stderr, err := runCLIForTest([]string{"--db", database, "complete", "BL-1", "--actor", "worker"}); err != nil || stderr != "" {
		t.Fatalf("complete = stderr %q err %v", stderr, err)
	}

	cliGitOutput(t, root, "add", "overlap.txt")
	cliGitOutput(t, root, "commit", "-m", "clean")
	if _, _, err := runCLIForTest([]string{"--db", database, "create", "--epic", "EP-1", "--title", "none", "--assignee", "worker", "--actor", "worker"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCLIForTest([]string{"--db", database, "start", "BL-2", "--actor", "worker"}); err != nil {
		t.Fatal(err)
	}
	if _, stderr, err := runCLIForTest([]string{"--db", database, "evidence", "none", "BL-2", "--reason", "qa", "--actor", "worker"}); err != nil || stderr != "" {
		t.Fatalf("none evidence = stderr %q err %v", stderr, err)
	}
}

func newCLIGitRepository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	cliGitOutput(t, root, "init", "-q")
	cliGitOutput(t, root, "config", "user.email", "cli-evidence@example.test")
	cliGitOutput(t, root, "config", "user.name", "CLI Evidence")
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".backlog/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "base.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cliGitOutput(t, root, "add", ".gitignore", "base.txt")
	cliGitOutput(t, root, "commit", "-m", "base")
	return root
}

func writeCLIFile(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func cliGitOutput(t *testing.T, root string, args ...string) string {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = root
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}
