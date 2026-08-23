package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// EventType identifies one immutable audit event schema.
type EventType string

const (
	// EventCreated records Backlog creation.
	EventCreated EventType = "created"
	// EventStatusChanged records a lifecycle transition.
	EventStatusChanged EventType = "status_changed"
	// EventAssigned records an assignee change.
	EventAssigned EventType = "assigned"
	// EventEpicChanged records a Backlog move between Epics.
	EventEpicChanged EventType = "epic_changed"
	// EventMetadataChanged records title or description changes.
	EventMetadataChanged EventType = "metadata_changed"
	// EventDependencyAdded records a prerequisite edge.
	EventDependencyAdded EventType = "dependency_added"
	// EventDependencyRemoved records removal of a prerequisite edge.
	EventDependencyRemoved EventType = "dependency_removed"
	// EventCommented records a free-text comment.
	EventCommented EventType = "commented"
)

const payloadVersion1 = 1

// CreatedV1 is the version-one payload for EventCreated.
type CreatedV1 struct {
	EpicID      int64   `json:"epic_id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Status      Status  `json:"status"`
	Assignee    *string `json:"assignee"`
}

// StatusChangedV1 is the version-one payload for EventStatusChanged.
type StatusChangedV1 struct {
	From   Status  `json:"from"`
	To     Status  `json:"to"`
	Reason *string `json:"reason,omitempty"`
}

// AssignedV1 is the version-one payload for EventAssigned.
type AssignedV1 struct {
	From *string `json:"from"`
	To   *string `json:"to"`
}

// EpicChangedV1 is the version-one payload for EventEpicChanged.
type EpicChangedV1 struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

// FieldChangeV1 describes one old/new metadata value.
type FieldChangeV1 struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// MetadataChangesV1 contains the allowed title and description changes.
type MetadataChangesV1 struct {
	Title       *FieldChangeV1 `json:"title,omitempty"`
	Description *FieldChangeV1 `json:"description,omitempty"`
}

// MetadataChangedV1 is the version-one payload for EventMetadataChanged.
type MetadataChangedV1 struct {
	Changes MetadataChangesV1 `json:"changes"`
}

// DependencyV1 is the version-one payload for dependency add/remove events.
type DependencyV1 struct {
	DependsOnID int64 `json:"depends_on_id"`
}

// CommentKind is the constrained category of a comment.
type CommentKind string

const (
	// CommentKindNote is a general note.
	CommentKindNote CommentKind = "note"
	// CommentKindProgress records progress.
	CommentKindProgress CommentKind = "progress"
	// CommentKindDecision records a decision.
	CommentKindDecision CommentKind = "decision"
	// CommentKindWarning records a warning.
	CommentKindWarning CommentKind = "warning"
)

// CommentedV1 is the version-one payload for EventCommented.
type CommentedV1 struct {
	Body string       `json:"body"`
	Kind *CommentKind `json:"kind,omitempty"`
}

// Validate checks the event payload against its event type and version.
func ValidatePayload(eventType EventType, version int, payload []byte) error {
	_, err := DecodePayload(eventType, version, payload)
	return err
}

// EncodePayload validates and encodes a typed version-one event payload.
func EncodePayload(eventType EventType, payload any) ([]byte, error) {
	if err := validatePayloadValue(eventType, payload); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode %s payload: %w", eventType, err)
	}
	return encoded, nil
}

// DecodePayload strictly decodes a known event payload and rejects unknown fields.
func DecodePayload(eventType EventType, version int, payload []byte) (any, error) {
	if version != payloadVersion1 {
		return nil, fmt.Errorf("%w: %s payload version %d", ErrInvalidEventPayload, eventType, version)
	}
	if err := requirePayloadFields(eventType, payload); err != nil {
		return nil, err
	}
	var target any
	switch eventType {
	case EventCreated:
		target = &CreatedV1{}
	case EventStatusChanged:
		target = &StatusChangedV1{}
	case EventAssigned:
		target = &AssignedV1{}
	case EventEpicChanged:
		target = &EpicChangedV1{}
	case EventMetadataChanged:
		target = &MetadataChangedV1{}
	case EventDependencyAdded, EventDependencyRemoved:
		target = &DependencyV1{}
	case EventCommented:
		target = &CommentedV1{}
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnknownEventType, eventType)
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrInvalidEventPayload, eventType, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("%w: %s has trailing JSON", ErrInvalidEventPayload, eventType)
		}
		return nil, fmt.Errorf("%w: %s: %v", ErrInvalidEventPayload, eventType, err)
	}
	value := targetValue(target)
	if err := validatePayloadValue(eventType, value); err != nil {
		return nil, err
	}
	return value, nil
}

func requirePayloadFields(eventType EventType, payload []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		return fmt.Errorf("%w: %s: %v", ErrInvalidEventPayload, eventType, err)
	}
	required := map[EventType][]string{
		EventCreated:           {"epic_id", "title", "description", "status", "assignee"},
		EventStatusChanged:     {"from", "to"},
		EventAssigned:          {"from", "to"},
		EventEpicChanged:       {"from", "to"},
		EventMetadataChanged:   {"changes"},
		EventDependencyAdded:   {"depends_on_id"},
		EventDependencyRemoved: {"depends_on_id"},
		EventCommented:         {"body"},
	}
	for _, field := range required[eventType] {
		if _, ok := fields[field]; !ok {
			return fmt.Errorf("%w: %s: missing field %q", ErrInvalidEventPayload, eventType, field)
		}
	}
	return nil
}

func targetValue(target any) any {
	switch value := target.(type) {
	case *CreatedV1:
		return *value
	case *StatusChangedV1:
		return *value
	case *AssignedV1:
		return *value
	case *EpicChangedV1:
		return *value
	case *MetadataChangedV1:
		return *value
	case *DependencyV1:
		return *value
	case *CommentedV1:
		return *value
	default:
		return target
	}
}

func validatePayloadValue(eventType EventType, payload any) error {
	invalid := func(reason string) error {
		return fmt.Errorf("%w: %s: %s", ErrInvalidEventPayload, eventType, reason)
	}
	switch eventType {
	case EventCreated:
		value, ok := payload.(CreatedV1)
		if !ok {
			if pointer, pointerOK := payload.(*CreatedV1); pointerOK && pointer != nil {
				value, ok = *pointer, true
			}
		}
		if !ok || ValidateID("epic_id", value.EpicID) != nil || ValidateTitle(value.Title) != nil || ValidateDescription(value.Description) != nil || value.Status != StatusOpen {
			return invalid("created payload is invalid")
		}
		if value.Assignee != nil {
			if err := ValidateActor("assignee", *value.Assignee); err != nil {
				return invalid(err.Error())
			}
		}
	case EventStatusChanged:
		value, ok := payload.(StatusChangedV1)
		if !ok {
			if pointer, pointerOK := payload.(*StatusChangedV1); pointerOK && pointer != nil {
				value, ok = *pointer, true
			}
		}
		if !ok || value.From.Validate() != nil || value.To.Validate() != nil {
			return invalid("status values are invalid")
		}
		if _, err := transitionBetween(value.From, value.To); err != nil {
			return invalid(err.Error())
		}
		if err := ValidateReason(value.Reason); err != nil {
			return invalid(err.Error())
		}
	case EventAssigned:
		value, ok := payload.(AssignedV1)
		if !ok {
			if pointer, pointerOK := payload.(*AssignedV1); pointerOK && pointer != nil {
				value, ok = *pointer, true
			}
		}
		if !ok || (value.From == nil && value.To == nil) || equalOptionalString(value.From, value.To) {
			return invalid("assigned payload must change at least one value")
		}
		for field, candidate := range map[string]*string{"from": value.From, "to": value.To} {
			if candidate != nil {
				if err := ValidateActor(field, *candidate); err != nil {
					return invalid(err.Error())
				}
			}
		}
	case EventEpicChanged:
		value, ok := payload.(EpicChangedV1)
		if !ok {
			if pointer, pointerOK := payload.(*EpicChangedV1); pointerOK && pointer != nil {
				value, ok = *pointer, true
			}
		}
		if !ok || ValidateID("from", value.From) != nil || ValidateID("to", value.To) != nil || value.From == value.To {
			return invalid("epic ids must be distinct positive integers")
		}
	case EventMetadataChanged:
		value, ok := payload.(MetadataChangedV1)
		if !ok {
			if pointer, pointerOK := payload.(*MetadataChangedV1); pointerOK && pointer != nil {
				value, ok = *pointer, true
			}
		}
		if !ok || (value.Changes.Title == nil && value.Changes.Description == nil) {
			return invalid("at least one metadata field is required")
		}
		for field, change := range map[string]*FieldChangeV1{"title": value.Changes.Title, "description": value.Changes.Description} {
			if change == nil || change.From == change.To {
				if change != nil {
					return invalid(field + " must change")
				}
				continue
			}
			if field == "title" {
				if err := ValidateTitle(change.From); err != nil {
					return invalid(err.Error())
				}
				if err := ValidateTitle(change.To); err != nil {
					return invalid(err.Error())
				}
			} else {
				if err := ValidateDescription(change.From); err != nil {
					return invalid(err.Error())
				}
				if err := ValidateDescription(change.To); err != nil {
					return invalid(err.Error())
				}
			}
		}
	case EventDependencyAdded, EventDependencyRemoved:
		value, ok := payload.(DependencyV1)
		if !ok {
			if pointer, pointerOK := payload.(*DependencyV1); pointerOK && pointer != nil {
				value, ok = *pointer, true
			}
		}
		if !ok || ValidateID("depends_on_id", value.DependsOnID) != nil {
			return invalid("depends_on_id must be a positive integer")
		}
	case EventCommented:
		value, ok := payload.(CommentedV1)
		if !ok {
			if pointer, pointerOK := payload.(*CommentedV1); pointerOK && pointer != nil {
				value, ok = *pointer, true
			}
		}
		if !ok {
			return invalid("comment payload is invalid")
		}
		if err := ValidateComment(value.Body); err != nil {
			return invalid(err.Error())
		}
		if value.Kind != nil {
			switch *value.Kind {
			case CommentKindNote, CommentKindProgress, CommentKindDecision, CommentKindWarning:
			default:
				return invalid("unknown comment kind")
			}
		}
	default:
		return fmt.Errorf("%w: %s", ErrUnknownEventType, eventType)
	}
	return nil
}

func transitionBetween(from, to Status) (Status, error) {
	for _, action := range []LifecycleAction{ActionStart, ActionRelease, ActionComplete, ActionCancel, ActionReopen} {
		if candidate, err := from.Transition(action); err == nil && candidate == to {
			return candidate, nil
		}
	}
	return "", ErrInvalidTransition
}

func equalOptionalString(left, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

// NewEvent validates and constructs an immutable event envelope.
func NewEvent(backlogID, sequence int64, eventType EventType, actor string, occurredAt time.Time, payload any) (Event, error) {
	if err := ValidateID("backlog_id", backlogID); err != nil {
		return Event{}, err
	}
	if sequence < 1 {
		return Event{}, &FieldError{Field: "sequence", Reason: "must be at least 1"}
	}
	if err := ValidateActor("actor", actor); err != nil {
		return Event{}, err
	}
	if occurredAt.IsZero() {
		return Event{}, &FieldError{Field: "occurred_at", Reason: "must not be zero"}
	}
	encoded, err := EncodePayload(eventType, payload)
	if err != nil {
		return Event{}, err
	}
	return Event{
		BacklogID:      backlogID,
		Sequence:       sequence,
		EventType:      eventType,
		PayloadVersion: payloadVersion1,
		Actor:          actor,
		OccurredAt:     occurredAt.UTC(),
		Payload:        encoded,
	}, nil
}
