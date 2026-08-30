package app

import (
	"context"
	"fmt"
	"time"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
	gitboundary "github.com/autotaker/agent-harness-backlog/internal/git"
	"github.com/autotaker/agent-harness-backlog/internal/store/sqlite"
)

// Backup creates a consistent online backup of the service database.
func (s *Service) Backup(ctx context.Context, outputPath string) (sqlite.BackupResult, error) {
	return s.Store.Backup(ctx, outputPath)
}

// Doctor checks the service database using one read-only snapshot.
func (s *Service) Doctor(ctx context.Context) (sqlite.DoctorReport, error) {
	return s.Store.Doctor(ctx)
}

// CreateEpic creates an Epic.
func (s *Service) CreateEpic(ctx context.Context, input CreateEpicInput) (domain.Epic, error) {
	now := s.now()
	epic := domain.Epic{Title: input.Title, ShortDescription: input.ShortDescription, CreatedAt: now, UpdatedAt: now}
	returnEpic := domain.Epic{}
	err := s.Store.WithWriteTx(ctx, func(tx *sqlite.Tx) error {
		created, err := tx.CreateEpic(ctx, epic)
		returnEpic = created
		return err
	})
	return returnEpic, err
}

// GetEpic returns one Epic.
func (s *Service) GetEpic(ctx context.Context, epicID int64) (domain.Epic, error) {
	return s.Store.GetEpic(ctx, epicID)
}

// ListEpics returns all Epics.
func (s *Service) ListEpics(ctx context.Context) ([]domain.Epic, error) {
	return s.Store.ListEpics(ctx)
}

// UpdateEpic updates Epic metadata without changing its derived state.
func (s *Service) UpdateEpic(ctx context.Context, epicID int64, input UpdateEpicInput) (domain.Epic, error) {
	var updated domain.Epic
	err := s.Store.WithWriteTx(ctx, func(tx *sqlite.Tx) error {
		current, err := tx.GetEpicTx(ctx, epicID)
		if err != nil {
			return err
		}
		title := current.Title
		if input.Title != nil {
			title = *input.Title
		}
		shortDescription := current.ShortDescription
		if input.ShortDescriptionProvided {
			shortDescription = input.ShortDescription
		}
		if title == current.Title && equalOptionalString(shortDescription, current.ShortDescription) {
			updated = current
			return nil
		}
		updated, err = tx.UpdateEpic(ctx, epicID, title, shortDescription, s.now())
		return err
	})
	return updated, err
}

// CreateBacklog creates an open Backlog and its sequence-one created event.
func (s *Service) CreateBacklog(ctx context.Context, input CreateBacklogInput) (MutationResult, error) {
	var result MutationResult
	if err := validateActor(input.Actor); err != nil {
		return result, err
	}
	if input.Assignee != nil {
		if err := domain.ValidateActor("assignee", *input.Assignee); err != nil {
			return result, err
		}
	}
	now := s.now()
	err := s.write(ctx, func(tx *sqlite.Tx) error {
		if _, err := tx.GetEpicTx(ctx, input.EpicID); err != nil {
			return err
		}
		backlog, err := tx.CreateBacklog(ctx, domain.Backlog{EpicID: input.EpicID, Title: input.Title, Description: input.Description, Status: domain.StatusOpen, CreatedBy: input.Actor, Assignee: input.Assignee, Version: 1, CreatedAt: now, UpdatedAt: now})
		if err != nil {
			return err
		}
		payload := domain.CreatedV1{EpicID: backlog.EpicID, Title: backlog.Title, Description: backlog.Description, Status: backlog.Status, Assignee: backlog.Assignee}
		event := mustNewEvent(backlog.ID, 1, domain.EventCreated, input.Actor, now, payload)
		event, err = tx.InsertEvent(ctx, event)
		if err != nil {
			return err
		}
		result.Backlog = backlog
		result.Events = []domain.Event{event}
		return nil
	})
	return result, err
}

// GetBacklog returns one Backlog with derived availability.
func (s *Service) GetBacklog(ctx context.Context, backlogID int64) (domain.Backlog, error) {
	return s.Store.GetBacklog(ctx, backlogID)
}

// ListBacklogs returns Backlogs matching a store-level filter.
func (s *Service) ListBacklogs(ctx context.Context, filter sqlite.BacklogFilter) ([]domain.Backlog, error) {
	return s.Store.ListBacklogs(ctx, filter)
}

// UpdateBacklog changes title, description, Epic, or a combination of those fields.
func (s *Service) UpdateBacklog(ctx context.Context, input UpdateBacklogInput) (MutationResult, error) {
	var result MutationResult
	if err := validateActor(input.Actor); err != nil {
		return result, err
	}
	result, err := s.mutateBacklog(ctx, input.BacklogID, input.IfVersion, input.Actor, func(tx *sqlite.Tx, current domain.Backlog, now time.Time) (domain.Backlog, []eventSpec, error) {
		if err := validateBacklogEpicChange(current, input); err != nil {
			return domain.Backlog{}, nil, err
		}
		if input.EpicID != nil && *input.EpicID != current.EpicID {
			if _, err := tx.GetEpicTx(ctx, *input.EpicID); err != nil {
				return domain.Backlog{}, nil, err
			}
			hasDependencies, err := tx.HasAnyDependency(ctx, current.ID)
			if err != nil {
				return domain.Backlog{}, nil, err
			}
			return planBacklogUpdate(current, input, hasDependencies, now)
		}
		return planBacklogUpdate(current, input, false, now)
	})
	return result, err
}

// Assign sets or changes a Backlog assignee.
func (s *Service) Assign(ctx context.Context, input AssignInput) (MutationResult, error) {
	if err := validateActor(input.Actor); err != nil {
		return MutationResult{}, err
	}
	if err := domain.ValidateActor("assignee", input.Assignee); err != nil {
		return MutationResult{}, err
	}
	return s.mutateBacklog(ctx, input.BacklogID, input.IfVersion, input.Actor, func(_ *sqlite.Tx, current domain.Backlog, now time.Time) (domain.Backlog, []eventSpec, error) {
		if current.Status.IsTerminal() {
			return domain.Backlog{}, nil, domain.ErrTerminal
		}
		if current.Assignee != nil && *current.Assignee == input.Assignee {
			next := current
			next.UpdatedAt = now
			return next, nil, nil
		}
		assignee := input.Assignee
		next := current
		next.Assignee = &assignee
		next.UpdatedAt = now
		return next, []eventSpec{{Type: domain.EventAssigned, Payload: domain.AssignedV1{From: current.Assignee, To: &assignee}}}, nil
	})
}

// Unassign clears a Backlog assignee.
func (s *Service) Unassign(ctx context.Context, backlogID int64, actor string, ifVersion *int64) (MutationResult, error) {
	if err := validateActor(actor); err != nil {
		return MutationResult{}, err
	}
	return s.mutateBacklog(ctx, backlogID, ifVersion, actor, func(_ *sqlite.Tx, current domain.Backlog, now time.Time) (domain.Backlog, []eventSpec, error) {
		if current.Status.IsTerminal() {
			return domain.Backlog{}, nil, domain.ErrTerminal
		}
		if current.Assignee == nil {
			next := current
			next.UpdatedAt = now
			return next, nil, nil
		}
		next := current
		next.Assignee = nil
		next.UpdatedAt = now
		return next, []eventSpec{{Type: domain.EventAssigned, Payload: domain.AssignedV1{From: current.Assignee, To: nil}}}, nil
	})
}

// Start begins work, auto-assigning a previously unassigned Backlog to Actor.
func (s *Service) Start(ctx context.Context, input LifecycleInput) (MutationResult, error) {
	return s.lifecycle(ctx, input, domain.ActionStart)
}

// Release returns an in-progress Backlog to open.
func (s *Service) Release(ctx context.Context, input LifecycleInput) (MutationResult, error) {
	return s.lifecycle(ctx, input, domain.ActionRelease)
}

// Complete closes an in-progress Backlog as done.
func (s *Service) Complete(ctx context.Context, input LifecycleInput) (MutationResult, error) {
	return s.lifecycle(ctx, input, domain.ActionComplete)
}

// Cancel closes an open or in-progress Backlog as cancelled.
func (s *Service) Cancel(ctx context.Context, input LifecycleInput) (MutationResult, error) {
	return s.lifecycle(ctx, input, domain.ActionCancel)
}

// Reopen returns a terminal Backlog to open.
func (s *Service) Reopen(ctx context.Context, input LifecycleInput) (MutationResult, error) {
	return s.lifecycle(ctx, input, domain.ActionReopen)
}

func (s *Service) lifecycle(ctx context.Context, input LifecycleInput, action domain.LifecycleAction) (MutationResult, error) {
	var result MutationResult
	if err := validateActor(input.Actor); err != nil {
		return result, err
	}
	startHead := ""
	if action == domain.ActionStart {
		repository, err := gitboundary.Discover(ctx)
		if err != nil {
			return result, err
		}
		startHead, err = repository.Head(ctx)
		if err != nil {
			return result, err
		}
	}
	if action == domain.ActionComplete {
		current, err := s.Store.GetBacklog(ctx, input.BacklogID)
		if err != nil {
			return result, err
		}
		if input.IfVersion != nil && *input.IfVersion != current.Version {
			return result, &sqlite.VersionConflictError{BacklogID: input.BacklogID, Expected: *input.IfVersion, Actual: current.Version}
		}
		if err := s.validateCompleteGit(ctx, input.BacklogID); err != nil {
			return result, err
		}
	}
	result, err := s.mutateBacklog(ctx, input.BacklogID, input.IfVersion, input.Actor, func(tx *sqlite.Tx, current domain.Backlog, now time.Time) (domain.Backlog, []eventSpec, error) {
		// Preserve the existing transition-before-I/O ordering and error behavior.
		if _, err := current.Status.Transition(action); err != nil {
			return domain.Backlog{}, nil, err
		}
		blocked := false
		if action == domain.ActionStart {
			var err error
			blocked, err = tx.HasUnsatisfiedDependencies(ctx, current.ID)
			if err != nil {
				return domain.Backlog{}, nil, err
			}
		}
		if action == domain.ActionComplete {
			events, err := tx.ListEventsForBacklog(ctx, current.ID)
			if err != nil {
				return domain.Backlog{}, nil, err
			}
			cycle, err := currentEvidenceCycle(events)
			if err != nil {
				return domain.Backlog{}, nil, err
			}
			if err := validateCompleteEvidence(cycle); err != nil {
				return domain.Backlog{}, nil, err
			}
		}
		return planLifecycleWithStartHead(current, input, action, blocked, now, startHead)
	})
	return result, err
}

func planLifecycle(current domain.Backlog, input LifecycleInput, action domain.LifecycleAction, blocked bool, now time.Time) (domain.Backlog, []eventSpec, error) {
	return planLifecycleWithStartHead(current, input, action, blocked, now, "")
}

func planLifecycleWithStartHead(current domain.Backlog, input LifecycleInput, action domain.LifecycleAction, blocked bool, now time.Time, startHead string) (domain.Backlog, []eventSpec, error) {
	nextStatus, err := current.Status.Transition(action)
	if err != nil {
		return domain.Backlog{}, nil, err
	}
	if action == domain.ActionStart {
		if blocked {
			return domain.Backlog{}, nil, domain.ErrDependenciesUnsatisfied
		}
		if current.Assignee != nil && *current.Assignee != input.Actor {
			return domain.Backlog{}, nil, domain.ErrAssigneeConflict
		}
	}
	if err := domain.ValidateReason(input.Reason); err != nil {
		return domain.Backlog{}, nil, err
	}

	next := current
	next.Status = nextStatus
	next.ClosedAt = nil
	if nextStatus.IsTerminal() {
		closedAt := now
		next.ClosedAt = &closedAt
	}
	next.UpdatedAt = now
	events := make([]eventSpec, 0, 2)
	if action == domain.ActionStart && current.Assignee == nil {
		assignee := input.Actor
		next.Assignee = &assignee
		events = append(events, eventSpec{Type: domain.EventAssigned, Payload: domain.AssignedV1{From: nil, To: &assignee}})
	}
	if action == domain.ActionStart && startHead != "" {
		events = append(events, eventSpec{Type: domain.EventStatusChanged, Payload: domain.StatusChangedV2{From: current.Status, To: nextStatus, StartHead: startHead, Reason: input.Reason}})
	} else {
		events = append(events, eventSpec{Type: domain.EventStatusChanged, Payload: domain.StatusChangedV1{From: current.Status, To: nextStatus, Reason: input.Reason}})
	}
	if action == domain.ActionRelease && input.Unassign && current.Assignee != nil {
		events = append(events, eventSpec{Type: domain.EventAssigned, Payload: domain.AssignedV1{From: current.Assignee, To: nil}})
		next.Assignee = nil
	}
	return next, events, nil
}

func planBacklogUpdate(current domain.Backlog, input UpdateBacklogInput, hasDependencies bool, now time.Time) (domain.Backlog, []eventSpec, error) {
	if err := validateBacklogEpicChange(current, input); err != nil {
		return domain.Backlog{}, nil, err
	}

	next := current
	if input.Title != nil {
		next.Title = *input.Title
	}
	if input.Description != nil {
		next.Description = *input.Description
	}
	if input.EpicID != nil && *input.EpicID != current.EpicID {
		if hasDependencies {
			return domain.Backlog{}, nil, fmt.Errorf("%w: Backlog has dependencies", domain.ErrInvalidInput)
		}
		next.EpicID = *input.EpicID
	}

	events := make([]eventSpec, 0, 2)
	if next.EpicID != current.EpicID {
		events = append(events, eventSpec{Type: domain.EventEpicChanged, Payload: domain.EpicChangedV1{From: current.EpicID, To: next.EpicID}})
	}
	metadata := domain.MetadataChangesV1{}
	if next.Title != current.Title {
		metadata.Title = &domain.FieldChangeV1{From: current.Title, To: next.Title}
	}
	if next.Description != current.Description {
		metadata.Description = &domain.FieldChangeV1{From: current.Description, To: next.Description}
	}
	if metadata.Title != nil || metadata.Description != nil {
		events = append(events, eventSpec{Type: domain.EventMetadataChanged, Payload: domain.MetadataChangedV1{Changes: metadata}})
	}
	next.UpdatedAt = now
	return next, events, nil
}

func validateBacklogEpicChange(current domain.Backlog, input UpdateBacklogInput) error {
	if input.EpicID == nil || *input.EpicID == current.EpicID {
		return nil
	}
	if current.Status != domain.StatusOpen {
		return domain.ErrTerminal
	}
	return domain.ValidateID("epic_id", *input.EpicID)
}

// AddDependency adds a same-Epic, non-cyclic prerequisite edge.
func (s *Service) AddDependency(ctx context.Context, input DependencyInput) (MutationResult, error) {
	if err := validateActor(input.Actor); err != nil {
		return MutationResult{}, err
	}
	return s.mutateBacklog(ctx, input.BacklogID, input.IfVersion, input.Actor, func(tx *sqlite.Tx, current domain.Backlog, now time.Time) (domain.Backlog, []eventSpec, error) {
		if current.Status != domain.StatusOpen {
			return domain.Backlog{}, nil, domain.ErrTerminal
		}
		if current.ID == input.DependsOnID {
			return domain.Backlog{}, nil, domain.ErrSelfDependency
		}
		dependsOn, err := tx.GetBacklogTx(ctx, input.DependsOnID)
		if err != nil {
			return domain.Backlog{}, nil, err
		}
		if dependsOn.EpicID != current.EpicID {
			return domain.Backlog{}, nil, domain.ErrCrossEpicDependency
		}
		if dependsOn.Status == domain.StatusCancelled {
			return domain.Backlog{}, nil, domain.ErrCancelledDependency
		}
		exists, err := tx.DependencyExists(ctx, current.ID, input.DependsOnID)
		if err != nil {
			return domain.Backlog{}, nil, err
		}
		if exists {
			return domain.Backlog{}, nil, sqlite.ErrAlreadyExists
		}
		cycle, err := tx.WouldCreateCycle(ctx, current.ID, input.DependsOnID)
		if err != nil {
			return domain.Backlog{}, nil, err
		}
		if cycle {
			return domain.Backlog{}, nil, domain.ErrDependencyCycle
		}
		if err := tx.InsertDependency(ctx, domain.Dependency{BacklogID: current.ID, DependsOnID: input.DependsOnID, CreatedBy: input.Actor, CreatedAt: now}); err != nil {
			return domain.Backlog{}, nil, err
		}
		next := current
		next.UpdatedAt = now
		return next, []eventSpec{{Type: domain.EventDependencyAdded, Payload: domain.DependencyV1{DependsOnID: input.DependsOnID}}}, nil
	})
}

// RemoveDependency removes a same-Epic prerequisite edge.
func (s *Service) RemoveDependency(ctx context.Context, input DependencyInput) (MutationResult, error) {
	if err := validateActor(input.Actor); err != nil {
		return MutationResult{}, err
	}
	return s.mutateBacklog(ctx, input.BacklogID, input.IfVersion, input.Actor, func(tx *sqlite.Tx, current domain.Backlog, now time.Time) (domain.Backlog, []eventSpec, error) {
		if current.Status != domain.StatusOpen {
			return domain.Backlog{}, nil, domain.ErrTerminal
		}
		if err := tx.RemoveDependency(ctx, current.ID, input.DependsOnID); err != nil {
			return domain.Backlog{}, nil, err
		}
		next := current
		next.UpdatedAt = now
		return next, []eventSpec{{Type: domain.EventDependencyRemoved, Payload: domain.DependencyV1{DependsOnID: input.DependsOnID}}}, nil
	})
}

// ListDependencies returns a Backlog's prerequisites.
func (s *Service) ListDependencies(ctx context.Context, backlogID int64) ([]domain.Dependency, error) {
	return s.Store.ListDependencies(ctx, backlogID)
}

// Comment appends an independent commented event and advances the aggregate version.
func (s *Service) Comment(ctx context.Context, input CommentInput) (MutationResult, error) {
	var result MutationResult
	if err := validateActor(input.Actor); err != nil {
		return result, err
	}
	if _, err := domain.EncodePayload(domain.EventCommented, domain.CommentedV1{Body: input.Body, Kind: input.Kind}); err != nil {
		return result, err
	}
	result, err := s.mutateBacklog(ctx, input.BacklogID, input.IfVersion, input.Actor, func(_ *sqlite.Tx, current domain.Backlog, now time.Time) (domain.Backlog, []eventSpec, error) {
		next := current
		next.UpdatedAt = now
		return next, []eventSpec{{Type: domain.EventCommented, Payload: domain.CommentedV1{Body: input.Body, Kind: input.Kind}}}, nil
	})
	return result, err
}

// Events returns events matching a store-level filter.
func (s *Service) Events(ctx context.Context, filter sqlite.EventFilter) ([]domain.Event, error) {
	return s.Store.ListEvents(ctx, filter)
}

type eventSpec struct {
	Type    domain.EventType
	Payload any
}

func (s *Service) mutateBacklog(ctx context.Context, backlogID int64, expectedVersion *int64, actor string, build func(*sqlite.Tx, domain.Backlog, time.Time) (domain.Backlog, []eventSpec, error)) (MutationResult, error) {
	var result MutationResult
	err := s.write(ctx, func(tx *sqlite.Tx) error {
		current, err := tx.GetBacklogTx(ctx, backlogID)
		if err != nil {
			return err
		}
		if expectedVersion != nil && *expectedVersion != current.Version {
			return &sqlite.VersionConflictError{BacklogID: backlogID, Expected: *expectedVersion, Actual: current.Version}
		}
		next, specs, err := build(tx, current, s.now())
		if err != nil {
			return err
		}
		if len(specs) == 0 {
			result.Backlog = current
			result.Events = []domain.Event{}
			return nil
		}
		now := next.UpdatedAt
		updated, err := tx.UpdateBacklogProjection(ctx, next, current.Version, len(specs), now)
		if err != nil {
			return err
		}
		events := make([]domain.Event, 0, len(specs))
		for offset, spec := range specs {
			event := mustNewEvent(current.ID, current.Version+int64(offset)+1, spec.Type, actor, now, spec.Payload)
			var err error
			event, err = tx.InsertEvent(ctx, event)
			if err != nil {
				return err
			}
			events = append(events, event)
		}
		updated.Version = current.Version + int64(len(specs))
		result.Backlog = updated
		result.Events = events
		return nil
	})
	return result, err
}

func (s *Service) write(ctx context.Context, fn func(*sqlite.Tx) error) error {
	return s.Store.WithWriteTx(ctx, fn)
}

func (s *Service) now() time.Time {
	return s.Now().UTC()
}

func mustNewEvent(backlogID, sequence int64, eventType domain.EventType, actor string, occurredAt time.Time, payload any) domain.Event {
	event, err := domain.NewEvent(backlogID, sequence, eventType, actor, occurredAt, payload)
	if err != nil {
		panic(fmt.Sprintf("application event invariant: %v", err))
	}
	return event
}

func validateActor(actor string) error { return domain.ValidateActor("actor", actor) }

func equalOptionalString(left, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}
