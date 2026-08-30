package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupUsesOnlineSnapshotAndDoctorPasses(t *testing.T) {
	root := t.TempDir()
	sourcePath := filepath.Join(root, "source.db")
	writer, err := OpenWriter(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Migrate(context.Background()); err != nil {
		writer.Close()
		t.Fatal(err)
	}
	if _, err := writer.DB().Exec(`INSERT INTO epics(id, title, created_at, updated_at) VALUES (1, 'Epic', ?, ?)`, timestampForTest(), timestampForTest()); err != nil {
		writer.Close()
		t.Fatal(err)
	}
	defer writer.Close()

	reader, err := OpenReadOnly(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	outputPath := filepath.Join(root, "backup.db")
	result, err := reader.Backup(context.Background(), outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if result.DB != sourcePath || result.Output != outputPath || result.Bytes <= 0 {
		t.Fatalf("backup result = %#v", result)
	}
	if info, err := os.Stat(outputPath); err != nil {
		t.Fatal(err)
	} else if info.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode = %o, want 600", info.Mode().Perm())
	}

	backup, err := OpenReadOnly(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	var count int
	if err := backup.DB().QueryRow(`SELECT COUNT(*) FROM epics`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("backup epic count = %d, want 1", count)
	}
	report, err := backup.Doctor(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != DoctorPass || len(report.Checks) != 10 {
		t.Fatalf("backup doctor report = %#v", report)
	}
}

func TestBackupIncludesCommittedWalWhileWriterRemainsLive(t *testing.T) {
	root := t.TempDir()
	sourcePath := filepath.Join(root, "wal-source.db")
	writer := openMigratedStore(t, sourcePath)
	defer writer.Close()
	if _, err := writer.DB().Exec(`PRAGMA wal_autocheckpoint = 0`); err != nil {
		t.Fatal(err)
	}
	now := timestampForTest()
	for id := int64(1); id <= 32; id++ {
		if _, err := writer.DB().Exec(`INSERT INTO epics(id, title, created_at, updated_at) VALUES (?, ?, ?, ?)`, id, "Epic", now, now); err != nil {
			t.Fatal(err)
		}
	}
	walPath := sourcePath + "-wal"
	if _, err := os.Stat(walPath); err != nil {
		t.Fatalf("WAL was not created: %v", err)
	}
	before, err := os.Stat(walPath)
	if err != nil {
		t.Fatal(err)
	}
	transaction, err := writer.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transaction.Exec(`INSERT INTO epics(id, title, created_at, updated_at) VALUES (100, 'Uncommitted', ?, ?)`, now, now); err != nil {
		if rollbackErr := transaction.Rollback(); rollbackErr != nil {
			t.Fatalf("rollback: %v", rollbackErr)
		}
		t.Fatal(err)
	}

	reader, err := OpenReadOnly(sourcePath)
	if err != nil {
		if rollbackErr := transaction.Rollback(); rollbackErr != nil {
			t.Fatalf("rollback: %v", rollbackErr)
		}
		t.Fatal(err)
	}
	outputPath := filepath.Join(root, "wal-backup.db")
	_, backupErr := reader.Backup(context.Background(), outputPath)
	reader.Close()
	if err := transaction.Rollback(); err != nil {
		t.Fatal(err)
	}
	if backupErr != nil {
		t.Fatal(backupErr)
	}

	backup, err := OpenReadOnly(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	var count int
	if err := backup.DB().QueryRow(`SELECT COUNT(*) FROM epics`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 32 {
		t.Fatalf("backup committed row count = %d, want 32", count)
	}
	after, err := os.Stat(walPath)
	if err != nil {
		t.Fatal(err)
	}
	if before.Size() != after.Size() {
		t.Fatalf("source WAL size changed from %d to %d", before.Size(), after.Size())
	}
}

func TestBackupProtectsDestinationAndAliases(t *testing.T) {
	root := t.TempDir()
	sourcePath := filepath.Join(root, "source.db")
	writer := openMigratedStore(t, sourcePath)
	defer writer.Close()
	reader, err := OpenReadOnly(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	existing := filepath.Join(root, "existing.db")
	const sentinel = "keep this backup"
	if err := os.WriteFile(existing, []byte(sentinel), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Backup(context.Background(), existing); !errors.Is(err, ErrBackupOutputExists) {
		t.Fatalf("existing output error = %v, want ErrBackupOutputExists", err)
	}
	if got, err := os.ReadFile(existing); err != nil {
		t.Fatal(err)
	} else if string(got) != sentinel {
		t.Fatalf("existing output changed to %q", got)
	}

	if _, err := reader.Backup(context.Background(), sourcePath); !errors.Is(err, ErrBackupPathConflict) {
		t.Fatalf("source alias error = %v, want ErrBackupPathConflict", err)
	}

	sidecarOutput := filepath.Join(root, "sidecar.db")
	if err := os.WriteFile(sidecarOutput+"-wal", []byte("sidecar"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Backup(context.Background(), sidecarOutput); !errors.Is(err, ErrBackupOutputExists) {
		t.Fatalf("sidecar output error = %v, want ErrBackupOutputExists", err)
	}

	missingParent := filepath.Join(root, "missing", "backup.db")
	if _, err := reader.Backup(context.Background(), missingParent); !errors.Is(err, ErrBackupOutputParent) {
		t.Fatalf("missing parent error = %v, want ErrBackupOutputParent", err)
	}
}

func TestBackupCancellationCleansReservedOutput(t *testing.T) {
	root := t.TempDir()
	sourcePath := filepath.Join(root, "source.db")
	writer := openMigratedStore(t, sourcePath)
	defer writer.Close()
	reader, err := OpenReadOnly(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	outputPath := filepath.Join(root, "cancelled.db")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := reader.Backup(ctx, outputPath); err == nil {
		t.Fatal("cancelled backup succeeded")
	}
	if _, err := os.Lstat(outputPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled output stat error = %v, want not exist", err)
	}
}

func TestBackupCleanupPreservesConcurrentlyCreatedSidecar(t *testing.T) {
	root := t.TempDir()
	mainPath := filepath.Join(root, "backup.db")
	sidecarPath := mainPath + "-wal"
	mainReservation, err := reserveBackupOutput(mainPath)
	if err != nil {
		t.Fatal(err)
	}
	sidecarReservation, err := reserveBackupOutput(sidecarPath)
	if err != nil {
		_ = mainReservation.file.Close()
		_ = os.Remove(mainPath)
		t.Fatal(err)
	}
	reservations := map[string]backupOutputReservation{
		mainPath:    mainReservation,
		sidecarPath: sidecarReservation,
	}
	if err := closeBackupReservations(reservations); err != nil {
		t.Fatal(err)
	}
	const sentinel = "created by another process"
	// Allocate the replacement while the reserved file still exists so the
	// filesystem cannot reuse its identity after the reservation is removed.
	replacement, err := os.CreateTemp(root, "backup-sidecar-replacement-*")
	if err != nil {
		t.Fatal(err)
	}
	replacementPath := replacement.Name()
	if _, err := replacement.WriteString(sentinel); err != nil {
		_ = replacement.Close()
		t.Fatal(err)
	}
	if err := replacement.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(sidecarPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacementPath, sidecarPath); err != nil {
		t.Fatal(err)
	}

	if err := cleanupBackupOutputs(reservations); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mainPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("owned main output = %v, want not exist", err)
	}
	content, err := os.ReadFile(sidecarPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != sentinel {
		t.Fatalf("concurrent sidecar = %q, want %q", content, sentinel)
	}
}

func TestDoctorCountsUnknownEventWithoutInterpretingPayload(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "doctor.db")
	writer := openMigratedStore(t, path)
	defer writer.Close()
	now := timestampForTest()
	if _, err := writer.DB().Exec(`INSERT INTO epics(id, title, created_at, updated_at) VALUES (1, 'Epic', ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.DB().Exec(`INSERT INTO backlogs(id, epic_id, title, description, status, created_by, version, created_at, updated_at, closed_at) VALUES (1, 1, 'Backlog', '', 'open', 'worker', 1, ?, ?, NULL)`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.DB().Exec(`INSERT INTO backlog_events(backlog_id, sequence, event_type, payload_version, actor, occurred_at, payload) VALUES (1, 1, 'future_event', 99, 'worker', ?, ?)`, now, `{"future":true}`); err != nil {
		t.Fatal(err)
	}

	reader, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	report, err := reader.Doctor(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != DoctorUnknown {
		t.Fatalf("doctor status = %s, want unknown", report.Status)
	}
	check := report.Checks[9]
	if check.ID != "event_payloads" || check.Status != DoctorUnknown || check.Issues == nil || *check.Issues != 0 || check.Unknown == nil || *check.Unknown != 1 {
		t.Fatalf("event payload check = %#v", check)
	}
	for index, check := range report.Checks {
		if check.ID != doctorCheckIDs[index] {
			t.Fatalf("check %d id = %q, want %q", index, check.ID, doctorCheckIDs[index])
		}
	}
}

func TestDoctorRecognizesCompletionEvidencePayload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doctor-evidence.db")
	writer := openMigratedStore(t, path)
	defer writer.Close()
	now := timestampForTest()
	if _, err := writer.DB().Exec(`INSERT INTO epics(id, title, created_at, updated_at) VALUES (1, 'Epic', ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.DB().Exec(`INSERT INTO backlogs(id, epic_id, title, description, status, created_by, version, created_at, updated_at, closed_at) VALUES (1, 1, 'Backlog', '', 'open', 'worker', 1, ?, ?, NULL)`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.DB().Exec(`INSERT INTO backlog_events(backlog_id, sequence, event_type, payload_version, actor, occurred_at, payload) VALUES (1, 1, 'completion_evidence_recorded', 1, 'worker', ?, ?)`, now, `{"kind":"none","reason":"qa"}`); err != nil {
		t.Fatal(err)
	}

	reader, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	report, err := reader.Doctor(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != DoctorPass {
		t.Fatalf("doctor status = %s, want pass", report.Status)
	}
	check := report.Checks[9]
	if check.ID != "event_payloads" || check.Status != DoctorPass || check.Issues == nil || *check.Issues != 0 || check.Unknown == nil || *check.Unknown != 0 {
		t.Fatalf("event payload check = %#v", check)
	}
}

func TestDoctorReportsCorruptFileShape(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-a-database.db")
	if err := os.WriteFile(path, []byte("not sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := NewCorruptDoctorReport(path)
	if report.Status != DoctorFail || report.Checks[0].Status != DoctorFail || report.Checks[0].Issues == nil || *report.Checks[0].Issues != 1 {
		t.Fatalf("corrupt report = %#v", report)
	}
	for _, check := range report.Checks[1:] {
		if check.Status != DoctorSkipped || check.Issues != nil || check.Unknown != nil {
			t.Fatalf("corrupt follow-up check = %#v", check)
		}
	}
}

func openMigratedStore(t *testing.T, path string) *Store {
	t.Helper()
	store, err := OpenWriter(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(context.Background()); err != nil {
		store.Close()
		t.Fatal(err)
	}
	return store
}

func timestampForTest() string {
	return time.Date(2026, time.August, 24, 0, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
}
