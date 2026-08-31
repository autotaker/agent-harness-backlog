package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
	stdout, stderr, err := runCLIForTest([]string{"--db", database, "epic", "create", "--title", "Evidence", "--json"})
	if err != nil || stderr != "" {
		t.Fatalf("epic create = stdout %q stderr %q err %v", stdout, stderr, err)
	}
	var epic epicView
	if err := json.Unmarshal([]byte(stdout), &epic); err != nil {
		t.Fatalf("decode epic create: %v", err)
	}
	epicID := "EP-" + strconv.FormatInt(epic.ID, 10)

	stdout, stderr, err = runCLIForTest([]string{"--db", database, "create", "--epic", epicID, "--title", "tracked", "--assignee", "worker", "--actor", "worker", "--json"})
	if err != nil || stderr != "" {
		t.Fatalf("create tracked = stdout %q stderr %q err %v", stdout, stderr, err)
	}
	var created mutationView
	if err := json.Unmarshal([]byte(stdout), &created); err != nil {
		t.Fatalf("decode tracked create: %v", err)
	}
	backlogID := "BL-" + strconv.FormatInt(created.Backlog.ID, 10)
	stdout, stderr, err = runCLIForTest([]string{"--db", database, "start", backlogID, "--actor", "worker", "--json"})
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
	_, _, err = runCLIForTest([]string{"--db", database, "evidence", "add", backlogID, "--commit", "short", "--actor", "worker"})
	assertExitCode(t, err, 2)

	writeCLIFile(t, root, "overlap.txt", "first\n")
	cliGitOutput(t, root, "add", "overlap.txt")
	cliGitOutput(t, root, "commit", "-m", "first")
	firstCommit := cliGitOutput(t, root, "rev-parse", "HEAD")
	stdout, stderr, err = runCLIForTest([]string{"--db", database, "evidence", "add", backlogID, "--commit", firstCommit, "--actor", "root", "--json"})
	if err != nil || stderr != "" {
		t.Fatalf("first evidence stderr %q err %v", stderr, err)
	}
	if err := json.Unmarshal([]byte(stdout), &created); err != nil {
		t.Fatalf("decode first evidence: %v", err)
	}
	if len(created.Events) != 1 {
		t.Fatalf("first evidence events = %#v, want one event", created.Events)
	}
	firstEvidenceSequence := created.Events[0].Sequence

	writeCLIFile(t, root, "overlap.txt", "second\n")
	cliGitOutput(t, root, "add", "overlap.txt")
	cliGitOutput(t, root, "commit", "-m", "second")
	secondCommit := cliGitOutput(t, root, "rev-parse", "HEAD")
	writeCLIFile(t, root, "overlap.txt", "local follow-up\n")
	stdout, stderr, err = runCLIForTest([]string{"--db", database, "evidence", "add", backlogID, "--commit", secondCommit, "--actor", "root", "--json"})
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

	stdout, stderr, err = runCLIForTest([]string{"--quiet", "--db", database, "evidence", "replace", backlogID, "--supersedes", strconv.FormatInt(firstEvidenceSequence, 10), "--commit", secondCommit, "--actor", "root", "--json"})
	if err != nil || stderr != wantWarning {
		t.Fatalf("quiet replacement = stdout %q stderr %q err %v, want warning", stdout, stderr, err)
	}

	originalPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", ""); err != nil {
		t.Fatal(err)
	}
	listed, listStderr, listErr := runCLIForTest([]string{"--db", database, "evidence", "list", backlogID, "--json"})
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

	if _, stderr, err := runCLIForTest([]string{"--db", database, "complete", backlogID, "--actor", "worker"}); err != nil || stderr != "" {
		t.Fatalf("complete = stderr %q err %v", stderr, err)
	}

	cliGitOutput(t, root, "add", "overlap.txt")
	cliGitOutput(t, root, "commit", "-m", "clean")
	stdout, stderr, err = runCLIForTest([]string{"--db", database, "create", "--epic", epicID, "--title", "none", "--assignee", "worker", "--actor", "worker", "--json"})
	if err != nil || stderr != "" {
		t.Fatalf("create none = stdout %q stderr %q err %v", stdout, stderr, err)
	}
	if err := json.Unmarshal([]byte(stdout), &created); err != nil {
		t.Fatalf("decode none create: %v", err)
	}
	noneBacklogID := "BL-" + strconv.FormatInt(created.Backlog.ID, 10)
	if _, stderr, err := runCLIForTest([]string{"--db", database, "start", noneBacklogID, "--actor", "worker"}); err != nil || stderr != "" {
		t.Fatalf("start none = stderr %q err %v", stderr, err)
	}
	if _, stderr, err := runCLIForTest([]string{"--db", database, "evidence", "none", noneBacklogID, "--reason", "qa", "--actor", "worker"}); err != nil || stderr != "" {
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
