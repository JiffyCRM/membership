package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/JiffyCRM/membership/internal/permission"
)

func (s *Postgres) ListPermissions(ctx context.Context) ([]Permission, error) {
	rows, err := s.pool.Query(ctx, query("permissions_list"), permission.Wildcard)
	if err != nil {
		return nil, fmt.Errorf("query permissions: %w", err)
	}
	defer rows.Close()

	permissions := make([]Permission, 0)
	for rows.Next() {
		var item Permission
		if err := rows.Scan(&item.ID, &item.Code, &item.Description); err != nil {
			return nil, fmt.Errorf("scan permission: %w", err)
		}
		permissions = append(permissions, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate permissions: %w", err)
	}
	return permissions, nil
}

func (s *Postgres) ListPermissionCodes(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, query("permission_codes_list"), permission.Wildcard)
	if err != nil {
		return nil, fmt.Errorf("query permission codes: %w", err)
	}
	defer rows.Close()

	codes := make([]string, 0)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, fmt.Errorf("scan permission code: %w", err)
		}
		codes = append(codes, code)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate permission codes: %w", err)
	}
	return codes, nil
}

func (s *Postgres) EffectivePermissions(ctx context.Context, organizationID, internalID uuid.UUID) ([]string, error) {
	rows, err := s.pool.Query(ctx, query("effective_permissions"), organizationID, internalID, permission.Wildcard)
	if err != nil {
		return nil, fmt.Errorf("query effective permissions: %w", err)
	}
	defer rows.Close()

	permissions := make([]string, 0)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, fmt.Errorf("scan effective permission: %w", err)
		}
		permissions = append(permissions, code)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate effective permissions: %w", err)
	}
	return permissions, nil
}
