package app

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
)

func TestPlanBacklogUpdate(t *testing.T) {
	now := time.Date(2026, time.August, 30, 6, 45, 0, 0, time.UTC)
	tests := []struct {
		name            string
		current         domain.Backlog
		input           UpdateBacklogInput
		hasDependencies bool
		want            domain.Backlog
		wantEvents      []eventSpec
		wantErr         error
	}{
		{
			name:            "no-op ignores dependency fact",
			current:         plannerBacklog(domain.StatusOpen, nil, nil),
			input:           UpdateBacklogInput{Actor: "worker"},
			hasDependencies: true,
			want:            plannerBacklog(domain.StatusOpen, nil, nil),
			wantEvents:      []eventSpec{},
		},
		{
			name:    "title emits metadata event",
			current: plannerBacklog(domain.StatusOpen, nil, nil),
			input:   UpdateBacklogInput{Actor: "worker", Title: plannerStringPtr("Renamed")},
			want: func() domain.Backlog {
				backlog := plannerBacklog(domain.StatusOpen, nil, nil)
				backlog.Title = "Renamed"
				return backlog
			}(),
			wantEvents: []eventSpec{{Type: domain.EventMetadataChanged, Payload: domain.MetadataChangedV1{Changes: domain.MetadataChangesV1{Title: &domain.FieldChangeV1{From: "Task", To: "Renamed"}}}}},
		},
		{
			name:    "description emits metadata event",
			current: plannerBacklog(domain.StatusOpen, nil, nil),
			input:   UpdateBacklogInput{Actor: "worker", Description: plannerStringPtr("Updated description")},
			want: func() domain.Backlog {
				backlog := plannerBacklog(domain.StatusOpen, nil, nil)
				backlog.Description = "Updated description"
				return backlog
			}(),
			wantEvents: []eventSpec{{Type: domain.EventMetadataChanged, Payload: domain.MetadataChangedV1{Changes: domain.MetadataChangesV1{Description: &domain.FieldChangeV1{From: "Description", To: "Updated description"}}}}},
		},
		{
			name:    "epic move emits epic event",
			current: plannerBacklog(domain.StatusOpen, nil, nil),
			input:   UpdateBacklogInput{Actor: "worker", EpicID: plannerInt64Ptr(8)},
			want: func() domain.Backlog {
				backlog := plannerBacklog(domain.StatusOpen, nil, nil)
				backlog.EpicID = 8
				return backlog
			}(),
			wantEvents: []eventSpec{{Type: domain.EventEpicChanged, Payload: domain.EpicChangedV1{From: 7, To: 8}}},
		},
		{
			name:    "epic and metadata preserve event order",
			current: plannerBacklog(domain.StatusOpen, nil, nil),
			input:   UpdateBacklogInput{Actor: "worker", EpicID: plannerInt64Ptr(8), Title: plannerStringPtr("Renamed"), Description: plannerStringPtr("Updated description")},
			want: func() domain.Backlog {
				backlog := plannerBacklog(domain.StatusOpen, nil, nil)
				backlog.EpicID = 8
				backlog.Title = "Renamed"
				backlog.Description = "Updated description"
				return backlog
			}(),
			wantEvents: []eventSpec{
				{Type: domain.EventEpicChanged, Payload: domain.EpicChangedV1{From: 7, To: 8}},
				{Type: domain.EventMetadataChanged, Payload: domain.MetadataChangedV1{Changes: domain.MetadataChangesV1{
					Title:       &domain.FieldChangeV1{From: "Task", To: "Renamed"},
					Description: &domain.FieldChangeV1{From: "Description", To: "Updated description"},
				}}},
			},
		},
		{
			name:            "dependency blocks epic move",
			current:         plannerBacklog(domain.StatusOpen, nil, nil),
			input:           UpdateBacklogInput{Actor: "worker", EpicID: plannerInt64Ptr(8)},
			hasDependencies: true,
			wantErr:         domain.ErrInvalidInput,
		},
		{
			name:    "terminal backlog rejects epic move",
			current: plannerBacklog(domain.StatusDone, nil, plannerTimePtr(now.Add(-time.Hour))),
			input:   UpdateBacklogInput{Actor: "worker", EpicID: plannerInt64Ptr(8)},
			wantErr: domain.ErrTerminal,
		},
		{
			name:    "invalid epic id is an input error",
			current: plannerBacklog(domain.StatusOpen, nil, nil),
			input:   UpdateBacklogInput{Actor: "worker", EpicID: plannerInt64Ptr(0)},
			wantErr: domain.ErrInvalidInput,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := tt.current
			got, gotEvents, err := planBacklogUpdate(tt.current, tt.input, tt.hasDependencies, now)
			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("planBacklogUpdate() error = nil, want %v", tt.wantErr)
				}
				if tt.wantErr == domain.ErrInvalidInput && !errors.Is(err, domain.ErrInvalidInput) {
					t.Fatalf("planBacklogUpdate() error = %v, want invalid input", err)
				}
				if tt.wantErr != domain.ErrInvalidInput && !errors.Is(err, tt.wantErr) {
					t.Fatalf("planBacklogUpdate() error = %v, want %v", err, tt.wantErr)
				}
				if !reflect.DeepEqual(got, domain.Backlog{}) || gotEvents != nil {
					t.Fatalf("planBacklogUpdate() failure result = %#v, %#v; want zero/nil", got, gotEvents)
				}
			} else {
				if err != nil {
					t.Fatalf("planBacklogUpdate() unexpected error = %v", err)
				}
				want := tt.want
				want.UpdatedAt = now
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("planBacklogUpdate() backlog = %#v, want %#v", got, want)
				}
				if !reflect.DeepEqual(gotEvents, tt.wantEvents) {
					t.Fatalf("planBacklogUpdate() events = %#v, want %#v", gotEvents, tt.wantEvents)
				}
			}
			if !reflect.DeepEqual(tt.current, before) {
				t.Fatalf("planBacklogUpdate() mutated current backlog: got %#v, want %#v", tt.current, before)
			}
		})
	}
}

func plannerInt64Ptr(value int64) *int64 { return &value }
