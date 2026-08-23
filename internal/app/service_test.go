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
	completed, err = service.Complete(ctx, LifecycleInput{BacklogID: first.Backlog.ID, Actor: "worker", IfVersion: ptr(int64(3))})
	if err != nil {
		t.Fatal(err)
	}
	if completed.Backlog.Status != domain.StatusDone || completed.Backlog.Version != 4 {
		t.Fatalf("complete result = %#v", completed.Backlog)
	}
	available, err := service.GetBacklog(ctx, second.Backlog.ID)
	if err != nil {
		t.Fatal(err)
	}
	if available.Availability == nil || *available.Availability != domain.AvailabilityActionable {
		t.Fatalf("second availability = %v", available.Availability)
	}
	if _, err := service.Start(ctx, LifecycleInput{BacklogID: second.Backlog.ID, Actor: "worker"}); err != nil {
		t.Fatal(err)
	}
}

func ptr(value int64) *int64 { return &value }
