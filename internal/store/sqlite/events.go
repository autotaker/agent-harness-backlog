package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
)

// InsertEvent appends one validated immutable event to a Backlog.
func (tx *Tx) InsertEvent(ctx context.Context, event domain.Event) (domain.Event, error) {
	if err := domain.ValidateID("backlog_id", event.BacklogID); err != nil {
		return domain.Event{}, err
	}
	if event.Sequence < 1 || event.PayloadVersion < 1 {
		return domain.Event{}, fmt.Errorf("%w: invalid event sequence or payload version", domain.ErrInvalidInput)
	}
	if err := domain.ValidateActor("actor", event.Actor); err != nil {
		return domain.Event{}, err
	}
	if err := domain.ValidatePayload(event.EventType, event.PayloadVersion, event.Payload); err != nil {
		return domain.Event{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO backlog_events(backlog_id, sequence, event_type, payload_version, actor, occurred_at, payload) VALUES (?, ?, ?, ?, ?, ?, ?)`, event.BacklogID, event.Sequence, event.EventType, event.PayloadVersion, event.Actor, formatTimestamp(event.OccurredAt), string(event.Payload))
	if err != nil {
		return domain.Event{}, fmt.Errorf("insert backlog event: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.Event{}, fmt.Errorf("read event id: %w", err)
	}
	event.ID = id
	return event, nil
}

// EventFilter selects immutable events for read-model and CLI operations.
type EventFilter struct {
	BacklogID *int64
	EpicID    *int64
	EventType *domain.EventType
	Actor     *string
	Since     *string
	Until     *string
}

// ListEvents returns events in global occurred_at/id order.
func (s *Store) ListEvents(ctx context.Context, filter EventFilter) ([]domain.Event, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store is nil")
	}
	query, args, err := buildEventQuery(filter)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()
	return scanEvents(rows)
}

// ListEventsForBacklog returns one Backlog's events by sequence.
func (s *Store) ListEventsForBacklog(ctx context.Context, backlogID int64) ([]domain.Event, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store is nil")
	}
	if err := domain.ValidateID("backlog_id", backlogID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, backlog_id, epic_id, backlog_title, sequence, event_type, payload_version, actor, occurred_at, payload FROM v_backlog_events WHERE backlog_id = ? ORDER BY sequence ASC`, backlogID)
	if err != nil {
		return nil, fmt.Errorf("list backlog events: %w", err)
	}
	defer rows.Close()
	return scanEvents(rows)
}

// ListEventsForBacklog returns one Backlog's events by sequence inside a write transaction.
func (tx *Tx) ListEventsForBacklog(ctx context.Context, backlogID int64) ([]domain.Event, error) {
	if err := domain.ValidateID("backlog_id", backlogID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, backlog_id, epic_id, backlog_title, sequence, event_type, payload_version, actor, occurred_at, payload FROM v_backlog_events WHERE backlog_id = ? ORDER BY sequence ASC`, backlogID)
	if err != nil {
		return nil, fmt.Errorf("list backlog events: %w", err)
	}
	defer rows.Close()
	return scanEvents(rows)
}

func buildEventQuery(filter EventFilter) (string, []any, error) {
	conditions := make([]string, 0, 6)
	args := make([]any, 0, 6)
	if filter.BacklogID != nil {
		if err := domain.ValidateID("backlog_id", *filter.BacklogID); err != nil {
			return "", nil, err
		}
		conditions = append(conditions, "backlog_id = ?")
		args = append(args, *filter.BacklogID)
	}
	if filter.EpicID != nil {
		if err := domain.ValidateID("epic_id", *filter.EpicID); err != nil {
			return "", nil, err
		}
		conditions = append(conditions, "epic_id = ?")
		args = append(args, *filter.EpicID)
	}
	if filter.EventType != nil {
		if strings.TrimSpace(string(*filter.EventType)) == "" {
			return "", nil, fmt.Errorf("%w: event type is blank", domain.ErrInvalidInput)
		}
		conditions = append(conditions, "event_type = ?")
		args = append(args, *filter.EventType)
	}
	if filter.Actor != nil {
		if err := domain.ValidateActor("actor", *filter.Actor); err != nil {
			return "", nil, err
		}
		conditions = append(conditions, "actor = ?")
		args = append(args, *filter.Actor)
	}
	if filter.Since != nil {
		conditions = append(conditions, "occurred_at >= ?")
		args = append(args, *filter.Since)
	}
	if filter.Until != nil {
		conditions = append(conditions, "occurred_at <= ?")
		args = append(args, *filter.Until)
	}
	query := `SELECT id, backlog_id, epic_id, backlog_title, sequence, event_type, payload_version, actor, occurred_at, payload FROM v_backlog_events`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY occurred_at ASC, id ASC"
	return query, args, nil
}

func scanEvents(rows *sql.Rows) ([]domain.Event, error) {
	result := make([]domain.Event, 0)
	for rows.Next() {
		var event domain.Event
		var eventType, occurredAt, payload string
		if err := rows.Scan(&event.ID, &event.BacklogID, &event.EpicID, &event.BacklogTitle, &event.Sequence, &eventType, &event.PayloadVersion, &event.Actor, &occurredAt, &payload); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		event.EventType = domain.EventType(eventType)
		// Persisted events may be unknown to this binary or have an invalid
		// payload. Keep the envelope and raw payload intact so the web layer can
		// classify the event without aborting the complete collection read.
		parsed, err := parseTimestamp("event occurred_at", occurredAt)
		if err != nil {
			return nil, err
		}
		event.OccurredAt = parsed
		event.Payload = []byte(payload)
		result = append(result, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read events: %w", err)
	}
	return result, nil
}
