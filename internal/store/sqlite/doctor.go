package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
	"github.com/autotaker/agent-harness-backlog/internal/migrate"
	moderncsqlite "modernc.org/sqlite"
)

// DoctorStatus is the result state of a database check or report.
type DoctorStatus string

const (
	DoctorPass    DoctorStatus = "pass"
	DoctorFail    DoctorStatus = "fail"
	DoctorUnknown DoctorStatus = "unknown"
	DoctorSkipped DoctorStatus = "skipped"
)

var doctorCheckIDs = []string{
	"sqlite_integrity",
	"foreign_keys",
	"migrations",
	"backlog_versions",
	"event_sequences",
	"backlog_state",
	"dependency_self",
	"dependency_epics",
	"dependency_cycles",
	"event_payloads",
}

// DoctorCheck is one fixed-order integrity check result. Skipped checks have
// nil Issues and Unknown values so JSON renders them as null.
type DoctorCheck struct {
	ID      string       `json:"id"`
	Status  DoctorStatus `json:"status"`
	Issues  *int         `json:"issues"`
	Unknown *int         `json:"unknown"`
}

// DoctorReport is the stable public result of a doctor operation.
type DoctorReport struct {
	Schema int           `json:"schema"`
	DB     string        `json:"db"`
	Status DoctorStatus  `json:"status"`
	Checks []DoctorCheck `json:"checks"`
}

// Doctor evaluates all integrity checks against one read-only SQLite snapshot.
func (s *Store) Doctor(ctx context.Context) (DoctorReport, error) {
	db := s.requireReader()
	report := newDoctorReport(s.path)
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		if IsCorruptError(err) {
			return NewCorruptDoctorReport(s.path), nil
		}
		return DoctorReport{}, fmt.Errorf("begin doctor snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	integrity, err := doctorIntegrity(tx)
	if err != nil {
		if IsCorruptError(err) {
			return NewCorruptDoctorReport(s.path), nil
		}
		return DoctorReport{}, err
	}
	report.Checks[0] = integrity
	if integrity.Status == DoctorFail {
		report.Status = DoctorFail
		return report, nil
	}

	foreignKeys, err := doctorForeignKeys(tx)
	if err != nil {
		return DoctorReport{}, err
	}
	report.Checks[1] = foreignKeys

	migrations, structural, err := doctorMigrations(tx)
	if err != nil {
		return DoctorReport{}, err
	}
	report.Checks[2] = migrations
	if structural {
		report.Status = DoctorFail
		return report, nil
	}

	checks := []func(*sql.Tx) (DoctorCheck, error){
		doctorBacklogVersions,
		doctorEventSequences,
		doctorBacklogState,
		doctorDependencySelf,
		doctorDependencyEpics,
		doctorDependencyCycles,
		doctorEventPayloads,
	}
	for index, check := range checks {
		result, checkErr := check(tx)
		if checkErr != nil {
			return DoctorReport{}, checkErr
		}
		report.Checks[index+3] = result
	}
	report.Status = doctorOverallStatus(report.Checks)
	return report, nil
}

// NewCorruptDoctorReport creates the complete result required for a corrupt
// or non-SQLite existing file when no later query can safely run.
func NewCorruptDoctorReport(path string) DoctorReport {
	report := newDoctorReport(path)
	report.Checks[0] = doctorCheck("sqlite_integrity", DoctorFail, 1, 0)
	report.Status = DoctorFail
	return report
}

// IsCorruptError reports whether err identifies a malformed or non-database
// SQLite file. It intentionally treats only SQLite corruption result codes as
// diagnostic results; permission and locking failures remain CLI errors.
func IsCorruptError(err error) bool {
	if err == nil {
		return false
	}
	var sqliteErr *moderncsqlite.Error
	if errors.As(err, &sqliteErr) {
		code := sqliteErr.Code() & 0xff
		if code == 11 || code == 26 { // SQLITE_CORRUPT and SQLITE_NOTADB.
			return true
		}
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "database disk image is malformed") || strings.Contains(message, "not a database")
}

func newDoctorReport(path string) DoctorReport {
	if path != "" && path != ":memory:" {
		if normalized, err := absolutePath(path); err == nil {
			path = normalized
		}
	}
	checks := make([]DoctorCheck, len(doctorCheckIDs))
	for index, id := range doctorCheckIDs {
		checks[index] = doctorCheck(id, DoctorSkipped, 0, 0)
	}
	return DoctorReport{Schema: 1, DB: path, Checks: checks}
}

func doctorCheck(id string, status DoctorStatus, issues, unknown int) DoctorCheck {
	if status == DoctorSkipped {
		return DoctorCheck{ID: id, Status: status}
	}
	return DoctorCheck{ID: id, Status: status, Issues: intPointer(issues), Unknown: intPointer(unknown)}
}

func intPointer(value int) *int { return &value }

func doctorOverallStatus(checks []DoctorCheck) DoctorStatus {
	for _, check := range checks {
		if check.Status == DoctorFail {
			return DoctorFail
		}
	}
	for _, check := range checks {
		if check.Status == DoctorUnknown {
			return DoctorUnknown
		}
	}
	return DoctorPass
}

func doctorIntegrity(tx *sql.Tx) (DoctorCheck, error) {
	rows, err := tx.Query(`PRAGMA integrity_check`)
	if err != nil {
		return DoctorCheck{}, fmt.Errorf("doctor sqlite integrity check: %w", err)
	}
	defer rows.Close()
	values := make([]string, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return DoctorCheck{}, fmt.Errorf("scan sqlite integrity check: %w", err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return DoctorCheck{}, fmt.Errorf("read sqlite integrity check: %w", err)
	}
	if len(values) == 1 && values[0] == "ok" {
		return doctorCheck("sqlite_integrity", DoctorPass, 0, 0), nil
	}
	issues := len(values)
	if issues == 0 {
		issues = 1
	}
	return doctorCheck("sqlite_integrity", DoctorFail, issues, 0), nil
}

func doctorForeignKeys(tx *sql.Tx) (DoctorCheck, error) {
	count, err := countRows(tx, `PRAGMA foreign_key_check`)
	if err != nil {
		return DoctorCheck{}, fmt.Errorf("doctor foreign key check: %w", err)
	}
	if count == 0 {
		return doctorCheck("foreign_keys", DoctorPass, 0, 0), nil
	}
	return doctorCheck("foreign_keys", DoctorFail, count, 0), nil
}

var requiredDoctorSchema = []struct {
	table   string
	columns []string
}{
	{table: "schema_migrations", columns: []string{"version", "name", "checksum"}},
	{table: "epics", columns: []string{"id"}},
	{table: "backlogs", columns: []string{"id", "epic_id", "status", "version", "closed_at"}},
	{table: "backlog_dependencies", columns: []string{"backlog_id", "depends_on_id"}},
	{table: "backlog_events", columns: []string{"backlog_id", "sequence", "event_type", "payload_version", "payload"}},
}

func doctorMigrations(tx *sql.Tx) (DoctorCheck, bool, error) {
	available, err := migrate.Load(migrate.DefaultFS)
	if err != nil {
		return DoctorCheck{}, false, fmt.Errorf("load embedded migrations: %w", err)
	}
	present, missing, err := inspectDoctorSchema(tx)
	if err != nil {
		return DoctorCheck{}, false, err
	}
	issues := len(missing)
	structural := len(missing) > 0
	applied := make(map[int64]struct {
		name     string
		checksum string
	}, len(available))
	schemaMigrationsUsable := present["schema_migrations"]
	for _, item := range missing {
		if strings.HasPrefix(item, "schema_migrations.") {
			schemaMigrationsUsable = false
			break
		}
	}
	if schemaMigrationsUsable {
		rows, queryErr := tx.Query(`SELECT version, name, checksum FROM schema_migrations ORDER BY version`)
		if queryErr != nil {
			return DoctorCheck{}, false, fmt.Errorf("read applied migrations: %w", queryErr)
		}
		for rows.Next() {
			var version int64
			var name, checksum string
			if scanErr := rows.Scan(&version, &name, &checksum); scanErr != nil {
				_ = rows.Close()
				return DoctorCheck{}, false, fmt.Errorf("scan applied migrations: %w", scanErr)
			}
			applied[version] = struct {
				name     string
				checksum string
			}{name: name, checksum: checksum}
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			_ = rows.Close()
			return DoctorCheck{}, false, fmt.Errorf("read applied migrations: %w", rowsErr)
		}
		if closeErr := rows.Close(); closeErr != nil {
			return DoctorCheck{}, false, fmt.Errorf("close applied migrations: %w", closeErr)
		}
	}
	for _, migration := range available {
		existing, ok := applied[migration.Version]
		if !ok {
			issues++
			continue
		}
		if existing.name != migration.Name || existing.checksum != migration.Checksum {
			issues++
		}
	}
	for version := range applied {
		found := false
		for _, migration := range available {
			if migration.Version == version {
				found = true
				break
			}
		}
		if !found {
			issues++
		}
	}
	if issues == 0 {
		return doctorCheck("migrations", DoctorPass, 0, 0), structural, nil
	}
	return doctorCheck("migrations", DoctorFail, issues, 0), structural, nil
}

func inspectDoctorSchema(tx *sql.Tx) (map[string]bool, []string, error) {
	rows, err := tx.Query(`SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return nil, nil, fmt.Errorf("inspect SQLite schema: %w", err)
	}
	present := make(map[string]bool, len(requiredDoctorSchema))
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return nil, nil, fmt.Errorf("scan SQLite schema: %w", err)
		}
		present[name] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, nil, fmt.Errorf("read SQLite schema: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, nil, fmt.Errorf("close SQLite schema: %w", err)
	}

	missing := make([]string, 0)
	for _, required := range requiredDoctorSchema {
		if !present[required.table] {
			missing = append(missing, required.table)
			continue
		}
		columns, err := doctorTableColumns(tx, required.table)
		if err != nil {
			return nil, nil, err
		}
		for _, column := range required.columns {
			if !columns[column] {
				missing = append(missing, required.table+"."+column)
			}
		}
	}
	return present, missing, nil
}

func doctorTableColumns(tx *sql.Tx, table string) (map[string]bool, error) {
	rows, err := tx.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, fmt.Errorf("inspect SQLite table %s: %w", table, err)
	}
	defer rows.Close()
	columns := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull, primaryKey int
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, fmt.Errorf("scan SQLite table %s: %w", table, err)
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read SQLite table %s: %w", table, err)
	}
	return columns, nil
}

func doctorBacklogVersions(tx *sql.Tx) (DoctorCheck, error) {
	count, err := countRows(tx, `SELECT b.id
		FROM backlogs b
		LEFT JOIN backlog_events e ON e.backlog_id = b.id
		GROUP BY b.id, b.version
		HAVING COUNT(e.id) = 0 OR b.version <> COALESCE(MAX(e.sequence), 0)`)
	if err != nil {
		return DoctorCheck{}, fmt.Errorf("doctor backlog versions: %w", err)
	}
	return passOrFail("backlog_versions", count), nil
}

func doctorEventSequences(tx *sql.Tx) (DoctorCheck, error) {
	count, err := countRows(tx, `SELECT backlog_id
		FROM backlog_events
		GROUP BY backlog_id
		HAVING MIN(sequence) <> 1
			OR COUNT(*) <> MAX(sequence)
			OR COUNT(DISTINCT sequence) <> COUNT(*)`)
	if err != nil {
		return DoctorCheck{}, fmt.Errorf("doctor event sequences: %w", err)
	}
	return passOrFail("event_sequences", count), nil
}

func doctorBacklogState(tx *sql.Tx) (DoctorCheck, error) {
	count, err := countRows(tx, `SELECT id
		FROM backlogs
		WHERE status NOT IN ('open', 'in_progress', 'done', 'cancelled')
			OR (status IN ('done', 'cancelled') AND closed_at IS NULL)
			OR (status IN ('open', 'in_progress') AND closed_at IS NOT NULL)`)
	if err != nil {
		return DoctorCheck{}, fmt.Errorf("doctor backlog state: %w", err)
	}
	return passOrFail("backlog_state", count), nil
}

func doctorDependencySelf(tx *sql.Tx) (DoctorCheck, error) {
	count, err := countRows(tx, `SELECT backlog_id FROM backlog_dependencies WHERE backlog_id = depends_on_id`)
	if err != nil {
		return DoctorCheck{}, fmt.Errorf("doctor self dependencies: %w", err)
	}
	return passOrFail("dependency_self", count), nil
}

func doctorDependencyEpics(tx *sql.Tx) (DoctorCheck, error) {
	count, err := countRows(tx, `SELECT d.backlog_id
		FROM backlog_dependencies d
		JOIN backlogs source ON source.id = d.backlog_id
		JOIN backlogs target ON target.id = d.depends_on_id
		WHERE source.epic_id <> target.epic_id`)
	if err != nil {
		return DoctorCheck{}, fmt.Errorf("doctor dependency epics: %w", err)
	}
	return passOrFail("dependency_epics", count), nil
}

func doctorDependencyCycles(tx *sql.Tx) (DoctorCheck, error) {
	count, err := countRows(tx, `WITH RECURSIVE reachable(root, node, path, cycle) AS (
		SELECT backlog_id,
		       depends_on_id,
		       printf(',%lld,%lld,', backlog_id, depends_on_id),
		       backlog_id = depends_on_id
		FROM backlog_dependencies
		UNION ALL
		SELECT reachable.root,
		       dependency.depends_on_id,
		       reachable.path || printf('%lld,', dependency.depends_on_id),
		       instr(reachable.path, printf(',%lld,', dependency.depends_on_id)) > 0
		FROM reachable
		JOIN backlog_dependencies dependency ON dependency.backlog_id = reachable.node
		WHERE reachable.cycle = 0
	)
	SELECT DISTINCT node FROM reachable WHERE cycle = 1 ORDER BY node`)
	if err != nil {
		return DoctorCheck{}, fmt.Errorf("doctor dependency cycles: %w", err)
	}
	return passOrFail("dependency_cycles", count), nil
}

func doctorEventPayloads(tx *sql.Tx) (DoctorCheck, error) {
	rows, err := tx.Query(`SELECT event_type, payload_version, payload
		FROM backlog_events ORDER BY id`)
	if err != nil {
		return DoctorCheck{}, fmt.Errorf("doctor event payloads: %w", err)
	}
	defer rows.Close()
	issues, unknown := 0, 0
	for rows.Next() {
		var eventType, payload string
		var version int
		if err := rows.Scan(&eventType, &version, &payload); err != nil {
			return DoctorCheck{}, fmt.Errorf("scan doctor event payload: %w", err)
		}
		if !knownDoctorEventVersion(domain.EventType(eventType), version) {
			unknown++
			continue
		}
		if err := domain.ValidatePayload(domain.EventType(eventType), version, []byte(payload)); err != nil {
			issues++
		}
	}
	if err := rows.Err(); err != nil {
		return DoctorCheck{}, fmt.Errorf("read doctor event payloads: %w", err)
	}
	if issues > 0 {
		return doctorCheck("event_payloads", DoctorFail, issues, unknown), nil
	}
	if unknown > 0 {
		return doctorCheck("event_payloads", DoctorUnknown, 0, unknown), nil
	}
	return doctorCheck("event_payloads", DoctorPass, 0, 0), nil
}

func knownDoctorEventType(eventType domain.EventType) bool {
	switch eventType {
	case domain.EventCreated,
		domain.EventStatusChanged,
		domain.EventAssigned,
		domain.EventEpicChanged,
		domain.EventMetadataChanged,
		domain.EventDependencyAdded,
		domain.EventDependencyRemoved,
		domain.EventCommented,
		domain.EventCompletionEvidenceRecorded:
		return true
	default:
		return false
	}
}

func knownDoctorEventVersion(eventType domain.EventType, version int) bool {
	if version == 1 && knownDoctorEventType(eventType) {
		return true
	}
	return eventType == domain.EventStatusChanged && version == 2
}

func passOrFail(id string, issues int) DoctorCheck {
	if issues == 0 {
		return doctorCheck(id, DoctorPass, 0, 0)
	}
	return doctorCheck(id, DoctorFail, issues, 0)
}

func countRows(tx *sql.Tx, query string, args ...any) (int, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return 0, err
	}
	count := 0
	for rows.Next() {
		values := make([]any, len(columns))
		destinations := make([]any, len(columns))
		for index := range values {
			destinations[index] = &values[index]
		}
		if err := rows.Scan(destinations...); err != nil {
			return 0, err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return count, nil
}
