package migrate

import (
	"context"
	"testing"
)

func TestRunFSNilDatabasePanics(t *testing.T) {
	if panicValue := captureMigrationPanic(func() { _ = RunFS(context.Background(), nil, DefaultFS) }); panicValue == nil {
		t.Fatal("RunFS(nil database) did not panic")
	}
}

func captureMigrationPanic(call func()) (panicValue any) {
	defer func() { panicValue = recover() }()
	call()
	return nil
}
