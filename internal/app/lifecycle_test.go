package app

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
)

func TestPlanLifecycle(t *testing.T) {
	now := time.Date(2026, time.August, 30, 6, 15, 0, 0, time.UTC)
	oldClosedAt := time.Date(2026, time.August, 29, 6, 15, 0, 0, time.UTC)
	reason := "ready for review"

	tests := []struct {
		name          string
		current       domain.Backlog
		input         LifecycleInput
		action        domain.LifecycleAction
		blocked       bool
		wantStatus    domain.Status
		wantAssignee  *string
		wantClosedAt  *time.Time
		wantEventSpec []eventSpec
		wantErr       error
	}{
		{
			name:         "start auto assigns and emits assignment first",
			current:      plannerBacklog(domain.StatusOpen, nil, nil),
			input:        LifecycleInput{Actor: "worker", Reason: &reason},
			action:       domain.ActionStart,
			wantStatus:   domain.StatusInProgress,
			wantAssignee: plannerStringPtr("worker"),
			wantEventSpec: []eventSpec{
				{Type: domain.EventAssigned, Payload: domain.AssignedV1{From: nil, To: plannerStringPtr("worker")}},
				{Type: domain.EventStatusChanged, Payload: domain.StatusChangedV1{From: domain.StatusOpen, To: domain.StatusInProgress, Reason: &reason}},
			},
		},
		{
			name:         "start keeps matching assignee",
			current:      plannerBacklog(domain.StatusOpen, plannerStringPtr("worker"), nil),
			input:        LifecycleInput{Actor: "worker"},
			action:       domain.ActionStart,
			wantStatus:   domain.StatusInProgress,
			wantAssignee: plannerStringPtr("worker"),
			wantEventSpec: []eventSpec{
				{Type: domain.EventStatusChanged, Payload: domain.StatusChangedV1{From: domain.StatusOpen, To: domain.StatusInProgress}},
			},
		},
		{
			name:    "start rejects blocked backlog",
			current: plannerBacklog(domain.StatusOpen, nil, nil),
			input:   LifecycleInput{Actor: "worker"},
			action:  domain.ActionStart,
			blocked: true,
			wantErr: domain.ErrDependenciesUnsatisfied,
		},
		{
			name:    "start rejects assignee conflict",
			current: plannerBacklog(domain.StatusOpen, plannerStringPtr("other"), nil),
			input:   LifecycleInput{Actor: "worker"},
			action:  domain.ActionStart,
			wantErr: domain.ErrAssigneeConflict,
		},
		{
			name:         "release keeps assignee by default",
			current:      plannerBacklog(domain.StatusInProgress, plannerStringPtr("worker"), nil),
			input:        LifecycleInput{Actor: "worker"},
			action:       domain.ActionRelease,
			wantStatus:   domain.StatusOpen,
			wantAssignee: plannerStringPtr("worker"),
			wantEventSpec: []eventSpec{
				{Type: domain.EventStatusChanged, Payload: domain.StatusChangedV1{From: domain.StatusInProgress, To: domain.StatusOpen}},
			},
		},
		{
			name:       "release with unassign emits status first",
			current:    plannerBacklog(domain.StatusInProgress, plannerStringPtr("worker"), nil),
			input:      LifecycleInput{Actor: "worker", Unassign: true},
			action:     domain.ActionRelease,
			wantStatus: domain.StatusOpen,
			wantEventSpec: []eventSpec{
				{Type: domain.EventStatusChanged, Payload: domain.StatusChangedV1{From: domain.StatusInProgress, To: domain.StatusOpen}},
				{Type: domain.EventAssigned, Payload: domain.AssignedV1{From: plannerStringPtr("worker"), To: nil}},
			},
		},
		{
			name:         "complete closes at planner time",
			current:      plannerBacklog(domain.StatusInProgress, plannerStringPtr("worker"), nil),
			input:        LifecycleInput{Actor: "worker", Reason: &reason},
			action:       domain.ActionComplete,
			wantStatus:   domain.StatusDone,
			wantAssignee: plannerStringPtr("worker"),
			wantClosedAt: plannerTimePtr(now),
			wantEventSpec: []eventSpec{
				{Type: domain.EventStatusChanged, Payload: domain.StatusChangedV1{From: domain.StatusInProgress, To: domain.StatusDone, Reason: &reason}},
			},
		},
		{
			name:         "cancel closes open backlog",
			current:      plannerBacklog(domain.StatusOpen, nil, nil),
			input:        LifecycleInput{Actor: "worker"},
			action:       domain.ActionCancel,
			wantStatus:   domain.StatusCancelled,
			wantClosedAt: plannerTimePtr(now),
			wantEventSpec: []eventSpec{
				{Type: domain.EventStatusChanged, Payload: domain.StatusChangedV1{From: domain.StatusOpen, To: domain.StatusCancelled}},
			},
		},
		{
			name:         "reopen clears closed at",
			current:      plannerBacklog(domain.StatusDone, plannerStringPtr("worker"), &oldClosedAt),
			input:        LifecycleInput{Actor: "worker"},
			action:       domain.ActionReopen,
			wantStatus:   domain.StatusOpen,
			wantAssignee: plannerStringPtr("worker"),
			wantEventSpec: []eventSpec{
				{Type: domain.EventStatusChanged, Payload: domain.StatusChangedV1{From: domain.StatusDone, To: domain.StatusOpen}},
			},
		},
		{
			name:    "invalid transition returns domain error",
			current: plannerBacklog(domain.StatusDone, nil, &oldClosedAt),
			input:   LifecycleInput{Actor: "worker"},
			action:  domain.ActionComplete,
			wantErr: domain.ErrInvalidTransition,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := tt.current
			got, specs, err := planLifecycle(tt.current, tt.input, tt.action, tt.blocked, now)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("planLifecycle() error = %v, want %v", err, tt.wantErr)
				}
				if !reflect.DeepEqual(got, domain.Backlog{}) {
					t.Fatalf("planLifecycle() backlog = %#v, want zero backlog", got)
				}
				if specs != nil {
					t.Fatalf("planLifecycle() specs = %#v, want nil", specs)
				}
			} else {
				if err != nil {
					t.Fatalf("planLifecycle() unexpected error = %v", err)
				}
				want := tt.current
				want.Status = tt.wantStatus
				want.Assignee = tt.wantAssignee
				want.ClosedAt = tt.wantClosedAt
				want.UpdatedAt = now
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("planLifecycle() backlog = %#v, want %#v", got, want)
				}
				if !reflect.DeepEqual(specs, tt.wantEventSpec) {
					t.Fatalf("planLifecycle() specs = %#v, want %#v", specs, tt.wantEventSpec)
				}
			}
			if !reflect.DeepEqual(tt.current, before) {
				t.Fatalf("planLifecycle() mutated current backlog: got %#v, want %#v", tt.current, before)
			}
			again, againSpecs, againErr := planLifecycle(tt.current, tt.input, tt.action, tt.blocked, now)
			if !reflect.DeepEqual(again, got) || !reflect.DeepEqual(againSpecs, specs) || !errors.Is(againErr, err) {
				t.Fatalf("planLifecycle() is not deterministic: first=(%#v, %#v, %v), second=(%#v, %#v, %v)", got, specs, err, again, againSpecs, againErr)
			}
		})
	}
}

func plannerBacklog(status domain.Status, assignee *string, closedAt *time.Time) domain.Backlog {
	return domain.Backlog{
		ID:          42,
		EpicID:      7,
		EpicTitle:   "Epic",
		Title:       "Task",
		Description: "Description",
		Status:      status,
		CreatedBy:   "creator",
		Assignee:    assignee,
		Version:     3,
		CreatedAt:   time.Date(2026, time.August, 28, 6, 15, 0, 0, time.UTC),
		UpdatedAt:   time.Date(2026, time.August, 29, 6, 15, 0, 0, time.UTC),
		ClosedAt:    closedAt,
	}
}

func plannerStringPtr(value string) *string { return &value }

func plannerTimePtr(value time.Time) *time.Time { return &value }
