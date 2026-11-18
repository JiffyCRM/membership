package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/JiffyCRM/membership/internal/permission"
)

func (s *Postgres) CreateOrganization(ctx context.Context, input CreateOrganizationInput) (Organization, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Organization{}, fmt.Errorf("begin create organization transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	org, err := scanOrganization(tx.QueryRow(ctx, query("organization_create"), input.ID, input.Name, input.Slug))
	if err != nil {
		if constraint, ok := uniqueConstraint(err); ok && constraint == "organization_slug_unique" {
			return Organization{}, ErrAlreadyExists
		}
		return Organization{}, err
	}

	everyoneID := newID()
	if _, err := tx.Exec(ctx, query("role_create_everyone"), everyoneID, org.ID, EveryonePosition); err != nil {
		return Organization{}, fmt.Errorf("insert everyone role: %w", err)
	}
	if err := insertRolePermissions(ctx, tx, everyoneID, permission.Everyone); err != nil {
		return Organization{}, fmt.Errorf("seed everyone permissions: %w", err)
	}

	ownerID := newID()
	if _, err := tx.Exec(ctx, query("role_create_owner"), ownerID, org.ID, OwnerPosition); err != nil {
		return Organization{}, fmt.Errorf("insert owner role: %w", err)
	}
	if err := insertRolePermissions(ctx, tx, ownerID, []string{permission.Wildcard}); err != nil {
		return Organization{}, fmt.Errorf("seed owner permissions: %w", err)
	}

	if _, err := tx.Exec(ctx, query("member_create_owner"), org.ID, input.CreatorID); err != nil {
		return Organization{}, fmt.Errorf("insert creator membership: %w", err)
	}
	if _, err := tx.Exec(ctx, query("user_role_create_owner"), org.ID, input.CreatorID, ownerID); err != nil {
		return Organization{}, fmt.Errorf("assign owner role: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Organization{}, fmt.Errorf("commit create organization transaction: %w", err)
	}

	return org, nil
}

func (s *Postgres) GetOrganization(ctx context.Context, organizationID uuid.UUID) (Organization, error) {
	return scanOrganization(s.pool.QueryRow(ctx, query("organization_get"), organizationID))
}

func (s *Postgres) UpdateOrganization(ctx context.Context, organizationID uuid.UUID, input UpdateOrganizationInput) (Organization, error) {
	slugSet := input.Slug != nil
	slugValue := ""
	if input.Slug != nil {
		slugValue = *input.Slug
	}

	org, err := scanOrganization(s.pool.QueryRow(ctx, query("organization_update"), organizationID, optionalString(input.Name), slugSet, slugValue, optionalString(input.Status)))
	if err != nil {
		if constraint, ok := uniqueConstraint(err); ok && constraint == "organization_slug_unique" {
			return Organization{}, ErrAlreadyExists
		}
		return Organization{}, err
	}
	return org, nil
}

func (s *Postgres) ListOrganizationsForUser(ctx context.Context, internalID uuid.UUID) ([]Organization, error) {
	rows, err := s.pool.Query(ctx, query("organization_list_for_user"), internalID)
	if err != nil {
		return nil, fmt.Errorf("query organizations for user: %w", err)
	}
	defer rows.Close()

	organizations := make([]Organization, 0)
	for rows.Next() {
		org, err := scanOrganizationRow(rows)
		if err != nil {
			return nil, err
		}
		organizations = append(organizations, org)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate organizations: %w", err)
	}
	return organizations, nil
}
