package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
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
	if err := os.Mkdir(filepath.Join(root, ".agent"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".agent", defaultDBFilename), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	if got, want := resolveDB(""), filepath.Join(".backlog", defaultDBFilename); got != want {
		t.Fatalf("resolveDB() = %q, want %q", got, want)
	}
}

func TestResolveDBFindsCanonicalDatabaseInParent(t *testing.T) {
	root := t.TempDir()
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

	if got := resolveDB(""); got != canonical {
		t.Fatalf("resolveDB() = %q, want %q", got, canonical)
	}
}
