package domain

import (
	"time"
)

// Epic is a user request that contains one or more Backlogs.
type Epic struct {
	ID               int64
	Title            string
	ShortDescription *string
	CreatedAt        time.Time
	UpdatedAt        time.Time
	BacklogCount     int64
	DoneCount        int64
	CancelledCount   int64
	DerivedState     string
}

// Backlog is one executable unit within an Epic.
type Backlog struct {
	ID                         int64
	EpicID                     int64
	EpicTitle                  string
	Title                      string
	Description                string
	Status                     Status
	Availability               *Availability
	UnsatisfiedDependencyCount int64
	CreatedBy                  string
	Assignee                   *string
	Version                    int64
	CreatedAt                  time.Time
	UpdatedAt                  time.Time
	ClosedAt                   *time.Time
}

// Dependency describes a Backlog's prerequisite and its current satisfaction.
type Dependency struct {
	BacklogID       int64
	BacklogTitle    string
	DependsOnID     int64
	DependsOnTitle  string
	DependsOnStatus Status
	Satisfied       bool
	CreatedBy       string
	CreatedAt       time.Time
}

// Event is an immutable Backlog audit record. Payload is the original JSON bytes.
type Event struct {
	ID             int64
	BacklogID      int64
	EpicID         int64
	BacklogTitle   string
	Sequence       int64
	EventType      EventType
	PayloadVersion int
	Actor          string
	OccurredAt     time.Time
	Payload        []byte
}

// Validate checks entity-level invariants that do not require database state.
func (e Epic) Validate() error {
	if err := ValidateID("id", e.ID); err != nil {
		return err
	}
	if err := ValidateTitle(e.Title); err != nil {
		return err
	}
	return ValidateShortDescription(e.ShortDescription)
}

// ValidateForCreate checks fields that are known before SQLite assigns an ID.
func (e Epic) ValidateForCreate() error {
	if err := ValidateTitle(e.Title); err != nil {
		return err
	}
	return ValidateShortDescription(e.ShortDescription)
}

// Validate checks Backlog field and status invariants.
func (b Backlog) Validate() error {
	if err := ValidateID("id", b.ID); err != nil {
		return err
	}
	if err := ValidateID("epic_id", b.EpicID); err != nil {
		return err
	}
	if err := ValidateTitle(b.Title); err != nil {
		return err
	}
	if err := ValidateDescription(b.Description); err != nil {
		return err
	}
	if err := b.Status.Validate(); err != nil {
		return err
	}
	if err := ValidateActor("created_by", b.CreatedBy); err != nil {
		return err
	}
	if b.Assignee != nil {
		if err := ValidateActor("assignee", *b.Assignee); err != nil {
			return err
		}
	}
	if b.Version < 1 {
		return &FieldError{Field: "version", Reason: "must be at least 1"}
	}
	if b.Status.IsTerminal() != (b.ClosedAt != nil) {
		return &FieldError{Field: "closed_at", Reason: "must be set only for terminal statuses"}
	}
	return nil
}

// ValidateForCreate checks fields that are known before SQLite assigns an ID.
func (b Backlog) ValidateForCreate() error {
	if err := ValidateID("epic_id", b.EpicID); err != nil {
		return err
	}
	if err := ValidateTitle(b.Title); err != nil {
		return err
	}
	if err := ValidateDescription(b.Description); err != nil {
		return err
	}
	if err := b.Status.Validate(); err != nil {
		return err
	}
	if err := ValidateActor("created_by", b.CreatedBy); err != nil {
		return err
	}
	if b.Assignee != nil {
		if err := ValidateActor("assignee", *b.Assignee); err != nil {
			return err
		}
	}
	if b.Version != 1 {
		return &FieldError{Field: "version", Reason: "new Backlog must start at version 1"}
	}
	if b.Status != StatusOpen || b.ClosedAt != nil {
		return &FieldError{Field: "status", Reason: "new Backlog must be open"}
	}
	return nil
}

// IsTerminal reports whether the Backlog is in a terminal lifecycle state.
func (b Backlog) IsTerminal() bool { return b.Status.IsTerminal() }
