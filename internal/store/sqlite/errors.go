package sqlite

import "errors"

var (
	// ErrNotFound means the requested database entity does not exist.
	ErrNotFound = errors.New("not found")
	// ErrVersionConflict means an optimistic version check failed.
	ErrVersionConflict = errors.New("version conflict")
	// ErrAlreadyExists means a unique entity or edge already exists.
	ErrAlreadyExists = errors.New("already exists")
	// ErrReadOnly means a write was attempted through a read-only store.
	ErrReadOnly = errors.New("read-only store")
)

// VersionConflictError includes the expected and current revisions when available.
type VersionConflictError struct {
	BacklogID int64
	Expected  int64
	Actual    int64
}

// Error implements error.
func (e *VersionConflictError) Error() string {
	if e == nil {
		return ErrVersionConflict.Error()
	}
	return "backlog version conflict"
}

// Unwrap makes version conflicts match ErrVersionConflict.
func (e *VersionConflictError) Unwrap() error { return ErrVersionConflict }
