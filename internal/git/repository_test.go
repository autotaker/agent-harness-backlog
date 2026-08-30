package git

import (
	"reflect"
	"testing"
)

func TestParseStatusPathsIncludesRenameEndpointsAndUntrackedPaths(t *testing.T) {
	output := []byte("R  old name.txt\x00new name.txt\x00 D deleted.txt\x00?? untracked.txt\x00")
	want := []string{"deleted.txt", "new name.txt", "old name.txt", "untracked.txt"}
	if got := parseStatusPaths(output); !reflect.DeepEqual(got, want) {
		t.Fatalf("parseStatusPaths() = %#v, want %#v", got, want)
	}
}

func TestSortedUniqueNULPathsSortsAndDeduplicates(t *testing.T) {
	output := []byte("z.txt\x00a.txt\x00z.txt\x00\x00")
	want := []string{"a.txt", "z.txt"}
	if got := sortedUniqueNULPaths(output); !reflect.DeepEqual(got, want) {
		t.Fatalf("sortedUniqueNULPaths() = %#v, want %#v", got, want)
	}
}

func TestGitPathParsersRejectMalformedOutput(t *testing.T) {
	if _, err := sortedUniqueNULPathsChecked([]byte("path.txt")); err == nil {
		t.Fatalf("sortedUniqueNULPathsChecked() error = %v, want an error", err)
	}
	if _, err := parseStatusPathsChecked([]byte("?? path.txt")); err == nil {
		t.Fatal("parseStatusPathsChecked() error = nil, want an error")
	}
}
