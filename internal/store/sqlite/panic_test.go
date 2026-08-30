package sqlite

import (
	"context"
	"testing"
)

func TestStoreModeAndHandleMisusePanics(t *testing.T) {
	writer := openMigratedStore(t, t.TempDir()+"/writer.db")
	defer writer.Close()
	readerPath := t.TempDir() + "/reader.db"
	readerWriter := openMigratedStore(t, readerPath)
	reader, err := OpenReadOnly(readerPath)
	if err != nil {
		readerWriter.Close()
		t.Fatal(err)
	}
	defer reader.Close()
	defer readerWriter.Close()

	tests := []struct {
		name string
		call func()
	}{
		{name: "query through writer", call: func() { _, _ = writer.Query(context.Background(), "SELECT 1", QueryOptions{}) }},
		{name: "backup through writer", call: func() { _, _ = writer.Backup(context.Background(), "") }},
		{name: "doctor through writer", call: func() { _, _ = writer.Doctor(context.Background()) }},
		{name: "migrate through reader", call: func() { _ = reader.Migrate(context.Background()) }},
		{name: "write transaction through reader", call: func() { _ = reader.WithWriteTx(context.Background(), func(*Tx) error { return nil }) }},
		{name: "nil writer callback", call: func() { _ = writer.WithWriteTx(context.Background(), nil) }},
		{name: "nil transaction connection", call: func() { _, _ = (&Tx{}).ExecContext(context.Background(), "SELECT 1") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if panicValue := captureStorePanic(tt.call); panicValue == nil {
				t.Fatal("operation did not panic")
			}
		})
	}
}

func TestStoreExternalFailuresReturnErrorsWithoutPanicking(t *testing.T) {
	path := t.TempDir() + "/store.db"
	writer := openMigratedStore(t, path)
	reader, err := OpenReadOnly(path)
	if err != nil {
		writer.Close()
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name string
		call func() error
	}{
		{name: "invalid query", call: func() error { _, err := reader.Query(context.Background(), "", QueryOptions{}); return err }},
		{name: "cancelled query", call: func() error { _, err := reader.Query(ctx, "SELECT 1", QueryOptions{}); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err, panicValue := callStoreForError(tt.call)
			if panicValue != nil {
				t.Fatalf("unexpected panic: %v", panicValue)
			}
			if err == nil {
				t.Fatal("operation succeeded, want error")
			}
		})
	}
}

func captureStorePanic(call func()) (panicValue any) {
	defer func() { panicValue = recover() }()
	call()
	return nil
}

func callStoreForError(call func() error) (err error, panicValue any) {
	defer func() { panicValue = recover() }()
	return call(), nil
}
