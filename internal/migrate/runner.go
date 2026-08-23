package migrate

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/autotaker/agent-harness-backlog/migrations"
)

var (
	// ErrChecksumMismatch means an applied migration no longer matches its embedded SQL.
	ErrChecksumMismatch = errors.New("migration checksum mismatch")
	// ErrInvalidMigration means an embedded migration has an invalid name or sequence.
	ErrInvalidMigration = errors.New("invalid migration")
)

var migrationNamePattern = regexp.MustCompile(`^(\d+)_([a-z0-9][a-z0-9_]*)\.sql$`)

// Migration is one numbered, checksum-protected SQL migration.
type Migration struct {
	Version  int64
	Name     string
	SQL      []byte
	Checksum string
}

// DefaultFS is the application's embedded migration filesystem.
var DefaultFS fs.FS = migrations.FS

// Load discovers and validates numbered SQL migrations from a filesystem.
func Load(migrationFS fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(migrationFS, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	result := make([]Migration, 0, len(entries))
	seen := make(map[int64]struct{})
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		match := migrationNamePattern.FindStringSubmatch(entry.Name())
		if match == nil {
			return nil, fmt.Errorf("%w: %s", ErrInvalidMigration, entry.Name())
		}
		version, parseErr := strconv.ParseInt(match[1], 10, 64)
		if parseErr != nil || version < 1 {
			return nil, fmt.Errorf("%w: %s has invalid version", ErrInvalidMigration, entry.Name())
		}
		if _, exists := seen[version]; exists {
			return nil, fmt.Errorf("%w: duplicate version %d", ErrInvalidMigration, version)
		}
		seen[version] = struct{}{}
		contents, readErr := fs.ReadFile(migrationFS, path.Join(".", entry.Name()))
		if readErr != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), readErr)
		}
		sum := sha256.Sum256(contents)
		result = append(result, Migration{
			Version:  version,
			Name:     strings.TrimSuffix(entry.Name(), ".sql"),
			SQL:      contents,
			Checksum: hex.EncodeToString(sum[:]),
		})
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("%w: no SQL files", ErrInvalidMigration)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Version < result[j].Version })
	for i, migration := range result {
		if i > 0 && migration.Version != result[i-1].Version+1 {
			return nil, fmt.Errorf("%w: missing version between %d and %d", ErrInvalidMigration, result[i-1].Version, migration.Version)
		}
	}
	return result, nil
}

// LatestVersion returns the highest embedded migration version.
func LatestVersion(migrationFS fs.FS) (int64, error) {
	migrations, err := Load(migrationFS)
	if err != nil {
		return 0, err
	}
	return migrations[len(migrations)-1].Version, nil
}

// Run applies all pending migrations and verifies checksums of applied ones.
func Run(ctx context.Context, db *sql.DB) error { return RunFS(ctx, db, DefaultFS) }

// RunFS applies migrations from the supplied filesystem.
func RunFS(ctx context.Context, db *sql.DB, migrationFS fs.FS) error {
	if db == nil {
		return errors.New("migration database is nil")
	}
	available, err := Load(migrationFS)
	if err != nil {
		return err
	}
	applied := make(map[int64]Migration, len(available))
	var migrationTableExists int
	if err := db.QueryRowContext(ctx, `SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations' LIMIT 1`).Scan(&migrationTableExists); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check migration table: %w", err)
	}
	if migrationTableExists != 0 {
		rows, queryErr := db.QueryContext(ctx, `SELECT version, name, checksum FROM schema_migrations ORDER BY version`)
		if queryErr != nil {
			return fmt.Errorf("read applied migrations: %w", queryErr)
		}
		defer rows.Close()
		for rows.Next() {
			var migration Migration
			if err := rows.Scan(&migration.Version, &migration.Name, &migration.Checksum); err != nil {
				return fmt.Errorf("scan applied migration: %w", err)
			}
			applied[migration.Version] = migration
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("read applied migrations: %w", err)
		}
	}
	for _, migration := range available {
		if existing, exists := applied[migration.Version]; exists {
			if existing.Name != migration.Name || existing.Checksum != migration.Checksum {
				return fmt.Errorf("%w: version %d (%s)", ErrChecksumMismatch, migration.Version, migration.Name)
			}
			continue
		}
		if err := apply(ctx, db, migration); err != nil {
			return err
		}
	}
	for version, existing := range applied {
		found := false
		for _, migration := range available {
			if migration.Version == version {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%w: applied version %d (%s) is not embedded", ErrChecksumMismatch, version, existing.Name)
		}
	}
	return nil
}

func apply(ctx context.Context, db *sql.DB, migration Migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration %s: %w", migration.Name, err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, string(migration.SQL)); err != nil {
		return fmt.Errorf("apply migration %s: %w", migration.Name, err)
	}
	appliedAt := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version, name, checksum, applied_at) VALUES (?, ?, ?, ?)`, migration.Version, migration.Name, migration.Checksum, appliedAt); err != nil {
		return fmt.Errorf("record migration %s: %w", migration.Name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %s: %w", migration.Name, err)
	}
	return nil
}
