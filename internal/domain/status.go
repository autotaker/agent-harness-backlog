package domain

// Status is one of the four persisted Backlog lifecycle states.
type Status string

const (
	// StatusOpen means the Backlog has not started.
	StatusOpen Status = "open"
	// StatusInProgress means the Backlog is being worked on.
	StatusInProgress Status = "in_progress"
	// StatusDone means the Backlog completed successfully.
	StatusDone Status = "done"
	// StatusCancelled means the Backlog ended without being completed.
	StatusCancelled Status = "cancelled"
)

// LifecycleAction identifies a requested state transition.
type LifecycleAction string

const (
	// ActionStart moves an open Backlog to in_progress.
	ActionStart LifecycleAction = "start"
	// ActionRelease moves an in_progress Backlog back to open.
	ActionRelease LifecycleAction = "release"
	// ActionComplete moves an in_progress Backlog to done.
	ActionComplete LifecycleAction = "complete"
	// ActionCancel moves an open or in_progress Backlog to cancelled.
	ActionCancel LifecycleAction = "cancel"
	// ActionReopen moves a terminal Backlog back to open.
	ActionReopen LifecycleAction = "reopen"
)

// Availability is derived from status and dependency state; it is never persisted.
type Availability string

const (
	// AvailabilityActionable identifies an open Backlog with no unfinished dependency.
	AvailabilityActionable Availability = "actionable"
	// AvailabilityBlocked identifies an open Backlog with an unfinished dependency.
	AvailabilityBlocked Availability = "blocked"
)

// Validate checks whether the status is one of the four persisted values.
func (s Status) Validate() error {
	switch s {
	case StatusOpen, StatusInProgress, StatusDone, StatusCancelled:
		return nil
	default:
		return ErrInvalidStatus
	}
}

// IsTerminal reports whether the status has a closed_at timestamp.
func (s Status) IsTerminal() bool { return s == StatusDone || s == StatusCancelled }

// IsActive reports whether the Backlog can be worked on or released.
func (s Status) IsActive() bool { return s == StatusOpen || s == StatusInProgress }

// Transition returns the target status for an allowed lifecycle action.
func (s Status) Transition(action LifecycleAction) (Status, error) {
	var next Status
	switch action {
	case ActionStart:
		if s == StatusOpen {
			next = StatusInProgress
		}
	case ActionRelease:
		if s == StatusInProgress {
			next = StatusOpen
		}
	case ActionComplete:
		if s == StatusInProgress {
			next = StatusDone
		}
	case ActionCancel:
		if s == StatusOpen || s == StatusInProgress {
			next = StatusCancelled
		}
	case ActionReopen:
		if s.IsTerminal() {
			next = StatusOpen
		}
	default:
		return "", ErrInvalidTransition
	}
	if next == "" {
		return "", ErrInvalidTransition
	}
	return next, nil
}

// CanStart reports whether an open Backlog with the supplied unsatisfied count may start.
func (s Status) CanStart(unsatisfiedDependencies int) bool {
	return s == StatusOpen && unsatisfiedDependencies == 0
}

// DerivedAvailability computes the read-only availability value for a Backlog.
func DerivedAvailability(status Status, unsatisfiedDependencies int) *Availability {
	if status != StatusOpen {
		return nil
	}
	availability := AvailabilityActionable
	if unsatisfiedDependencies > 0 {
		availability = AvailabilityBlocked
	}
	return &availability
}
