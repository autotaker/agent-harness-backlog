package app

import (
	"context"
	"testing"
	"time"

	"github.com/autotaker/agent-harness-backlog/internal/store/sqlite"
)

func TestNewNilStorePanics(t *testing.T) {
	if panicValue := capturePanic(func() { New(nil, nil) }); panicValue == nil {
		t.Fatal("New(nil, nil) did not panic")
	}
}

func TestServiceExternalFailuresReturnErrorsWithoutPanicking(t *testing.T) {
	tests := []struct {
		name string
		call func(*Service) error
	}{
		{
			name: "invalid input",
			call: func(service *Service) error {
				_, err := service.CreateBacklog(context.Background(), CreateBacklogInput{Actor: ""})
				return err
			},
		},
		{
			name: "invalid comment input",
			call: func(service *Service) error {
				_, err := service.Comment(context.Background(), CommentInput{Actor: "worker", Body: ""})
				return err
			},
		},
	}

	store := openAppTestStore(t)
	defer store.Close()
	service := New(store, func() time.Time { return time.Date(2026, time.August, 30, 6, 45, 0, 0, time.UTC) })
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err, panicValue := callForError(tt.call, service)
			if panicValue != nil {
				t.Fatalf("unexpected panic: %v", panicValue)
			}
			if err == nil {
				t.Fatal("operation succeeded, want error")
			}
		})
	}
}

func TestServiceDatabaseAndCancellationFailuresReturnErrorsWithoutPanicking(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		store := openAppTestStore(t)
		service := New(store, nil)
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		err, panicValue := callForError(func(service *Service) error {
			_, err := service.CreateEpic(context.Background(), CreateEpicInput{Title: "Epic"})
			return err
		}, service)
		if panicValue != nil {
			t.Fatalf("unexpected panic: %v", panicValue)
		}
		if err == nil {
			t.Fatal("closed database operation succeeded")
		}
	})

	t.Run("cancelled context", func(t *testing.T) {
		store := openAppTestStore(t)
		defer store.Close()
		service := New(store, nil)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err, panicValue := callForError(func(service *Service) error {
			_, err := service.CreateEpic(ctx, CreateEpicInput{Title: "Epic"})
			return err
		}, service)
		if panicValue != nil {
			t.Fatalf("unexpected panic: %v", panicValue)
		}
		if err == nil {
			t.Fatal("cancelled operation succeeded")
		}
	})
}

func openAppTestStore(t *testing.T) *sqlite.Store {
	t.Helper()
	store, err := sqlite.OpenWriter(t.TempDir() + "/backlog.db")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(context.Background()); err != nil {
		store.Close()
		t.Fatal(err)
	}
	return store
}

func callForError(call func(*Service) error, service *Service) (err error, panicValue any) {
	defer func() { panicValue = recover() }()
	return call(service), nil
}

func capturePanic(call func()) (panicValue any) {
	defer func() { panicValue = recover() }()
	call()
	return nil
}
