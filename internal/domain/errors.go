package domain

import "errors"

var (
	// ErrInvalidInput identifies an input that violates a domain constraint.
	ErrInvalidInput = errors.New("invalid input")
	// ErrInvalidStatus identifies a value that is not a persisted lifecycle status.
	ErrInvalidStatus = errors.New("invalid status")
	// ErrInvalidTransition identifies a lifecycle transition that is not allowed.
	ErrInvalidTransition = errors.New("invalid lifecycle transition")
	// ErrDependenciesUnsatisfied identifies an open Backlog that cannot start yet.
	ErrDependenciesUnsatisfied = errors.New("dependencies are unsatisfied")
	// ErrAssigneeConflict identifies an actor/assignee mismatch.
	ErrAssigneeConflict = errors.New("assignee conflict")
	// ErrTerminal identifies a mutation that is not allowed for a terminal Backlog.
	ErrTerminal = errors.New("backlog is terminal")
	// ErrSelfDependency identifies a dependency from a Backlog to itself.
	ErrSelfDependency = errors.New("self dependency")
	// ErrCrossEpicDependency identifies a dependency that crosses Epic boundaries.
	ErrCrossEpicDependency = errors.New("cross-epic dependency")
	// ErrDependencyCycle identifies a dependency that would create a cycle.
	ErrDependencyCycle = errors.New("dependency cycle")
	// ErrCancelledDependency identifies a new dependency on a cancelled Backlog.
	ErrCancelledDependency = errors.New("dependency target is cancelled")
	// ErrDependencyNotFound identifies a dependency edge that does not exist.
	ErrDependencyNotFound = errors.New("dependency not found")
	// ErrNoChange identifies an update whose requested values equal the current values.
	ErrNoChange = errors.New("no change")
	// ErrUnknownEventType identifies an event type without a known payload schema.
	ErrUnknownEventType = errors.New("unknown event type")
	// ErrInvalidEventPayload identifies malformed or schema-incompatible event data.
	ErrInvalidEventPayload = errors.New("invalid event payload")
)

// FieldError describes which input field failed validation.
type FieldError struct {
	Field  string
	Reason string
}

// Error implements error.
func (e *FieldError) Error() string {
	if e == nil {
		return ErrInvalidInput.Error()
	}
	if e.Field == "" {
		return e.Reason
	}
	return e.Field + ": " + e.Reason
}

// Unwrap makes field validation errors match ErrInvalidInput.
func (e *FieldError) Unwrap() error { return ErrInvalidInput }
