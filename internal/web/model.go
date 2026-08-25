package web

import "context"

// ReadModel is the read-only boundary used by the Web server.
//
// An application adapter should map its own query/read-model types to these
// small value types. The adapter must not expose a writer or allow a request
// to mutate the underlying store. Keeping this interface in the web package
// lets the Web package compile before the application read model is complete.
type ReadModel interface {
	ListEpics(context.Context, EpicQuery) (EpicPage, error)
	ListBacklogs(context.Context, BacklogQuery) (BacklogPage, error)
	GetBacklog(context.Context, int64) (BacklogDetail, error)
	ListDependencies(context.Context, int64, PageQuery) (DependencyPage, error)
	ListEvents(context.Context, EventQuery) (EventPage, error)
}

// Provider is an alias for ReadModel kept as a concise name for adapters.
type Provider = ReadModel

// PageQuery contains the pagination controls shared by read-only endpoints.
type PageQuery struct {
	Limit  int
	Cursor string
}

// EpicQuery describes an Epic collection request.
type EpicQuery struct {
	PageQuery
	Search string
}

// BacklogQuery describes a Backlog collection request.
type BacklogQuery struct {
	PageQuery
	EpicID   *int64
	Assignee string
	Status   string
	Search   string
}

// EventQuery describes an event collection request.
type EventQuery struct {
	PageQuery
	EpicID    *int64
	BacklogID *int64
	Actor     string
	EventType string
	From      string
	To        string
	Search    string
	Order     string
}

// Epic is the Web-safe projection of an Epic.
type Epic struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	CreatedAt   string `json:"created_at,omitempty"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

// Backlog is the Web-safe projection of a Backlog.
type Backlog struct {
	ID                      int64   `json:"id"`
	EpicID                  int64   `json:"epic_id"`
	EpicTitle               string  `json:"epic_title,omitempty"`
	Title                   string  `json:"title"`
	Description             string  `json:"description,omitempty"`
	Status                  string  `json:"status"`
	Availability            string  `json:"availability,omitempty"`
	Assignee                *string `json:"assignee"`
	DependencyCount         int     `json:"dependency_count"`
	UnsatisfiedDependencies int     `json:"unsatisfied_dependencies"`
	Version                 int64   `json:"version"`
	CreatedAt               string  `json:"created_at,omitempty"`
	UpdatedAt               string  `json:"updated_at,omitempty"`
	ClosedAt                *string `json:"closed_at"`
}

// Dependency is one direct dependency of a Backlog or one Backlog that
// depends on it. The containing response determines the direction.
type Dependency struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Satisfied bool   `json:"satisfied"`
}

// Event is the Web-safe projection of an immutable Backlog event.
type Event struct {
	ID             int64             `json:"id"`
	BacklogID      int64             `json:"backlog_id"`
	EpicID         int64             `json:"epic_id"`
	BacklogTitle   string            `json:"backlog_title,omitempty"`
	Actor          string            `json:"actor"`
	EventType      string            `json:"event_type"`
	PayloadVersion int               `json:"payload_version"`
	Payload        string            `json:"payload"`
	PayloadSummary string            `json:"payload_summary,omitempty"`
	Presentation   EventPresentation `json:"presentation"`
	Comment        string            `json:"comment,omitempty"`
	OccurredAt     string            `json:"occurred_at"`
	Sequence       int64             `json:"sequence"`
}

// EventPresentation is the safe, typed presentation of one event payload.
// State is known only when the event type, payload version, and payload all
// pass the corresponding fixed schema decoder.
type EventPresentation struct {
	State   string       `json:"state"`
	Label   string       `json:"label"`
	Summary string       `json:"summary"`
	Fields  []EventField `json:"fields"`
}

// EventField is one human-readable value, change, or same-origin link in an
// EventPresentation.
type EventField struct {
	Kind      string `json:"kind"`
	Label     string `json:"label"`
	Value     string `json:"value,omitempty"`
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
	Href      string `json:"href,omitempty"`
	FromHref  string `json:"from_href,omitempty"`
	ToHref    string `json:"to_href,omitempty"`
	Multiline bool   `json:"multiline"`
}

// EpicPage is a paginated Epic result.
type EpicPage struct {
	Items      []Epic `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// BacklogPage is a paginated Backlog result.
type BacklogPage struct {
	Items      []Backlog `json:"items"`
	NextCursor string    `json:"next_cursor,omitempty"`
}

// DependencyPage is the result for one Backlog's dependency graph edges.
type DependencyPage struct {
	Dependencies        []Dependency `json:"dependencies"`
	ReverseDependencies []Dependency `json:"reverse_dependencies"`
	NextCursor          string       `json:"next_cursor,omitempty"`
}

// BacklogDetail is the complete read-only detail projection for one Backlog.
type BacklogDetail struct {
	Backlog
	Dependencies        []Dependency `json:"dependencies"`
	ReverseDependencies []Dependency `json:"reverse_dependencies"`
	Events              []Event      `json:"events"`
}

// EventPage is a paginated event result.
type EventPage struct {
	Items      []Event `json:"items"`
	NextCursor string  `json:"next_cursor,omitempty"`
}
