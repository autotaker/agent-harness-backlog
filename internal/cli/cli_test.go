package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/autotaker/agent-harness-backlog/internal/store/sqlite"
)

func TestRunInitCreatesCanonicalDatabaseByDefault(t *testing.T) {
	root := t.TempDir()
	var stdout, stderr bytes.Buffer

	if err := Run([]string{"init", "--root", root}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, defaultDBDir, defaultDBFilename) + "\n"
	if stdout.String() != want {
		t.Fatalf("init output = %q, want %q", stdout.String(), want)
	}
	if _, err := os.Stat(filepath.Join(root, defaultDBDir, defaultDBFilename)); err != nil {
		t.Fatalf("canonical database was not created: %v", err)
	}
}

func TestResolveDBDoesNotUseLegacyDatabase(t *testing.T) {
	root := t.TempDir()
	t.Setenv("BACKLOG_DB", "")
	if err := os.Mkdir(filepath.Join(root, ".agent"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".agent", defaultDBFilename), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	if _, err := resolveDB(""); !errors.Is(err, errDatabaseNotInitialized) {
		t.Fatalf("resolveDB() error = %v, want errDatabaseNotInitialized", err)
	}
}

func TestResolveDBFindsCanonicalDatabaseInParent(t *testing.T) {
	root := t.TempDir()
	t.Setenv("BACKLOG_DB", "")
	if err := os.Mkdir(filepath.Join(root, ".backlog"), 0o700); err != nil {
		t.Fatal(err)
	}
	canonical := filepath.Join(root, ".backlog", "backlog.db")
	if err := os.WriteFile(canonical, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(root, "nested")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(child)

	got, err := resolveDB("")
	if err != nil {
		t.Fatalf("resolveDB() error = %v", err)
	}
	if got != canonical {
		t.Fatalf("resolveDB() = %q, want %q", got, canonical)
	}
}

func TestDatabaseCandidatesPreserveResolutionOrder(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "nested", "child")

	if got, want := databaseCandidates("explicit.db", "environment.db", cwd), []string{"explicit.db"}; !equalStrings(got, want) {
		t.Fatalf("explicit candidates = %#v, want %#v", got, want)
	}
	if got, want := databaseCandidates("", "environment.db", cwd), []string{"environment.db"}; !equalStrings(got, want) {
		t.Fatalf("environment candidates = %#v, want %#v", got, want)
	}

	got := databaseCandidates("", "", cwd)
	want := []string{
		defaultDBPath(cwd),
		defaultDBPath(filepath.Dir(cwd)),
		defaultDBPath(filepath.Dir(filepath.Dir(cwd))),
	}
	if len(got) < len(want) || !equalStrings(got[:len(want)], want) {
		t.Fatalf("parent candidates = %#v, want prefix %#v", got, want)
	}
}

func TestResolveDBReturnsStatDiscoveryErrors(t *testing.T) {
	root := t.TempDir()
	t.Setenv("BACKLOG_DB", "")
	if err := os.WriteFile(filepath.Join(root, defaultDBDir), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	_, err := resolveDB("")
	if err == nil {
		t.Fatal("resolveDB() error = nil, want stat discovery error")
	}
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) {
		t.Fatalf("resolveDB() error = %v, want wrapped *os.PathError", err)
	}
}

func TestOpenServiceReadOnlyConfiguresQueryOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), defaultDBFilename)
	writer, err := sqlite.OpenWriter(path)
	if err != nil {
		t.Fatalf("OpenWriter() error = %v", err)
	}
	if err := writer.Migrate(context.Background()); err != nil {
		_ = writer.Close()
		t.Fatalf("Migrate() error = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("writer Close() error = %v", err)
	}

	store, _, closeFn, err := openService(config{db: path}, true)
	if err != nil {
		t.Fatalf("openService(readOnly) error = %v", err)
	}
	defer closeFn()

	var queryOnly int
	if err := store.DB().QueryRow("PRAGMA query_only").Scan(&queryOnly); err != nil {
		t.Fatalf("query_only scan error = %v", err)
	}
	if queryOnly != 1 {
		t.Fatalf("query_only = %d, want 1", queryOnly)
	}
}

func TestMaterializedRowsPanicsOnProtocolMisuse(t *testing.T) {
	tests := map[string]func(){
		"without current row": func() {
			_ = (&materializedRows{data: [][]any{{int64(1)}}}).Scan()
		},
		"column count mismatch": func() {
			rows := &materializedRows{columns: []string{"id"}, data: [][]any{{int64(1)}}}
			rows.Next()
			_ = rows.Scan()
		},
		"destination type mismatch": func() {
			rows := &materializedRows{columns: []string{"id"}, data: [][]any{{int64(1)}}}
			rows.Next()
			_ = rows.Scan(new(int))
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			assertCLIPanics(t, test)
		})
	}
}

func assertCLIPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("function did not panic")
		}
	}()
	fn()
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
