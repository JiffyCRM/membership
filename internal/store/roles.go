package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

func (s *Postgres) ListRoles(ctx context.Context, organizationID uuid.UUID) ([]Role, error) {
	return listRoles(ctx, s.pool, organizationID)
}

func (s *Postgres) GetRole(ctx context.Context, organizationID, roleID uuid.UUID) (Role, error) {
	return getRole(ctx, s.pool, organizationID, roleID)
}

func (s *Postgres) GetRolesByIDs(ctx context.Context, organizationID uuid.UUID, roleIDs []uuid.UUID) ([]Role, error) {
	return getRolesByIDs(ctx, s.pool, organizationID, roleIDs)
}

func (s *Postgres) CreateRole(ctx context.Context, input CreateRoleInput) (Role, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Role{}, fmt.Errorf("begin create role transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := lockOrganization(ctx, tx, input.OrganizationID); err != nil {
		return Role{}, err
	}

	// Assign the new role the next position in the hierarchy:
	// 0 = Owner (fixed), 1 = first user role, 2 = second user role, etc.
	// @everyone is fixed at 1000000 (lowest rank).
	// New roles get the next sequential integer: count of existing user roles + 1,
	// so the number always increases by 1 without renumbering existing roles.
	// QueryRow reads the single COUNT row and releases the connection, so the
	// following inserts on this transaction are not blocked by an open rows set.
	var userRoleCount int32
	if err := tx.QueryRow(ctx, query("role_user_count"), input.OrganizationID).Scan(&userRoleCount); err != nil {
		return Role{}, fmt.Errorf("count user roles: %w", err)
	}
	position := userRoleCount + 1

	// The membership service enforces that a role's position must be lower
	// than the actor's highest role. Since actor positions are typically
	// very large (e.g. 1000000), the newly assigned position will always
	// satisfy this constraint.

	role, err := scanRoleRow(tx.QueryRow(ctx, query("role_create"), input.ID, input.OrganizationID, input.Name, position, input.Color, input.Hoist, input.Mentionable))
	if err != nil {
		if constraint, ok := uniqueConstraint(err); ok {
			if constraint == "role_organization_name_unique" {
				return Role{}, ErrAlreadyExists
			}
			return Role{}, ErrConflict
		}
		return Role{}, fmt.Errorf("insert role: %w", err)
	}

	if err := insertRolePermissions(ctx, tx, role.ID, input.Permissions); err != nil {
		return Role{}, err
	}

	permissions, err := loadRolePermissions(ctx, tx, input.OrganizationID, []uuid.UUID{role.ID})
	if err != nil {
		return Role{}, err
	}
	role.Permissions = permissions[role.ID]

	if err := tx.Commit(ctx); err != nil {
		return Role{}, fmt.Errorf("commit create role transaction: %w", err)
	}
	return role, nil
}

func (s *Postgres) UpdateRole(ctx context.Context, input UpdateRoleInput) (Role, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Role{}, fmt.Errorf("begin update role transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := lockOrganization(ctx, tx, input.OrganizationID); err != nil {
		return Role{}, err
	}

	colorSet := input.Color != nil
	colorValue := ""
	if input.Color != nil {
		colorValue = *input.Color
	}

	role, err := scanRoleRow(tx.QueryRow(ctx, query("role_update"), input.OrganizationID, input.RoleID, optionalString(input.Name), colorSet, colorValue,
		optionalBool(input.Hoist), optionalBool(input.Mentionable)))
	if err != nil {
		if constraint, ok := uniqueConstraint(err); ok {
			if constraint == "role_organization_name_unique" {
				return Role{}, ErrAlreadyExists
			}
			return Role{}, ErrConflict
		}
		return Role{}, err
	}

	if input.ReplacePermissions {
		if _, err := tx.Exec(ctx, query("role_delete_permissions"), role.ID); err != nil {
			return Role{}, fmt.Errorf("clear role permissions: %w", err)
		}
		if err := insertRolePermissions(ctx, tx, role.ID, input.Permissions); err != nil {
			return Role{}, err
		}
	}

	permissions, err := loadRolePermissions(ctx, tx, input.OrganizationID, []uuid.UUID{role.ID})
	if err != nil {
		return Role{}, err
	}
	role.Permissions = permissions[role.ID]

	if err := tx.Commit(ctx); err != nil {
		return Role{}, fmt.Errorf("commit update role transaction: %w", err)
	}
	return role, nil
}

func (s *Postgres) DeleteRole(ctx context.Context, organizationID, roleID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete role transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := lockOrganization(ctx, tx, organizationID); err != nil {
		return err
	}

	tag, err := tx.Exec(ctx, query("role_delete"), organizationID, roleID)
	if err != nil {
		return fmt.Errorf("delete role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit delete role transaction: %w", err)
	}
	return nil
}
