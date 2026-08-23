package app

import (
	"time"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
	"github.com/autotaker/agent-harness-backlog/internal/store/sqlite"
)

// Clock supplies timestamps to application mutations.
type Clock func() time.Time

// Service coordinates domain rules and SQLite transaction boundaries.
type Service struct {
	Store *sqlite.Store
	Now   Clock
}

// New constructs an application service with an injectable UTC clock.
func New(store *sqlite.Store, clock Clock) *Service {
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &Service{Store: store, Now: clock}
}

// NewService is an explicit alias for New for adapter readability.
func NewService(store *sqlite.Store, clock Clock) *Service { return New(store, clock) }

// CreateEpicInput contains Epic creation fields.
type CreateEpicInput struct {
	Title            string
	ShortDescription *string
}

// UpdateEpicInput contains optional Epic metadata changes.
type UpdateEpicInput struct {
	Title                    *string
	ShortDescription         *string
	ShortDescriptionProvided bool
}

// CreateBacklogInput contains Backlog creation fields.
type CreateBacklogInput struct {
	EpicID      int64
	Title       string
	Description string
	Actor       string
	Assignee    *string
}

// UpdateBacklogInput contains optional Backlog metadata and Epic changes.
type UpdateBacklogInput struct {
	BacklogID   int64
	Actor       string
	Title       *string
	Description *string
	EpicID      *int64
	IfVersion   *int64
}

// LifecycleInput contains common lifecycle mutation fields.
type LifecycleInput struct {
	BacklogID int64
	Actor     string
	Reason    *string
	IfVersion *int64
	Unassign  bool
}

// AssignInput contains an assignee mutation.
type AssignInput struct {
	BacklogID int64
	Actor     string
	Assignee  string
	IfVersion *int64
}

// CommentInput contains one free-text comment event.
type CommentInput struct {
	BacklogID int64
	Actor     string
	Body      string
	Kind      *domain.CommentKind
	IfVersion *int64
}

// DependencyInput identifies the source and prerequisite Backlogs.
type DependencyInput struct {
	BacklogID   int64
	DependsOnID int64
	Actor       string
	IfVersion   *int64
}

// MutationResult contains the final projection and events generated atomically.
type MutationResult struct {
	Backlog domain.Backlog
	Events  []domain.Event
}

// QueryInput describes a read-only arbitrary SQL query.
type QueryInput struct {
	Statement string
	MaxRows   int
}
