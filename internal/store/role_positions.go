package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

func (s *Postgres) ReorderRoles(ctx context.Context, organizationID uuid.UUID, roleIDs []uuid.UUID, actorPosition int32) ([]Role, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin reorder roles transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := lockOrganization(ctx, tx, organizationID); err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, query("role_list_manageable_ids"), organizationID, actorPosition)
	if err != nil {
		return nil, fmt.Errorf("load manageable roles: %w", err)
	}

	manageable := make(map[uuid.UUID]bool)
	for rows.Next() {
		var roleID uuid.UUID
		if err := rows.Scan(&roleID); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan manageable role: %w", err)
		}
		manageable[roleID] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate manageable roles: %w", err)
	}

	if len(manageable) != len(roleIDs) {
		return nil, ErrConflict
	}
	seen := make(map[uuid.UUID]bool, len(roleIDs))
	for _, roleID := range roleIDs {
		if !manageable[roleID] || seen[roleID] {
			return nil, ErrConflict
		}
		seen[roleID] = true
	}

	if _, err := tx.Exec(ctx, query("role_position_defer_constraint")); err != nil {
		return nil, fmt.Errorf("defer role position constraint: %w", err)
	}

	if _, err := tx.Exec(ctx, query("role_reorder"), organizationID, roleIDs); err != nil {
		return nil, fmt.Errorf("apply role positions: %w", err)
	}

	roles, err := listRoles(ctx, tx, organizationID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit reorder roles transaction: %w", err)
	}
	return roles, nil
}

func occupiedPositions(ctx context.Context, q querier, organizationID uuid.UUID, actorPosition int32) (map[int32]bool, error) {
	rows, err := q.Query(ctx, query("role_positions_occupied"), organizationID, actorPosition)
	if err != nil {
		return nil, fmt.Errorf("query role positions: %w", err)
	}
	defer rows.Close()

	occupied := make(map[int32]bool)
	for rows.Next() {
		var position int32
		if err := rows.Scan(&position); err != nil {
			return nil, fmt.Errorf("scan role position: %w", err)
		}
		occupied[position] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate role positions: %w", err)
	}
	return occupied, nil
}

func chooseRolePosition(requested *int32, actorPosition int32, occupied map[int32]bool) (int32, error) {
	if requested != nil {
		position := *requested
		if position < 1 || position >= actorPosition || occupied[position] {
			return 0, ErrNoRolePosition
		}
		return position, nil
	}

	for position := actorPosition - 1; position >= 1; position-- {
		if !occupied[position] {
			return position, nil
		}
	}
	return 0, ErrNoRolePosition
}
