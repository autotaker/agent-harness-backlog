package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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

const commandTimeout = 30 * time.Second

type commandResult struct {
	args   []string
	stdout string
	stderr string
	code   int
}

type harness struct {
	repo     string
	root     string
	cli      string
	checks   int
	failures []string
}

type backupJSON struct {
	DB     string `json:"db"`
	Output string `json:"output"`
	Bytes  int64  `json:"bytes"`
}

type doctorCheckJSON struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Issues  *int   `json:"issues"`
	Unknown *int   `json:"unknown"`
}

type doctorJSON struct {
	Schema int               `json:"schema"`
	DB     string            `json:"db"`
	Status string            `json:"status"`
	Checks []doctorCheckJSON `json:"checks"`
}

type fileState struct {
	exists bool
	mode   os.FileMode
	size   int64
	digest string
}

func main() {
	repo := repositoryRoot()
	tempRoot, err := os.MkdirTemp("/tmp", "agent-harness-stage6-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create temporary root: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tempRoot)

	h := &harness{repo: repo, root: tempRoot, cli: filepath.Join(tempRoot, "backlog")}
	if err := h.buildCLI(); err != nil {
		fmt.Fprintf(os.Stderr, "build current CLI: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("QA_STAGE6_TEMP_ROOT=%s\n", tempRoot)

	h.backupCases()
	h.doctorCases()
	h.deferredRouteCases()

	fmt.Printf("SUMMARY checks=%d failures=%d\n", h.checks, len(h.failures))
	if len(h.failures) > 0 {
		for _, failure := range h.failures {
			fmt.Printf("FAILURE %s\n", failure)
		}
		os.Exit(1)
	}
}

func repositoryRoot() string {
	if _, file, _, ok := runtime.Caller(0); ok {
		return filepath.Clean(filepath.Join(filepath.Dir(file), "../.."))
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		return "."
	}
	return workingDirectory
}

func (h *harness) buildCLI() error {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "build", "-o", h.cli, "./cmd/backlog")
	command.Dir = h.repo
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("go build: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (h *harness) run(args ...string) commandResult {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, h.cli, args...)
	command.Dir = h.repo
	stdout, stderr := &strings.Builder{}, &strings.Builder{}
	command.Stdout = stdout
	command.Stderr = stderr
	result := commandResult{args: args, code: 0}
	err := command.Run()
	result.stdout = stdout.String()
	result.stderr = stderr.String()
	if err == nil {
		return result
	}
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		result.code = exitError.ExitCode()
		return result
	}
	result.code = -1
	result.stderr = strings.TrimSpace(result.stderr + "\n" + err.Error())
	return result
}

func (h *harness) check(name string, condition bool, detail string) {
	h.checks++
	if condition {
		fmt.Printf("PASS %-46s %s\n", name, detail)
		return
	}
	failure := name + ": " + detail
	h.failures = append(h.failures, failure)
	fmt.Printf("FAIL %-46s %s\n", name, detail)
}

func (h *harness) backupCases() {
	base := h.initDatabase("backup-source.db")
	h.createBacklog(base, "backup-fixture")

	output := filepath.Join(h.root, "backup-success.db")
	table := h.run("--db", base, "backup", "--output", output)
	h.check("backup.table.exit", table.code == 0, commandDetail(table, "exit 0"))
	h.check("backup.table.stderr", table.stderr == "", quoted(table.stderr))
	h.check("backup.table.header", strings.HasPrefix(table.stdout, "DB\tOUTPUT\tBYTES\n"), quoted(table.stdout))
	tableFields := strings.Fields(strings.TrimSpace(table.stdout))
	h.check("backup.table.fields", len(tableFields) == 6, quoted(table.stdout))
	if info, err := os.Stat(output); err == nil {
		h.check("backup.table.mode", info.Mode().Perm() == 0o600, info.Mode().Perm().String())
		fields := strings.Split(strings.TrimSpace(table.stdout), "\t")
		bytesField, parseErr := strconv.ParseInt(fields[len(fields)-1], 10, 64)
		h.check("backup.table.bytes", parseErr == nil && bytesField == info.Size() && bytesField > 0, quoted(table.stdout))
	} else {
		h.check("backup.table.file", false, err.Error())
	}
	h.check("backup.success.no-sidecars", missingPaths(sidecarPaths(output)) == "", missingPaths(sidecarPaths(output)))

	query := h.run("--db", output, "query", "SELECT COUNT(*) AS epic_count FROM epics")
	h.check("backup.standalone.query", query.code == 0 && strings.Contains(query.stdout, "1"), commandDetail(query, "standalone query returns one epic"))

	jsonOutput := filepath.Join(h.root, "backup-json.db")
	jsonResult := h.run("--db", base, "--json", "backup", "--output", jsonOutput)
	var backup backupJSON
	jsonErr := json.Unmarshal([]byte(jsonResult.stdout), &backup)
	h.check("backup.json.exit", jsonResult.code == 0, commandDetail(jsonResult, "exit 0"))
	h.check("backup.json.stderr", jsonResult.stderr == "", quoted(jsonResult.stderr))
	h.check("backup.json.schema", jsonErr == nil && backup.DB == absolute(base) && backup.Output == absolute(jsonOutput) && backup.Bytes > 0, quoted(jsonResult.stdout))
	h.check("backup.json.no-sidecars", missingPaths(sidecarPaths(jsonOutput)) == "", missingPaths(sidecarPaths(jsonOutput)))

	h.liveWALBackup()
	h.backupCollisionCases(base)
	h.backupFailureCleanup()
}

func (h *harness) initDatabase(name string) string {
	path := filepath.Join(h.root, name)
	result := h.run("--db", path, "init")
	h.check("fixture.init."+name, result.code == 0, commandDetail(result, "exit 0"))
	return path
}

func (h *harness) createBacklog(database, title string) {
	epics := h.run("--db", database, "--actor", "qa", "--json", "epic", "create", "--title", title+"-epic")
	h.check("fixture.epic."+title, epics.code == 0, commandDetail(epics, "exit 0"))
	backlog := h.run("--db", database, "--actor", "qa", "--json", "create", "--epic", "EP-1", "--title", title+"-backlog")
	h.check("fixture.backlog."+title, backlog.code == 0, commandDetail(backlog, "exit 0"))
}

func (h *harness) liveWALBackup() {
	database := h.initDatabase("wal-live-source.db")
	writer, err := sqlite.OpenWriter(database)
	if err != nil {
		h.check("backup.live-wal.fixture", false, err.Error())
		return
	}
	defer writer.Close()
	if _, err := writer.DB().Exec(`PRAGMA wal_autocheckpoint = 0`); err != nil {
		h.check("backup.live-wal.configure", false, err.Error())
		return
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for id := int64(1); id <= 64; id++ {
		if _, err := writer.DB().Exec(`INSERT INTO epics(id, title, created_at, updated_at) VALUES (?, ?, ?, ?)`, id, "live-wal-epic", now, now); err != nil {
			h.check("backup.live-wal.fixture", false, err.Error())
			return
		}
	}
	walPath := database + "-wal"
	before, err := os.Stat(walPath)
	h.check("backup.live-wal.present", err == nil && before.Size() > 0, errorDetail(err, before))

	transaction, err := writer.DB().Begin()
	if err != nil {
		h.check("backup.live-wal.writer-transaction", false, err.Error())
		return
	}
	if _, err := transaction.Exec(`INSERT INTO epics(id, title, created_at, updated_at) VALUES (999, 'uncommitted-live-row', ?, ?)`, now, now); err != nil {
		_ = transaction.Rollback()
		h.check("backup.live-wal.writer-transaction", false, err.Error())
		return
	}

	output := filepath.Join(h.root, "wal-live-backup.db")
	result := h.run("--db", database, "backup", "--output", output)
	h.check("backup.live-wal.exit", result.code == 0, commandDetail(result, "exit 0"))
	h.check("backup.live-wal.stderr", result.stderr == "", quoted(result.stderr))
	h.check("backup.live-wal.output.no-sidecars", missingPaths(sidecarPaths(output)) == "", missingPaths(sidecarPaths(output)))
	count := h.run("--db", output, "query", "SELECT COUNT(*) AS epic_count FROM epics")
	uncommitted := h.run("--db", output, "query", "SELECT COUNT(*) AS uncommitted FROM epics WHERE id = 999")
	h.check("backup.live-wal.committed-rows", count.code == 0 && strings.Contains(count.stdout, "64"), commandDetail(count, "backup has 64 committed rows"))
	h.check("backup.live-wal.excludes-uncommitted", uncommitted.code == 0 && strings.Contains(uncommitted.stdout, "0"), commandDetail(uncommitted, "backup excludes open transaction"))

	var title string
	queryErr := transaction.QueryRow(`SELECT title FROM epics WHERE id = 999`).Scan(&title)
	h.check("backup.live-wal.writer-remains-live", queryErr == nil && title == "uncommitted-live-row", errorDetail(queryErr, title))
	if rollbackErr := transaction.Rollback(); rollbackErr != nil {
		h.check("backup.live-wal.rollback", false, rollbackErr.Error())
	}
	if after, statErr := os.Stat(walPath); statErr == nil {
		h.check("backup.live-wal.no-checkpoint", before.Size() == after.Size(), fmt.Sprintf("before=%d after=%d", before.Size(), after.Size()))
	} else {
		h.check("backup.live-wal.no-checkpoint", false, statErr.Error())
	}
	if _, err := writer.DB().Exec(`INSERT INTO epics(id, title, created_at, updated_at) VALUES (1000, 'post-backup-writer-row', ?, ?)`, now, now); err != nil {
		h.check("backup.live-wal.writer-continues", false, err.Error())
	} else {
		h.check("backup.live-wal.writer-continues", true, "post-backup commit succeeded")
	}
	if closeErr := writer.Close(); closeErr != nil {
		h.check("backup.live-wal.writer-close", false, closeErr.Error())
	}
	sourceCount := h.run("--db", database, "query", "SELECT COUNT(*) AS epic_count FROM epics")
	h.check("backup.live-wal.source-continued", sourceCount.code == 0 && strings.Contains(sourceCount.stdout, "65"), commandDetail(sourceCount, "source has later committed writer row"))
}

func (h *harness) backupCollisionCases(source string) {
	for _, target := range []string{source, source + "-wal", source + "-shm", source + "-journal"} {
		result := h.run("--db", source, "backup", "--output", target)
		h.check("backup.collision."+filepath.Base(target), result.code == 2 && result.stdout == "", commandDetail(result, "exit 2 and no stdout"))
	}

	alias := filepath.Join(h.root, "source-alias.db")
	if err := os.Symlink(source, alias); err == nil {
		result := h.run("--db", source, "backup", "--output", alias)
		h.check("backup.collision.symlink-alias", result.code == 2, commandDetail(result, "exit 2"))
		_ = os.Remove(alias)
	} else {
		h.check("backup.collision.symlink-alias", false, err.Error())
	}

	existing := filepath.Join(h.root, "existing-destination.db")
	const sentinel = "existing-destination-sentinel"
	if err := os.WriteFile(existing, []byte(sentinel), 0o600); err != nil {
		h.check("backup.no-overwrite.main.fixture", false, err.Error())
	} else {
		result := h.run("--db", source, "backup", "--output", existing)
		content, readErr := os.ReadFile(existing)
		h.check("backup.no-overwrite.main", result.code == 5 && readErr == nil && string(content) == sentinel, commandDetail(result, "exit 5 and sentinel preserved"))
	}

	sidecarDestination := filepath.Join(h.root, "existing-sidecar-destination.db")
	if err := os.WriteFile(sidecarDestination+"-wal", []byte(sentinel), 0o600); err != nil {
		h.check("backup.no-overwrite.sidecar.fixture", false, err.Error())
	} else {
		result := h.run("--db", source, "backup", "--output", sidecarDestination)
		content, readErr := os.ReadFile(sidecarDestination + "-wal")
		h.check("backup.no-overwrite.sidecar", result.code == 5 && readErr == nil && string(content) == sentinel && !pathExists(sidecarDestination), commandDetail(result, "exit 5 and sidecar preserved"))
	}

	missingParent := filepath.Join(h.root, "does-not-exist", "nested", "backup.db")
	result := h.run("--db", source, "backup", "--output", missingParent)
	h.check("backup.missing-parent", result.code == 6 && !pathExists(filepath.Dir(filepath.Dir(missingParent))), commandDetail(result, "exit 6 and parent not created"))

	missingSource := filepath.Join(h.root, "missing-source.db")
	missingOutput := filepath.Join(h.root, "missing-source-output.db")
	result = h.run("--db", missingSource, "backup", "--output", missingOutput)
	h.check("backup.missing-input", result.code == 3 && !pathExists(missingSource) && !pathExists(missingOutput), commandDetail(result, "exit 3 and no paths created"))

	result = h.run("--db", source, "backup")
	h.check("backup.required-output", result.code == 2, commandDetail(result, "exit 2"))
	result = h.run("--db", source, "backup", "--output", "-")
	h.check("backup.output-dash", result.code == 2, commandDetail(result, "exit 2"))
	result = h.run("--db", source, "backup", "--output", filepath.Join(h.root, "duplicate-a.db"), "--output", filepath.Join(h.root, "duplicate-b.db"))
	h.check("backup.duplicate-output", result.code == 2, commandDetail(result, "exit 2"))
	result = h.run("--db", source, "--format", "jsonl", "backup", "--output", filepath.Join(h.root, "invalid-format.db"))
	h.check("backup.output-format", result.code == 2 && !pathExists(filepath.Join(h.root, "invalid-format.db")), commandDetail(result, "exit 2 and no output"))
}

func (h *harness) backupFailureCleanup() {
	corrupt := filepath.Join(h.root, "backup-corrupt-source.db")
	if err := os.WriteFile(corrupt, []byte("not a SQLite database\n"), 0o600); err != nil {
		h.check("backup.failure-cleanup.fixture", false, err.Error())
		return
	}
	output := filepath.Join(h.root, "backup-corrupt-output.db")
	result := h.run("--db", corrupt, "backup", "--output", output)
	h.check("backup.failure-cleanup.exit", result.code == 6, commandDetail(result, "exit 6"))
	h.check("backup.failure-cleanup.paths", missingPaths(append([]string{output}, sidecarPaths(output)...)) == "", missingPaths(append([]string{output}, sidecarPaths(output)...)))
}

func (h *harness) doctorCases() {
	database := h.initDatabase("doctor-clean.db")
	h.createBacklog(database, "doctor-clean")
	beforeDatabase := fileStateFor(database)
	beforeWAL := fileStateFor(database + "-wal")
	beforeEvents := h.run("--db", database, "query", "SELECT COUNT(*) AS event_count FROM backlog_events")
	beforeMigrations := h.run("--db", database, "query", "SELECT COUNT(*) AS migration_count FROM schema_migrations")

	table := h.run("--db", database, "doctor")
	h.check("doctor.table.exit", table.code == 0, commandDetail(table, "exit 0"))
	h.check("doctor.table.stderr", table.stderr == "", quoted(table.stderr))
	h.check("doctor.table.shape", doctorTableShape(table.stdout), quoted(table.stdout))

	jsonResult := h.run("--db", database, "--json", "doctor")
	var report doctorJSON
	jsonErr := json.Unmarshal([]byte(jsonResult.stdout), &report)
	h.check("doctor.json.exit", jsonResult.code == 0, commandDetail(jsonResult, "exit 0"))
	h.check("doctor.json.stderr", jsonResult.stderr == "", quoted(jsonResult.stderr))
	h.check("doctor.fixed-order", jsonErr == nil && doctorPassReport(report, database), quoted(jsonResult.stdout))

	afterDatabase := fileStateFor(database)
	h.check("doctor.no-main-file-change", beforeDatabase == afterDatabase, fmt.Sprintf("before=%s after=%s", beforeDatabase.digest, afterDatabase.digest))
	afterWAL := fileStateFor(database + "-wal")
	h.check("doctor.no-wal-logical-change", sameWALLogicalState(beforeWAL, afterWAL), fmt.Sprintf("before=%s after=%s", beforeWAL.digest, afterWAL.digest))
	afterEvents := h.run("--db", database, "query", "SELECT COUNT(*) AS event_count FROM backlog_events")
	afterMigrations := h.run("--db", database, "query", "SELECT COUNT(*) AS migration_count FROM schema_migrations")
	h.check("doctor.no-event-side-effect", beforeEvents.code == 0 && afterEvents.code == 0 && beforeEvents.stdout == afterEvents.stdout, commandDetail(afterEvents, "event count unchanged"))
	h.check("doctor.no-migration-side-effect", beforeMigrations.code == 0 && afterMigrations.code == 0 && beforeMigrations.stdout == afterMigrations.stdout, commandDetail(afterMigrations, "migration count unchanged"))
	h.check("doctor.no-unexpected-files", noUnexpectedDoctorFiles(filepath.Dir(database), database), "only SQLite WAL/SHM artifacts may be added")
	h.check("doctor.no-backup-created", !pathExists(database+"-backup.db"), "no backup artifact")

	h.doctorUnknownCase()
	h.doctorCorruptCase()
	h.doctorMissingCase()
}

func (h *harness) doctorUnknownCase() {
	database := h.initDatabase("doctor-unknown.db")
	h.createBacklog(database, "doctor-unknown")
	store, err := sqlite.OpenWriter(database)
	if err != nil {
		h.check("doctor.unknown.fixture", false, err.Error())
		return
	}
	transaction, err := store.DB().Begin()
	if err == nil {
		now := time.Now().UTC().Format(time.RFC3339Nano)
		_, err = transaction.Exec(`UPDATE backlogs SET version = 3, updated_at = ? WHERE id = 1`, now)
		if err == nil {
			_, err = transaction.Exec(`INSERT INTO backlog_events(backlog_id, sequence, event_type, payload_version, actor, occurred_at, payload) VALUES (1, 2, 'future_event', 1, 'qa', ?, '{}')`, now)
		}
		if err == nil {
			_, err = transaction.Exec(`INSERT INTO backlog_events(backlog_id, sequence, event_type, payload_version, actor, occurred_at, payload) VALUES (1, 3, 'created', 99, 'qa', ?, '{}')`, now)
		}
		if err == nil {
			err = transaction.Commit()
		} else {
			_ = transaction.Rollback()
		}
	}
	closeErr := store.Close()
	h.check("doctor.unknown.fixture", err == nil && closeErr == nil, errorDetail(err, closeErr))

	result := h.run("--db", database, "--json", "doctor")
	var report doctorJSON
	jsonErr := json.Unmarshal([]byte(result.stdout), &report)
	h.check("doctor.unknown.exit", result.code == 8, commandDetail(result, "exit 8"))
	h.check("doctor.unknown.stdout", result.stdout != "" && result.stderr == "", quoted(result.stderr))
	h.check("doctor.unknown.result", jsonErr == nil && report.Status == "unknown" && unknownEventReport(report, database), quoted(result.stdout))
}

func (h *harness) doctorCorruptCase() {
	database := filepath.Join(h.root, "doctor-corrupt.db")
	if err := os.WriteFile(database, []byte("not a database"), 0o600); err != nil {
		h.check("doctor.corrupt.fixture", false, err.Error())
		return
	}
	result := h.run("--db", database, "--json", "doctor")
	var report doctorJSON
	jsonErr := json.Unmarshal([]byte(result.stdout), &report)
	h.check("doctor.corrupt.exit", result.code == 8, commandDetail(result, "exit 8"))
	h.check("doctor.corrupt.stdout", result.stdout != "" && result.stderr == "", quoted(result.stderr))
	h.check("doctor.corrupt.fail-skipped", jsonErr == nil && corruptDoctorReport(report, database), quoted(result.stdout))
}

func (h *harness) doctorMissingCase() {
	database := filepath.Join(h.root, "doctor-missing.db")
	result := h.run("--db", database, "doctor")
	h.check("doctor.missing.exit", result.code == 3, commandDetail(result, "exit 3"))
	h.check("doctor.missing.no-result", result.stdout == "" && result.stderr != "" && !pathExists(database), commandDetail(result, "no stdout and no database created"))
	result = h.run("--db", database, "doctor", "unexpected")
	h.check("doctor.invalid-argument", result.code == 2, commandDetail(result, "exit 2"))
}

func (h *harness) deferredRouteCases() {
	rootHelp := h.run("help")
	h.check("deferred.root-help", rootHelp.code == 0 && strings.Contains(rootHelp.stdout, "  backup") && strings.Contains(rootHelp.stdout, "  doctor"), commandDetail(rootHelp, "backup and doctor operation entries present"))
	for _, name := range []string{"migrate", "restore", "retention", "permissions", "repair", "auto-repair", "diagnostics", "diagnostic"} {
		h.check("deferred.root-entry."+name, !hasRootCommand(rootHelp.stdout, name), "no direct root-help command entry")
		result := h.run("help", name)
		h.check("deferred.help-route."+name, result.code == 2, commandDetail(result, "unresolvable help route"))
		result = h.run(name)
		h.check("deferred.exec-route."+name, result.code == 2, commandDetail(result, "unresolvable executable route"))
	}
	for _, route := range [][]string{{"dependency", "graph"}, {"serve", "--open"}} {
		label := strings.Join(route, "-")
		result := h.run(append([]string{"help"}, route...)...)
		h.check("deferred.help-route."+label, result.code == 2, commandDetail(result, "unresolvable help route"))
		result = h.run(route...)
		h.check("deferred.exec-route."+label, result.code == 2, commandDetail(result, "unresolvable executable route"))
	}
}

func doctorTableShape(text string) bool {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) != 11 || lines[0] != "CHECK\tSTATUS\tISSUES\tUNKNOWN" {
		return false
	}
	for _, line := range lines[1:] {
		if len(strings.Split(line, "\t")) != 4 {
			return false
		}
	}
	return true
}

func doctorPassReport(report doctorJSON, database string) bool {
	wantIDs := []string{"sqlite_integrity", "foreign_keys", "migrations", "backlog_versions", "event_sequences", "backlog_state", "dependency_self", "dependency_epics", "dependency_cycles", "event_payloads"}
	if report.Schema != 1 || report.DB != absolute(database) || report.Status != "pass" || len(report.Checks) != len(wantIDs) {
		return false
	}
	for index, check := range report.Checks {
		if check.ID != wantIDs[index] || check.Status != "pass" || check.Issues == nil || *check.Issues != 0 || check.Unknown == nil || *check.Unknown != 0 {
			return false
		}
	}
	return true
}

func unknownEventReport(report doctorJSON, database string) bool {
	if report.Schema != 1 || report.DB != absolute(database) || report.Status != "unknown" || len(report.Checks) != 10 {
		return false
	}
	for index, check := range report.Checks {
		if index == 9 {
			if check.ID != "event_payloads" || check.Status != "unknown" || check.Issues == nil || *check.Issues != 0 || check.Unknown == nil || *check.Unknown != 2 {
				return false
			}
			continue
		}
		if check.Status != "pass" {
			return false
		}
	}
	return true
}

func corruptDoctorReport(report doctorJSON, database string) bool {
	if report.Schema != 1 || report.DB != absolute(database) || report.Status != "fail" || len(report.Checks) != 10 {
		return false
	}
	if report.Checks[0].ID != "sqlite_integrity" || report.Checks[0].Status != "fail" || report.Checks[0].Issues == nil || *report.Checks[0].Issues < 1 || report.Checks[0].Unknown == nil || *report.Checks[0].Unknown != 0 {
		return false
	}
	for _, check := range report.Checks[1:] {
		if check.Status != "skipped" || check.Issues != nil || check.Unknown != nil {
			return false
		}
	}
	return true
}

func hasRootCommand(text, name string) bool {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, name+" ") || trimmed == name {
			return true
		}
	}
	return false
}

func sidecarPaths(path string) []string {
	return []string{path + "-wal", path + "-shm", path + "-journal"}
}

func missingPaths(paths []string) string {
	for _, path := range paths {
		if pathExists(path) {
			return path
		}
	}
	return ""
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func absolute(path string) string {
	value, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(value)
}

func fileStateFor(path string) fileState {
	info, err := os.Stat(path)
	if err != nil {
		return fileState{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fileState{exists: true, mode: info.Mode(), size: info.Size(), digest: "read-error:" + err.Error()}
	}
	digest := sha256.Sum256(data)
	return fileState{exists: true, mode: info.Mode(), size: info.Size(), digest: hex.EncodeToString(digest[:])}
}

func directoryState(directory string) map[string]fileState {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return map[string]fileState{"<error>": {exists: false, digest: err.Error()}}
	}
	state := make(map[string]fileState, len(entries))
	for _, entry := range entries {
		state[entry.Name()] = fileStateFor(filepath.Join(directory, entry.Name()))
	}
	return state
}

func sameWALLogicalState(before, after fileState) bool {
	if !before.exists && !after.exists {
		return true
	}
	if !before.exists && after.exists {
		return after.size == 0
	}
	return before.exists == after.exists && before.size == after.size && before.digest == after.digest
}

func noUnexpectedDoctorFiles(directory, database string) bool {
	state := directoryState(directory)
	for name := range state {
		if name == filepath.Base(database+"-wal") || name == filepath.Base(database+"-shm") {
			continue
		}
		if strings.HasPrefix(name, filepath.Base(database)+"-backup") {
			return false
		}
	}
	return true
}

func commandDetail(result commandResult, expected string) string {
	return fmt.Sprintf("got exit=%d want %s stdout=%s stderr=%s", result.code, expected, quoted(result.stdout), quoted(result.stderr))
}

func quoted(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 180 {
		value = value[:180] + "..."
	}
	return strconv.Quote(value)
}

func errorDetail(first, second any) string {
	return fmt.Sprintf("%v; %v", first, second)
}
