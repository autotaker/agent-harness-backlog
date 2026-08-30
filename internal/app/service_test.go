package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
	"github.com/autotaker/agent-harness-backlog/internal/store/sqlite"
)

func TestServiceLifecycleAndDependency(t *testing.T) {
	store, err := sqlite.OpenWriter(t.TempDir() + "/backlog.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.August, 23, 0, 42, 31, 123000000, time.UTC)
	service := New(store, func() time.Time { return now })
	ctx := context.Background()
	epic, err := service.CreateEpic(ctx, CreateEpicInput{Title: "Epic"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := service.CreateBacklog(ctx, CreateBacklogInput{EpicID: epic.ID, Title: "first", Actor: "worker"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.CreateBacklog(ctx, CreateBacklogInput{EpicID: epic.ID, Title: "second", Actor: "worker"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddDependency(ctx, DependencyInput{BacklogID: second.Backlog.ID, DependsOnID: first.Backlog.ID, Actor: "worker"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Start(ctx, LifecycleInput{BacklogID: second.Backlog.ID, Actor: "worker"}); !errors.Is(err, domain.ErrDependenciesUnsatisfied) {
		t.Fatalf("start blocked error = %v", err)
	}
	completed, err := service.Start(ctx, LifecycleInput{BacklogID: first.Backlog.ID, Actor: "worker"})
	if err != nil {
		t.Fatal(err)
	}
	if len(completed.Events) != 2 || completed.Events[0].EventType != domain.EventAssigned || completed.Events[1].EventType != domain.EventStatusChanged {
		t.Fatalf("start events = %#v", completed.Events)
	}
	if _, err = service.Complete(ctx, LifecycleInput{BacklogID: first.Backlog.ID, Actor: "worker", IfVersion: ptr(int64(3))}); !errors.Is(err, ErrCommitEvidenceRequired) {
		t.Fatalf("complete error = %v, want ErrCommitEvidenceRequired", err)
	}
	current, err := service.GetBacklog(ctx, first.Backlog.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Status != domain.StatusInProgress || current.Version != 3 {
		t.Fatalf("rejected complete changed backlog = %#v", current)
	}
	available, err := service.GetBacklog(ctx, second.Backlog.ID)
	if err != nil {
		t.Fatal(err)
	}
	if available.Availability == nil || *available.Availability != domain.AvailabilityBlocked {
		t.Fatalf("second availability = %v", available.Availability)
	}
}

func ptr(value int64) *int64 { return &value }
