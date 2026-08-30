package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
)

// ListDependencies returns all prerequisite edges for a Backlog.
func (s *Store) ListDependencies(ctx context.Context, backlogID int64) ([]domain.Dependency, error) {
	if err := domain.ValidateID("backlog_id", backlogID); err != nil {
		return nil, err
	}
	if s == nil || s.db == nil {
		return nil, errors.New("store is nil")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT backlog_id, backlog_title, depends_on_id, depends_on_title, depends_on_status, satisfied, created_by, created_at FROM v_backlog_dependencies WHERE backlog_id = ? ORDER BY depends_on_id`, backlogID)
	if err != nil {
		return nil, fmt.Errorf("list dependencies: %w", err)
	}
	defer rows.Close()
	return scanDependencies(rows)
}

// ListDependenciesTx returns all prerequisite edges inside the current transaction.
func (tx *Tx) ListDependenciesTx(ctx context.Context, backlogID int64) ([]domain.Dependency, error) {
	rows, err := tx.QueryContext(ctx, `SELECT backlog_id, backlog_title, depends_on_id, depends_on_title, depends_on_status, satisfied, created_by, created_at FROM v_backlog_dependencies WHERE backlog_id = ? ORDER BY depends_on_id`, backlogID)
	if err != nil {
		return nil, fmt.Errorf("list dependencies: %w", err)
	}
	defer rows.Close()
	return scanDependencies(rows)
}

// InsertDependency adds one dependency edge in the current transaction.
func (tx *Tx) InsertDependency(ctx context.Context, dependency domain.Dependency) error {
	if err := domain.ValidateID("backlog_id", dependency.BacklogID); err != nil {
		return err
	}
	if err := domain.ValidateID("depends_on_id", dependency.DependsOnID); err != nil {
		return err
	}
	if err := domain.ValidateActor("created_by", dependency.CreatedBy); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO backlog_dependencies(backlog_id, depends_on_id, created_by, created_at) VALUES (?, ?, ?, ?)`, dependency.BacklogID, dependency.DependsOnID, dependency.CreatedBy, formatTimestamp(dependency.CreatedAt)); err != nil {
		return fmt.Errorf("insert dependency %d -> %d: %w", dependency.BacklogID, dependency.DependsOnID, err)
	}
	return nil
}

// RemoveDependency removes one dependency edge in the current transaction.
func (tx *Tx) RemoveDependency(ctx context.Context, backlogID, dependsOnID int64) error {
	result, err := tx.ExecContext(ctx, `DELETE FROM backlog_dependencies WHERE backlog_id = ? AND depends_on_id = ?`, backlogID, dependsOnID)
	if err != nil {
		return fmt.Errorf("remove dependency %d -> %d: %w", backlogID, dependsOnID, err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check dependency removal: %w", err)
	}
	if count == 0 {
		return domain.ErrDependencyNotFound
	}
	return nil
}

// DependencyExists reports whether one edge exists in the current transaction.
func (tx *Tx) DependencyExists(ctx context.Context, backlogID, dependsOnID int64) (bool, error) {
	var marker int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM backlog_dependencies WHERE backlog_id = ? AND depends_on_id = ? LIMIT 1`, backlogID, dependsOnID).Scan(&marker)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check dependency %d -> %d: %w", backlogID, dependsOnID, err)
	}
	return true, nil
}

// HasUnsatisfiedDependencies reports whether an open Backlog has a non-done prerequisite.
func (tx *Tx) HasUnsatisfiedDependencies(ctx context.Context, backlogID int64) (bool, error) {
	var marker int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM backlog_dependencies d JOIN backlogs dep ON dep.id = d.depends_on_id WHERE d.backlog_id = ? AND dep.status <> ? LIMIT 1`, backlogID, domain.StatusDone).Scan(&marker)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check unfinished dependencies for %d: %w", backlogID, err)
	}
	return true, nil
}

// HasAnyDependency reports whether a Backlog has incoming or outgoing edges.
func (tx *Tx) HasAnyDependency(ctx context.Context, backlogID int64) (bool, error) {
	var marker int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM backlog_dependencies WHERE backlog_id = ? OR depends_on_id = ? LIMIT 1`, backlogID, backlogID).Scan(&marker)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check dependencies for %d: %w", backlogID, err)
	}
	return true, nil
}

// WouldCreateCycle checks reachability from dependsOnID to backlogID using the
// transaction's latest graph state.
func (tx *Tx) WouldCreateCycle(ctx context.Context, backlogID, dependsOnID int64) (bool, error) {
	var marker int
	err := tx.QueryRowContext(ctx, `WITH RECURSIVE reachable(id) AS (
        SELECT depends_on_id FROM backlog_dependencies WHERE backlog_id = ?
        UNION
        SELECT d.depends_on_id FROM backlog_dependencies d JOIN reachable r ON d.backlog_id = r.id
    ) SELECT 1 FROM reachable WHERE id = ? LIMIT 1`, dependsOnID, backlogID).Scan(&marker)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check dependency cycle: %w", err)
	}
	return true, nil
}

func scanDependencies(rows *sql.Rows) ([]domain.Dependency, error) {
	result := make([]domain.Dependency, 0)
	for rows.Next() {
		var dependency domain.Dependency
		var status string
		var satisfied int
		var createdAt string
		if err := rows.Scan(&dependency.BacklogID, &dependency.BacklogTitle, &dependency.DependsOnID, &dependency.DependsOnTitle, &status, &satisfied, &dependency.CreatedBy, &createdAt); err != nil {
			return nil, fmt.Errorf("scan dependency: %w", err)
		}
		dependency.DependsOnStatus = domain.Status(status)
		if err := dependency.DependsOnStatus.Validate(); err != nil {
			return nil, fmt.Errorf("scan dependency status: %w", err)
		}
		dependency.Satisfied = satisfied != 0
		parsed, err := parseTimestamp("dependency created_at", createdAt)
		if err != nil {
			return nil, err
		}
		dependency.CreatedAt = parsed
		result = append(result, dependency)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read dependencies: %w", err)
	}
	return result, nil
}
