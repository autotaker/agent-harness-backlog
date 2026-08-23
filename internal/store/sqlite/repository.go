package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
)

const backlogViewColumns = `
    id, epic_id, epic_title, title, description, status, availability,
    unsatisfied_dependency_count, created_by, assignee, version,
    created_at, updated_at, closed_at`

// CreateEpic inserts an Epic in the current transaction.
func (tx *Tx) CreateEpic(ctx context.Context, epic domain.Epic) (domain.Epic, error) {
	if err := epic.ValidateForCreate(); err != nil {
		return domain.Epic{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO epics(title, short_description, created_at, updated_at) VALUES (?, ?, ?, ?)`, epic.Title, optionalStringValue(epic.ShortDescription), formatTimestamp(epic.CreatedAt), formatTimestamp(epic.UpdatedAt))
	if err != nil {
		return domain.Epic{}, fmt.Errorf("insert epic: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.Epic{}, fmt.Errorf("read epic id: %w", err)
	}
	epics, err := tx.epicByID(ctx, id)
	if err != nil {
		return domain.Epic{}, err
	}
	return epics, nil
}

// UpdateEpic updates an Epic's mutable metadata.
func (tx *Tx) UpdateEpic(ctx context.Context, epicID int64, title string, shortDescription *string, updatedAt time.Time) (domain.Epic, error) {
	if err := domain.ValidateID("id", epicID); err != nil {
		return domain.Epic{}, err
	}
	if err := domain.ValidateTitle(title); err != nil {
		return domain.Epic{}, err
	}
	if err := domain.ValidateShortDescription(shortDescription); err != nil {
		return domain.Epic{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE epics SET title = ?, short_description = ?, updated_at = ? WHERE id = ?`, title, optionalStringValue(shortDescription), formatTimestamp(updatedAt), epicID)
	if err != nil {
		return domain.Epic{}, fmt.Errorf("update epic %d: %w", epicID, err)
	}
	if count, err := result.RowsAffected(); err != nil {
		return domain.Epic{}, fmt.Errorf("check epic %d update: %w", epicID, err)
	} else if count == 0 {
		if _, lookupErr := tx.epicByID(ctx, epicID); errors.Is(lookupErr, ErrNotFound) {
			return domain.Epic{}, fmt.Errorf("epic %d: %w", epicID, ErrNotFound)
		}
	}
	return tx.epicByID(ctx, epicID)
}

// GetEpic returns an Epic and its derived counts.
func (s *Store) GetEpic(ctx context.Context, epicID int64) (domain.Epic, error) {
	if err := domain.ValidateID("id", epicID); err != nil {
		return domain.Epic{}, err
	}
	if s == nil || s.db == nil {
		return domain.Epic{}, errors.New("store is nil")
	}
	return scanEpic(s.db.QueryRowContext(ctx, `SELECT id, title, short_description, created_at, updated_at, backlog_count, done_count, cancelled_count, derived_state FROM v_epics WHERE id = ?`, epicID))
}

// ListEpics returns all Epics in stable ID order.
func (s *Store) ListEpics(ctx context.Context) ([]domain.Epic, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store is nil")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, short_description, created_at, updated_at, backlog_count, done_count, cancelled_count, derived_state FROM v_epics ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list epics: %w", err)
	}
	defer rows.Close()
	return scanEpics(rows)
}

func (tx *Tx) epicByID(ctx context.Context, epicID int64) (domain.Epic, error) {
	return scanEpic(tx.QueryRowContext(ctx, `SELECT id, title, short_description, created_at, updated_at, backlog_count, done_count, cancelled_count, derived_state FROM v_epics WHERE id = ?`, epicID))
}

// GetEpicTx returns an Epic inside the current transaction.
func (tx *Tx) GetEpicTx(ctx context.Context, epicID int64) (domain.Epic, error) {
	return tx.epicByID(ctx, epicID)
}

func scanEpic(row *sql.Row) (domain.Epic, error) {
	var epic domain.Epic
	var shortDescription sql.NullString
	var createdAt, updatedAt string
	if err := row.Scan(&epic.ID, &epic.Title, &shortDescription, &createdAt, &updatedAt, &epic.BacklogCount, &epic.DoneCount, &epic.CancelledCount, &epic.DerivedState); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Epic{}, ErrNotFound
		}
		return domain.Epic{}, fmt.Errorf("scan epic: %w", err)
	}
	var err error
	epicShortDescription := nullableString(shortDescription)
	epicCreatedAt, err := parseTimestamp("epic created_at", createdAt)
	if err != nil {
		return domain.Epic{}, err
	}
	epicUpdatedAt, err := parseTimestamp("epic updated_at", updatedAt)
	if err != nil {
		return domain.Epic{}, err
	}
	result := domain.Epic{ID: epic.ID, Title: epic.Title, ShortDescription: epicShortDescription, CreatedAt: epicCreatedAt, UpdatedAt: epicUpdatedAt, BacklogCount: epic.BacklogCount, DoneCount: epic.DoneCount, CancelledCount: epic.CancelledCount, DerivedState: epic.DerivedState}
	return result, nil
}

func scanEpics(rows *sql.Rows) ([]domain.Epic, error) {
	result := make([]domain.Epic, 0)
	for rows.Next() {
		var epic domain.Epic
		var shortDescription sql.NullString
		var createdAt, updatedAt string
		if err := rows.Scan(&epic.ID, &epic.Title, &shortDescription, &createdAt, &updatedAt, &epic.BacklogCount, &epic.DoneCount, &epic.CancelledCount, &epic.DerivedState); err != nil {
			return nil, fmt.Errorf("scan epic: %w", err)
		}
		var err error
		epic.ShortDescription = nullableString(shortDescription)
		epic.CreatedAt, err = parseTimestamp("epic created_at", createdAt)
		if err != nil {
			return nil, err
		}
		epic.UpdatedAt, err = parseTimestamp("epic updated_at", updatedAt)
		if err != nil {
			return nil, err
		}
		result = append(result, epic)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read epics: %w", err)
	}
	return result, nil
}

// BacklogFilter selects Backlogs for list/read-model operations.
type BacklogFilter struct {
	EpicID       *int64
	Statuses     []domain.Status
	Assignee     *string
	Unassigned   bool
	Availability *domain.Availability
	Active       bool
}

// ListBacklogs returns Backlogs using only allowlisted filter columns.
func (s *Store) ListBacklogs(ctx context.Context, filter BacklogFilter) ([]domain.Backlog, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store is nil")
	}
	query, args, err := buildBacklogListQuery(filter)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list backlogs: %w", err)
	}
	defer rows.Close()
	return scanBacklogs(rows)
}

// GetBacklog returns one Backlog with derived availability.
func (s *Store) GetBacklog(ctx context.Context, backlogID int64) (domain.Backlog, error) {
	if err := domain.ValidateID("id", backlogID); err != nil {
		return domain.Backlog{}, err
	}
	if s == nil || s.db == nil {
		return domain.Backlog{}, errors.New("store is nil")
	}
	return scanBacklog(s.db.QueryRowContext(ctx, `SELECT `+backlogViewColumns+` FROM v_backlogs WHERE id = ?`, backlogID))
}

func (tx *Tx) backlogByID(ctx context.Context, backlogID int64) (domain.Backlog, error) {
	return scanBacklog(tx.QueryRowContext(ctx, `SELECT `+backlogViewColumns+` FROM v_backlogs WHERE id = ?`, backlogID))
}

// GetBacklogTx returns a Backlog inside the current transaction.
func (tx *Tx) GetBacklogTx(ctx context.Context, backlogID int64) (domain.Backlog, error) {
	return tx.backlogByID(ctx, backlogID)
}

// CreateBacklog inserts a new open Backlog projection. Its event is written by the application service.
func (tx *Tx) CreateBacklog(ctx context.Context, backlog domain.Backlog) (domain.Backlog, error) {
	if err := backlog.ValidateForCreate(); err != nil {
		return domain.Backlog{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO backlogs(epic_id, title, description, status, created_by, assignee, version, created_at, updated_at, closed_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)`, backlog.EpicID, backlog.Title, backlog.Description, backlog.Status, backlog.CreatedBy, optionalStringValue(backlog.Assignee), backlog.Version, formatTimestamp(backlog.CreatedAt), formatTimestamp(backlog.UpdatedAt))
	if err != nil {
		return domain.Backlog{}, fmt.Errorf("insert backlog: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.Backlog{}, fmt.Errorf("read backlog id: %w", err)
	}
	return tx.backlogByID(ctx, id)
}

// UpdateBacklogProjection applies a version-checked projection update.
func (tx *Tx) UpdateBacklogProjection(ctx context.Context, backlog domain.Backlog, expectedVersion int64, eventCount int, updatedAt time.Time) (domain.Backlog, error) {
	if err := backlog.Validate(); err != nil {
		return domain.Backlog{}, err
	}
	if expectedVersion < 1 || eventCount < 0 {
		return domain.Backlog{}, fmt.Errorf("%w: invalid version update", domain.ErrInvalidInput)
	}
	result, err := tx.ExecContext(ctx, `UPDATE backlogs SET epic_id = ?, title = ?, description = ?, status = ?, assignee = ?, version = ?, updated_at = ?, closed_at = ? WHERE id = ? AND version = ?`, backlog.EpicID, backlog.Title, backlog.Description, backlog.Status, optionalStringValue(backlog.Assignee), expectedVersion+int64(eventCount), formatTimestamp(updatedAt), optionalTimeValue(backlog.ClosedAt), backlog.ID, expectedVersion)
	if err != nil {
		return domain.Backlog{}, fmt.Errorf("update backlog %d: %w", backlog.ID, err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return domain.Backlog{}, fmt.Errorf("check backlog %d update: %w", backlog.ID, err)
	}
	if count == 0 {
		current, lookupErr := tx.backlogByID(ctx, backlog.ID)
		if errors.Is(lookupErr, ErrNotFound) {
			return domain.Backlog{}, fmt.Errorf("backlog %d: %w", backlog.ID, ErrNotFound)
		}
		if lookupErr != nil {
			return domain.Backlog{}, lookupErr
		}
		return domain.Backlog{}, &VersionConflictError{BacklogID: backlog.ID, Expected: expectedVersion, Actual: current.Version}
	}
	return tx.backlogByID(ctx, backlog.ID)
}

// UpdateBacklogTimestamp increments no version and is used when a comment changes the aggregate.
func (tx *Tx) UpdateBacklogTimestamp(ctx context.Context, backlogID, expectedVersion int64, updatedAt time.Time) error {
	result, err := tx.ExecContext(ctx, `UPDATE backlogs SET version = ?, updated_at = ? WHERE id = ? AND version = ?`, expectedVersion+1, formatTimestamp(updatedAt), backlogID, expectedVersion)
	if err != nil {
		return fmt.Errorf("update backlog %d timestamp: %w", backlogID, err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check backlog %d timestamp: %w", backlogID, err)
	}
	if count == 0 {
		current, lookupErr := tx.backlogByID(ctx, backlogID)
		if errors.Is(lookupErr, ErrNotFound) {
			return fmt.Errorf("backlog %d: %w", backlogID, ErrNotFound)
		}
		if lookupErr != nil {
			return lookupErr
		}
		return &VersionConflictError{BacklogID: backlogID, Expected: expectedVersion, Actual: current.Version}
	}
	return nil
}

func buildBacklogListQuery(filter BacklogFilter) (string, []any, error) {
	conditions := make([]string, 0, 4)
	args := make([]any, 0, 4)
	if filter.EpicID != nil {
		if err := domain.ValidateID("epic_id", *filter.EpicID); err != nil {
			return "", nil, err
		}
		conditions = append(conditions, "epic_id = ?")
		args = append(args, *filter.EpicID)
	}
	if len(filter.Statuses) > 0 {
		placeholders := make([]string, 0, len(filter.Statuses))
		for _, status := range filter.Statuses {
			if err := status.Validate(); err != nil {
				return "", nil, err
			}
			placeholders = append(placeholders, "?")
			args = append(args, status)
		}
		conditions = append(conditions, "status IN ("+strings.Join(placeholders, ", ")+")")
	}
	if filter.Active {
		conditions = append(conditions, "status IN (?, ?)")
		args = append(args, domain.StatusOpen, domain.StatusInProgress)
	}
	if filter.Assignee != nil {
		if err := domain.ValidateActor("assignee", *filter.Assignee); err != nil {
			return "", nil, err
		}
		conditions = append(conditions, "assignee = ?")
		args = append(args, *filter.Assignee)
	}
	if filter.Unassigned {
		conditions = append(conditions, "assignee IS NULL")
	}
	if filter.Availability != nil {
		if *filter.Availability != domain.AvailabilityActionable && *filter.Availability != domain.AvailabilityBlocked {
			return "", nil, fmt.Errorf("%w: invalid availability", domain.ErrInvalidInput)
		}
		conditions = append(conditions, "availability = ?")
		args = append(args, *filter.Availability)
	}
	query := `SELECT ` + backlogViewColumns + ` FROM v_backlogs`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += ` ORDER BY epic_id ASC,
        CASE status WHEN 'open' THEN 1 WHEN 'in_progress' THEN 2 WHEN 'done' THEN 3 ELSE 4 END,
        id ASC`
	return query, args, nil
}

func scanBacklogs(rows *sql.Rows) ([]domain.Backlog, error) {
	result := make([]domain.Backlog, 0)
	for rows.Next() {
		backlog, err := scanBacklogValues(rows.Scan)
		if err != nil {
			return nil, err
		}
		result = append(result, backlog)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read backlogs: %w", err)
	}
	return result, nil
}

func scanBacklog(row *sql.Row) (domain.Backlog, error) {
	backlog, err := scanBacklogValues(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Backlog{}, ErrNotFound
	}
	return backlog, err
}

func scanBacklogValues(scan func(...any) error) (domain.Backlog, error) {
	var backlog domain.Backlog
	var status, createdAt, updatedAt string
	var epicTitle, createdBy string
	var availability, assignee, closedAt sql.NullString
	if err := scan(&backlog.ID, &backlog.EpicID, &epicTitle, &backlog.Title, &backlog.Description, &status, &availability, &backlog.UnsatisfiedDependencyCount, &createdBy, &assignee, &backlog.Version, &createdAt, &updatedAt, &closedAt); err != nil {
		return domain.Backlog{}, fmt.Errorf("scan backlog: %w", err)
	}
	backlog.EpicTitle = epicTitle
	backlog.CreatedBy = createdBy
	backlog.Assignee = nullableString(assignee)
	statusValue := domain.Status(status)
	if err := statusValue.Validate(); err != nil {
		return domain.Backlog{}, fmt.Errorf("scan backlog status: %w", domain.ErrInvalidStatus)
	} else {
		backlog.Status = statusValue
	}
	if availability.Valid {
		value := domain.Availability(availability.String)
		backlog.Availability = &value
	}
	var err error
	backlog.CreatedAt, err = parseTimestamp("backlog created_at", createdAt)
	if err != nil {
		return domain.Backlog{}, err
	}
	backlog.UpdatedAt, err = parseTimestamp("backlog updated_at", updatedAt)
	if err != nil {
		return domain.Backlog{}, err
	}
	if closedAt.Valid {
		parsed, parseErr := parseTimestamp("backlog closed_at", closedAt.String)
		if parseErr != nil {
			return domain.Backlog{}, parseErr
		}
		backlog.ClosedAt = &parsed
	}
	return backlog, nil
}

func optionalStringValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func optionalTimeValue(value *time.Time) any {
	if value == nil {
		return nil
	}
	return formatTimestamp(*value)
}
