package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func getRolesByIDs(ctx context.Context, q querier, organizationID uuid.UUID, roleIDs []uuid.UUID) ([]Role, error) {
	unique := dedupeUUIDs(roleIDs)
	if len(unique) == 0 {
		return []Role{}, nil
	}

	rows, err := q.Query(ctx, query("roles_get_by_ids"), organizationID, unique)
	if err != nil {
		return nil, fmt.Errorf("query roles: %w", err)
	}
	defer rows.Close()

	roles := make([]Role, 0, len(unique))
	ids := make([]uuid.UUID, 0, len(unique))
	for rows.Next() {
		role, err := scanRoleRow(rows)
		if err != nil {
			return nil, err
		}
		roles = append(roles, role)
		ids = append(ids, role.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate roles: %w", err)
	}

	permissions, err := loadRolePermissions(ctx, q, organizationID, ids)
	if err != nil {
		return nil, err
	}
	for i := range roles {
		roles[i].Permissions = permissions[roles[i].ID]
	}
	return roles, nil
}

func listRoles(ctx context.Context, q querier, organizationID uuid.UUID) ([]Role, error) {
	rows, err := q.Query(ctx, query("roles_list"), organizationID)
	if err != nil {
		return nil, fmt.Errorf("query roles: %w", err)
	}
	defer rows.Close()

	roles := make([]Role, 0)
	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		role, err := scanRoleRow(rows)
		if err != nil {
			return nil, err
		}
		roles = append(roles, role)
		ids = append(ids, role.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate roles: %w", err)
	}

	permissions, err := loadRolePermissions(ctx, q, organizationID, ids)
	if err != nil {
		return nil, err
	}
	for i := range roles {
		roles[i].Permissions = permissions[roles[i].ID]
	}
	return roles, nil
}

func getRole(ctx context.Context, q querier, organizationID, roleID uuid.UUID) (Role, error) {
	role, err := scanRoleRow(q.QueryRow(ctx, query("role_get"), organizationID, roleID))
	if err != nil {
		return Role{}, err
	}

	permissions, err := loadRolePermissions(ctx, q, organizationID, []uuid.UUID{role.ID})
	if err != nil {
		return Role{}, err
	}
	role.Permissions = permissions[role.ID]
	return role, nil
}

func rolesForMember(ctx context.Context, q querier, organizationID, internalID uuid.UUID) ([]Role, error) {
	rows, err := q.Query(ctx, query("roles_for_member"), organizationID, internalID)
	if err != nil {
		return nil, fmt.Errorf("query member roles: %w", err)
	}
	defer rows.Close()

	roles := make([]Role, 0)
	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		role, err := scanRoleRow(rows)
		if err != nil {
			return nil, err
		}
		roles = append(roles, role)
		ids = append(ids, role.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate member roles: %w", err)
	}

	permissions, err := loadRolePermissions(ctx, q, organizationID, ids)
	if err != nil {
		return nil, err
	}
	for i := range roles {
		roles[i].Permissions = permissions[roles[i].ID]
	}
	return roles, nil
}

func loadRolePermissions(ctx context.Context, q querier, organizationID uuid.UUID, roleIDs []uuid.UUID) (map[uuid.UUID][]string, error) {
	result := make(map[uuid.UUID][]string, len(roleIDs))
	if len(roleIDs) == 0 {
		return result, nil
	}

	rows, err := q.Query(ctx, query("role_permissions_list"), organizationID, roleIDs)
	if err != nil {
		return nil, fmt.Errorf("query role permissions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var roleID uuid.UUID
		var code string
		if err := rows.Scan(&roleID, &code); err != nil {
			return nil, fmt.Errorf("scan role permission: %w", err)
		}
		result[roleID] = append(result[roleID], code)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate role permissions: %w", err)
	}
	return result, nil
}

func insertRolePermissions(ctx context.Context, q querier, roleID uuid.UUID, codes []string) error {
	codes = dedupeStrings(codes)
	if len(codes) == 0 {
		return nil
	}

	tag, err := q.Exec(ctx, query("role_permissions_insert"), roleID, codes)
	if err != nil {
		return fmt.Errorf("insert role permissions: %w", err)
	}
	if tag.RowsAffected() != int64(len(codes)) {
		return ErrUnknownPermission
	}
	return nil
}

func scanRoleRow(row rowScanner) (Role, error) {
	var role Role
	var color *string
	if err := row.Scan(
		&role.ID,
		&role.OrganizationID,
		&role.Name,
		&role.Position,
		&role.IsEveryone,
		&role.IsDefault,
		&color,
		&role.Hoist,
		&role.Mentionable,
		&role.CreatedAt,
		&role.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Role{}, ErrNotFound
		}
		return Role{}, err
	}
	if color != nil {
		role.Color = *color
	}
	return role, nil
}
