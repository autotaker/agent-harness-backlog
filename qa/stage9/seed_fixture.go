// Command seed_fixture creates a disposable Stage 9 web-acceptance database.
//
// The normal fixture rows are created through the public CLI. The three event
// rows appended at the end deliberately bypass domain validation so the web
// read model can be checked against unknown and invalid persisted events. The
// database path must be disposable; this command never selects the repository
// default database implicitly.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/autotaker/agent-harness-backlog/internal/store/sqlite"
)

const commandTimeout = 60 * time.Second

type commandResult struct {
	stdout string
	stderr string
	code   int
}

type epicResult struct {
	ID int64 `json:"id"`
}

type backlogResult struct {
	ID int64 `json:"id"`
}

type mutationResult struct {
	Backlog backlogResult `json:"backlog"`
}

func main() {
	database := flag.String("db", "", "disposable SQLite database path (required)")
	eventState := flag.String("event-state", "all", "event fixture mode: unknown, invalid, or all")
	flag.Parse()
	if strings.TrimSpace(*database) == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: seed_fixture --db <disposable-database> [--event-state unknown|invalid|all]")
		os.Exit(2)
	}
	if *eventState != "unknown" && *eventState != "invalid" && *eventState != "all" {
		fmt.Fprintf(os.Stderr, "invalid --event-state %q\n", *eventState)
		os.Exit(2)
	}

	if _, err := os.Stat(*database); err == nil {
		fmt.Fprintf(os.Stderr, "refusing to overwrite existing database %s\n", *database)
		os.Exit(2)
	} else if !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "inspect database %s: %v\n", *database, err)
		os.Exit(2)
	}

	repository := repositoryRoot()
	cli, err := buildCLI(repository)
	if err != nil {
		fmt.Fprintf(os.Stderr, "build CLI: %v\n", err)
		os.Exit(1)
	}
	defer os.Remove(cli)

	if result := runCLI(cli, "--db", *database, "init"); result.code != 0 {
		fatalCommand("init", result)
	}

	epicIDs := make([]int64, 0, 13)
	for index := 1; index <= 13; index++ {
		shortDescription := fmt.Sprintf("Disposable EP-9 pagination fixture epic %02d.", index)
		result := runCLI(cli, "--db", *database, "--actor", "qa", "--json", "epic", "create", "--title", fmt.Sprintf("EP-9 Fixture Epic %02d", index), "--short-description", shortDescription)
		if result.code != 0 {
			fatalCommand("create epic", result)
		}
		var epic epicResult
		if err := decodeJSON(result.stdout, &epic); err != nil {
			fatalf("decode created epic: %v; stdout=%q", err, result.stdout)
		}
		epicIDs = append(epicIDs, epic.ID)
	}

	if len(epicIDs) != 13 || epicIDs[0] < 1 {
		fatalf("unexpected epic fixture IDs: %v", epicIDs)
	}

	backlogIDs := make([]int64, 0, 48)
	for index := 1; index <= 45; index++ {
		title := fmt.Sprintf("Done pagination fixture %02d", index)
		description := "Disposable fixture for the 40-item Done page."
		if index == 1 {
			title = `Escaped fixture <script>alert("qa")</script> with a deliberately long title for browser checks`
			description = "Long description fixture.\nSecond line stays plain text.\nHTML-like text: <b>not markup</b>."
		}
		result := runCLI(cli, "--db", *database, "--actor", "qa", "--json", "create", "--epic", epicDisplayID(epicIDs[0]), "--title", title, "--description", description, "--assignee", "qa")
		if result.code != 0 {
			fatalCommand("create done backlog", result)
		}
		var mutation mutationResult
		if err := decodeJSON(result.stdout, &mutation); err != nil {
			fatalf("decode created backlog: %v; stdout=%q", err, result.stdout)
		}
		backlogIDs = append(backlogIDs, mutation.Backlog.ID)

		backlogID := displayID(mutation.Backlog.ID)
		result = runCLI(cli, "--db", *database, "--actor", "qa", "start", backlogID)
		if result.code != 0 {
			fatalCommand("start done backlog", result)
		}
		result = runCLI(cli, "--db", *database, "--actor", "qa", "complete", backlogID, "--reason", "Disposable pagination fixture")
		if result.code != 0 {
			fatalCommand("complete done backlog", result)
		}
	}

	createBacklog(cli, *database, epicIDs[1], "In-progress fixture", "Disposable in-progress card for four-state baseline checks.", "qa")
	createBacklog(cli, *database, epicIDs[2], "Cancelled fixture", "Disposable cancelled card for four-state baseline checks.", "qa")
	createBacklog(cli, *database, epicIDs[3], "Open fixture", "Disposable open card for four-state baseline checks.", "")

	if err := appendEventFixtures(*database, backlogIDs[0], *eventState); err != nil {
		fatalf("append event fixtures: %v", err)
	}

	count := queryCount(*database, "SELECT COUNT(*) FROM epics")
	doneCount := queryCount(*database, "SELECT COUNT(*) FROM backlogs WHERE status = 'done'")
	linkedCount := queryCount(*database, "SELECT COUNT(*) FROM backlogs WHERE epic_id = 1")
	eventCount := queryCount(*database, "SELECT COUNT(*) FROM backlog_events")
	fmt.Printf("DB=%s\nEVENT_STATE=%s\nEPICS=%d\nDONE=%d\nEPIC_1_BACKLOGS=%d\nEVENTS=%d\n", absolute(*database), *eventState, count, doneCount, linkedCount, eventCount)
}

func repositoryRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
}

func buildCLI(repository string) (string, error) {
	file, err := os.CreateTemp("/tmp", "agent-harness-stage9-cli-")
	if err != nil {
		return "", fmt.Errorf("create temporary binary: %w", err)
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("close temporary binary: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "build", "-o", path, "./cmd/backlog")
	command.Dir = repository
	output, err := command.CombinedOutput()
	if err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("go build: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return path, nil
}

func runCLI(cli string, args ...string) commandResult {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, cli, args...)
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr
	result := commandResult{}
	if err := command.Run(); err == nil {
		result.code = 0
	} else {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			result.code = exitError.ExitCode()
		} else {
			result.code = -1
		}
	}
	result.stdout = stdout.String()
	result.stderr = stderr.String()
	return result
}

func createBacklog(cli, database string, epicID int64, title, description, assignee string) int64 {
	args := []string{"--db", database, "--actor", "qa", "--json", "create", "--epic", epicDisplayID(epicID), "--title", title, "--description", description}
	if assignee != "" {
		args = append(args, "--assignee", assignee)
	}
	result := runCLI(cli, args...)
	if result.code != 0 {
		fatalCommand("create state backlog", result)
	}
	var mutation mutationResult
	if err := decodeJSON(result.stdout, &mutation); err != nil {
		fatalf("decode state backlog: %v; stdout=%q", err, result.stdout)
	}
	backlogID := displayID(mutation.Backlog.ID)
	switch title {
	case "In-progress fixture":
		result = runCLI(cli, "--db", database, "--actor", "qa", "start", backlogID)
	case "Cancelled fixture":
		result = runCLI(cli, "--db", database, "--actor", "qa", "cancel", backlogID, "--reason", "Disposable cancelled fixture")
	}
	if result.code != 0 {
		fatalCommand("transition state backlog", result)
	}
	return mutation.Backlog.ID
}

func appendEventFixtures(database string, backlogID int64, eventState string) error {
	store, err := sqlite.OpenWriter(database)
	if err != nil {
		return err
	}
	defer store.Close()

	var version int64
	if err := store.DB().QueryRow(`SELECT version FROM backlogs WHERE id = ?`, backlogID).Scan(&version); err != nil {
		return fmt.Errorf("read backlog version: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := store.DB().Begin()
	if err != nil {
		return fmt.Errorf("begin event fixture transaction: %w", err)
	}
	rollback := func(cause error) error {
		_ = tx.Rollback()
		return cause
	}
	allRows := []struct {
		sequence       int64
		eventType      string
		payloadVersion int
		payload        string
	}{
		{version + 1, "fixture_unknown_event", 99, `{"fixture":"unknown event type"}`},
		{version + 2, "status_changed", 99, `{"from":"open","to":"in_progress"}`},
		{version + 3, "status_changed", 1, `{"from":"open","to":"not-a-status"}`},
	}
	rows := allRows
	switch eventState {
	case "unknown":
		rows = allRows[:2]
	case "invalid":
		rows = allRows[2:]
	}
	for _, row := range rows {
		if _, err := tx.Exec(`INSERT INTO backlog_events(backlog_id, sequence, event_type, payload_version, actor, occurred_at, payload) VALUES (?, ?, ?, ?, ?, ?, ?)`, backlogID, row.sequence, row.eventType, row.payloadVersion, "qa-fixture", now, row.payload); err != nil {
			return rollback(fmt.Errorf("insert %s fixture: %w", row.eventType, err))
		}
	}
	if _, err := tx.Exec(`UPDATE backlogs SET version = ?, updated_at = ? WHERE id = ?`, version+int64(len(rows)), now, backlogID); err != nil {
		return rollback(fmt.Errorf("update fixture version: %w", err))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit event fixture transaction: %w", err)
	}
	return nil
}

func queryCount(database, query string) int64 {
	store, err := sqlite.OpenReadOnly(database)
	if err != nil {
		fatalf("open fixture for count: %v", err)
	}
	defer store.Close()
	var count int64
	if err := store.DB().QueryRow(query).Scan(&count); err != nil {
		fatalf("query fixture count: %v", err)
	}
	return count
}

func decodeJSON(text string, value any) error {
	decoder := json.NewDecoder(strings.NewReader(text))
	if err := decoder.Decode(value); err != nil {
		return err
	}
	return nil
}

func displayID(id int64) string { return "BL-" + strconv.FormatInt(id, 10) }

func epicDisplayID(id int64) string { return "EP-" + strconv.FormatInt(id, 10) }

func absolute(path string) string {
	value, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(value)
}

func fatalCommand(operation string, result commandResult) {
	fatalf("%s failed: exit=%d stdout=%q stderr=%q", operation, result.code, result.stdout, result.stderr)
}

func fatalf(format string, values ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", values...)
	os.Exit(1)
}
