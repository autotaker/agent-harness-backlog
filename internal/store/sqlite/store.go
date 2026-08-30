package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/autotaker/agent-harness-backlog/internal/migrate"
	_ "modernc.org/sqlite"
)

const (
	busyTimeoutMilliseconds = 5000
)

// Store owns one SQLite database handle and its connection policy.
type Store struct {
	db       *sql.DB
	readOnly bool
	path     string
}

// OpenWriter opens a read/write SQLite database and configures writer PRAGMAs.
func OpenWriter(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("database path is empty")
	}
	if path != ":memory:" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("resolve database path: %w", err)
		}
		if parent := filepath.Dir(absolute); parent != "." {
			if err := os.MkdirAll(parent, 0o755); err != nil {
				return nil, fmt.Errorf("create database directory: %w", err)
			}
		}
		path = absolute
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open writer database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	store := &Store{db: db, path: path}
	if err := store.configureWriter(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

// OpenReadOnly opens a separate read-only connection with query_only enabled.
func OpenReadOnly(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("database path is empty")
	}
	normalizedPath := path
	dsn := path
	if path != ":memory:" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("resolve database path: %w", err)
		}
		normalizedPath = absolute
		encoded := (&url.URL{Scheme: "file", Path: absolute, RawQuery: "mode=ro"}).String()
		dsn = encoded
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open read-only database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	store := &Store{db: db, readOnly: true, path: normalizedPath}
	if err := store.configureReader(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

// DB returns the underlying database handle for narrowly scoped read operations.
func (s *Store) DB() *sql.DB {
	if s == nil {
		return nil
	}
	return s.db
}

// Close releases the database handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Migrate applies embedded migrations to a writer store.
func (s *Store) Migrate(ctx context.Context) error {
	return migrate.Run(ctx, s.requireWriter())
}

func (s *Store) configureWriter(ctx context.Context) error {
	for _, statement := range []string{
		"PRAGMA foreign_keys = ON",
		fmt.Sprintf("PRAGMA busy_timeout = %d", busyTimeoutMilliseconds),
		"PRAGMA journal_mode = WAL",
		"PRAGMA synchronous = NORMAL",
	} {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("configure writer SQLite: %w", err)
		}
	}
	return nil
}

func (s *Store) configureReader(ctx context.Context) error {
	for _, statement := range []string{
		"PRAGMA foreign_keys = ON",
		fmt.Sprintf("PRAGMA busy_timeout = %d", busyTimeoutMilliseconds),
		"PRAGMA query_only = ON",
	} {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("configure reader SQLite: %w", err)
		}
	}
	return nil
}

// WithWriteTx executes fn in a BEGIN IMMEDIATE transaction and rolls back on error.
func (s *Store) WithWriteTx(ctx context.Context, fn func(*Tx) error) error {
	db := s.requireWriter()
	if fn == nil {
		panic("sqlite: transaction callback is nil")
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire SQLite connection: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("begin immediate transaction: %w", err)
	}
	tx := &Tx{conn: conn}
	if err := fn(tx); err != nil {
		if rollbackErr := tx.rollback(ctx); rollbackErr != nil {
			return fmt.Errorf("%w (rollback failed: %v)", err, rollbackErr)
		}
		return err
	}
	if err := tx.commit(ctx); err != nil {
		_ = tx.rollback(context.Background())
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// Tx is a connection-bound SQLite write transaction.
type Tx struct {
	conn *sql.Conn
}

func (tx *Tx) commit(ctx context.Context) error {
	_, err := tx.connection().ExecContext(ctx, "COMMIT")
	return err
}

func (tx *Tx) rollback(ctx context.Context) error {
	_, err := tx.connection().ExecContext(ctx, "ROLLBACK")
	return err
}

// ExecContext executes a parameterized statement within the transaction.
func (tx *Tx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return tx.connection().ExecContext(ctx, query, args...)
}

// QueryRowContext executes a parameterized single-row query within the transaction.
func (tx *Tx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return tx.connection().QueryRowContext(ctx, query, args...)
}

// QueryContext executes a parameterized query within the transaction.
func (tx *Tx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return tx.connection().QueryContext(ctx, query, args...)
}

func (s *Store) requireDatabase() *sql.DB {
	if s == nil || s.db == nil {
		panic("sqlite: store handle is nil")
	}
	return s.db
}

func (s *Store) requireWriter() *sql.DB {
	db := s.requireDatabase()
	if s.readOnly {
		panic("sqlite: writer operation on read-only store")
	}
	return db
}

func (s *Store) requireReader() *sql.DB {
	db := s.requireDatabase()
	if !s.readOnly {
		panic("sqlite: reader operation on writer store")
	}
	return db
}

func (tx *Tx) connection() *sql.Conn {
	if tx == nil || tx.conn == nil {
		panic("sqlite: transaction connection is nil")
	}
	return tx.conn
}
