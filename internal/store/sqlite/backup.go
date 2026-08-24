package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	moderncsqlite "modernc.org/sqlite"
)

var (
	// ErrBackupPathConflict means that the destination aliases the source or a
	// source-side SQLite file.
	ErrBackupPathConflict = errors.New("backup output aliases input")
	// ErrBackupOutputExists means that the destination or one of its sidecars
	// existed before the operation started.
	ErrBackupOutputExists = errors.New("backup output already exists")
	// ErrBackupOutputParent means that the destination parent is not an
	// existing directory.
	ErrBackupOutputParent = errors.New("backup output parent is not an existing directory")
)

const (
	backupPageCount = 256
	backupRetryMax  = 3
)

var backupSidecarSuffixes = []string{"-wal", "-shm", "-journal"}

// BackupResult describes the completed backup file.
type BackupResult struct {
	DB     string `json:"db"`
	Output string `json:"output"`
	Bytes  int64  `json:"bytes"`
}

// Backup copies the database through SQLite's online backup API. The store
// must be read-only so that the source cannot be changed by this operation.
func (s *Store) Backup(ctx context.Context, outputPath string) (BackupResult, error) {
	var result BackupResult
	if s == nil || s.db == nil {
		return result, errors.New("store is nil")
	}
	if !s.readOnly {
		return result, errors.New("backup requires a read-only store")
	}
	if strings.TrimSpace(outputPath) == "" {
		return result, errors.New("backup output path is empty")
	}
	if s.path == "" || s.path == ":memory:" {
		return result, errors.New("backup source path is unavailable")
	}

	sourcePath, err := absolutePath(s.path)
	if err != nil {
		return result, fmt.Errorf("resolve backup source: %w", err)
	}
	outputPath, err = absolutePath(outputPath)
	if err != nil {
		return result, fmt.Errorf("resolve backup output: %w", err)
	}
	if err := validateBackupParent(outputPath); err != nil {
		return result, err
	}

	sourcePaths := append([]string{sourcePath}, sidecarPaths(sourcePath)...)
	outputPaths := append([]string{outputPath}, sidecarPaths(outputPath)...)
	for _, source := range sourcePaths {
		for _, destination := range outputPaths {
			if equivalentPath(source, destination) {
				return result, fmt.Errorf("%w: %s and %s", ErrBackupPathConflict, source, destination)
			}
		}
	}

	for _, path := range outputPaths {
		exists, err := lstatExists(path)
		if err != nil {
			return result, fmt.Errorf("check backup output %s: %w", path, err)
		}
		if exists {
			return result, fmt.Errorf("%w: %s", ErrBackupOutputExists, path)
		}
	}

	reservations := make(map[string]backupOutputReservation, len(outputPaths))
	for _, path := range outputPaths {
		reservation, reserveErr := reserveBackupOutput(path)
		if reserveErr != nil {
			cleanupErr := cleanupBackupOutputs(reservations)
			if cleanupErr != nil {
				return result, fmt.Errorf("%w (cleanup failed: %v)", reserveErr, cleanupErr)
			}
			if errors.Is(reserveErr, os.ErrExist) {
				return result, fmt.Errorf("%w: %s", ErrBackupOutputExists, path)
			}
			return result, fmt.Errorf("reserve backup output %s: %w", path, reserveErr)
		}
		reservations[path] = reservation
	}

	cleanup := func(cause error) (BackupResult, error) {
		cleanupErr := cleanupBackupOutputs(reservations)
		if cleanupErr != nil {
			return result, fmt.Errorf("%w (cleanup failed: %v)", cause, cleanupErr)
		}
		return result, cause
	}
	fail := func(cause error) (BackupResult, error) {
		return cleanup(cause)
	}

	if err := runOnlineBackup(ctx, s.db, outputPath); err != nil {
		return fail(fmt.Errorf("run online backup: %w", err))
	}
	if err := closeBackupReservations(reservations); err != nil {
		return fail(fmt.Errorf("close backup reservations: %w", err))
	}
	if err := removeBackupReservations(reservations, outputPaths[1:]); err != nil {
		return fail(fmt.Errorf("remove backup sidecar reservations: %w", err))
	}
	if err := syncBackupOutput(outputPath); err != nil {
		return fail(err)
	}
	for _, path := range outputPaths[1:] {
		exists, checkErr := lstatExists(path)
		if checkErr != nil {
			return fail(fmt.Errorf("check completed backup sidecar %s: %w", path, checkErr))
		}
		if exists {
			return fail(fmt.Errorf("completed backup left sidecar %s", path))
		}
	}

	info, err := os.Stat(outputPath)
	if err != nil {
		return fail(fmt.Errorf("stat completed backup: %w", err))
	}
	result = BackupResult{DB: sourcePath, Output: outputPath, Bytes: info.Size()}
	return result, nil
}

func runOnlineBackup(ctx context.Context, db *sql.DB, outputPath string) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire SQLite connection: %w", err)
	}
	defer conn.Close()

	return conn.Raw(func(driverConn any) error {
		backuper, ok := driverConn.(interface {
			NewBackup(string) (*moderncsqlite.Backup, error)
		})
		if !ok {
			return fmt.Errorf("SQLite driver does not expose online backup")
		}
		backup, err := backuper.NewBackup(outputPath)
		if err != nil {
			return fmt.Errorf("initialize online backup: %w", err)
		}
		finished := false
		finish := func(cause error) error {
			if finished {
				return cause
			}
			finished = true
			finishErr := backup.Finish()
			if cause != nil && finishErr != nil {
				return fmt.Errorf("%w (finish backup: %v)", cause, finishErr)
			}
			if cause != nil {
				return cause
			}
			return finishErr
		}

		busyRetries := 0
		for {
			if err := ctx.Err(); err != nil {
				return finish(err)
			}
			more, stepErr := backup.Step(backupPageCount)
			if stepErr == nil {
				busyRetries = 0
				if !more {
					return finish(nil)
				}
				continue
			}
			if !isBusyOrLocked(stepErr) || busyRetries >= backupRetryMax {
				return finish(stepErr)
			}
			busyRetries++
			if err := waitForBackupRetry(ctx, busyRetries); err != nil {
				return finish(err)
			}
		}
	})
}

func waitForBackupRetry(ctx context.Context, attempt int) error {
	delay := time.Duration(attempt*10) * time.Millisecond
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func isBusyOrLocked(err error) bool {
	var sqliteErr *moderncsqlite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	code := sqliteErr.Code() & 0xff
	return code == 5 || code == 6
}

func syncBackupOutput(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("open backup output for sync: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync backup output: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close synced backup output: %w", err)
	}
	return nil
}

func validateBackupParent(path string) error {
	info, err := os.Stat(filepath.Dir(path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrBackupOutputParent, filepath.Dir(path))
		}
		return fmt.Errorf("check backup output parent: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: %s", ErrBackupOutputParent, filepath.Dir(path))
	}
	return nil
}

type backupOutputReservation struct {
	file *os.File
	info os.FileInfo
}

func reserveBackupOutput(path string) (backupOutputReservation, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return backupOutputReservation{}, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return backupOutputReservation{}, err
	}
	return backupOutputReservation{file: file, info: info}, nil
}

func closeBackupReservations(reservations map[string]backupOutputReservation) error {
	var failures []string
	for path, reservation := range reservations {
		if reservation.file == nil {
			continue
		}
		if err := reservation.file.Close(); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", path, err))
		}
		reservation.file = nil
		reservations[path] = reservation
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}

func cleanupBackupOutputs(reservations map[string]backupOutputReservation) error {
	var failures []string
	if closeErr := closeBackupReservations(reservations); closeErr != nil {
		failures = append(failures, closeErr.Error())
	}
	for path, reservation := range reservations {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", path, err))
			continue
		}
		if reservation.info != nil && !os.SameFile(reservation.info, info) {
			continue
		}
		if info.IsDir() {
			failures = append(failures, fmt.Sprintf("%s: path is a directory", path))
			continue
		}
		if err := os.Remove(path); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", path, err))
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}

func removeBackupReservations(reservations map[string]backupOutputReservation, paths []string) error {
	var failures []string
	for _, path := range paths {
		reservation, ok := reservations[path]
		if !ok {
			continue
		}
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", path, err))
			continue
		}
		if reservation.info != nil && !os.SameFile(reservation.info, info) {
			continue
		}
		if err := os.Remove(path); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", path, err))
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}

func sidecarPaths(path string) []string {
	paths := make([]string, 0, len(backupSidecarSuffixes))
	for _, suffix := range backupSidecarSuffixes {
		paths = append(paths, path+suffix)
	}
	return paths
}

func absolutePath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absolute), nil
}

func lstatExists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func equivalentPath(left, right string) bool {
	left = canonicalPath(left)
	right = canonicalPath(right)
	return left == right
}

func canonicalPath(path string) string {
	absolute, err := absolutePath(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		return filepath.Clean(resolved)
	}
	parent := filepath.Dir(absolute)
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		return filepath.Join(resolved, filepath.Base(absolute))
	}
	return absolute
}
