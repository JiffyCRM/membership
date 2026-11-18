package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

func (s *Postgres) AssignRoles(ctx context.Context, organizationID, internalID uuid.UUID, roleIDs []uuid.UUID, assignedBy uuid.UUID) (Member, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Member{}, fmt.Errorf("begin assign roles transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := lockOrganization(ctx, tx, organizationID); err != nil {
		return Member{}, err
	}
	if err := ensureMemberExists(ctx, tx, organizationID, internalID); err != nil {
		return Member{}, err
	}
	if err := ensureAssignableRoles(ctx, tx, organizationID, roleIDs); err != nil {
		return Member{}, err
	}

	if _, err := tx.Exec(ctx, query("user_role_assign"), organizationID, internalID, assignedBy, roleIDs); err != nil {
		return Member{}, fmt.Errorf("insert user roles: %w", err)
	}

	if _, err := tx.Exec(ctx, query("member_touch"), organizationID, internalID); err != nil {
		return Member{}, fmt.Errorf("touch member: %w", err)
	}

	member, err := getMember(ctx, tx, organizationID, internalID)
	if err != nil {
		return Member{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Member{}, fmt.Errorf("commit assign roles transaction: %w", err)
	}
	return member, nil
}

func (s *Postgres) RemoveRoles(ctx context.Context, organizationID, internalID uuid.UUID, roleIDs []uuid.UUID) (Member, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Member{}, fmt.Errorf("begin remove roles transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := lockOrganization(ctx, tx, organizationID); err != nil {
		return Member{}, err
	}
	if err := ensureMemberExists(ctx, tx, organizationID, internalID); err != nil {
		return Member{}, err
	}

	if _, err := tx.Exec(ctx, query("user_role_remove"), organizationID, internalID, roleIDs); err != nil {
		return Member{}, fmt.Errorf("delete user roles: %w", err)
	}

	if _, err := tx.Exec(ctx, query("member_touch"), organizationID, internalID); err != nil {
		return Member{}, fmt.Errorf("touch member: %w", err)
	}

	member, err := getMember(ctx, tx, organizationID, internalID)
	if err != nil {
		return Member{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Member{}, fmt.Errorf("commit remove roles transaction: %w", err)
	}
	return member, nil
}

func ensureAssignableRoles(ctx context.Context, q querier, organizationID uuid.UUID, roleIDs []uuid.UUID) error {
	unique := dedupeUUIDs(roleIDs)
	if len(unique) == 0 {
		return nil
	}

	var count int
	if err := q.QueryRow(ctx, query("roles_assignable_count"), organizationID, unique).Scan(&count); err != nil {
		return fmt.Errorf("check assignable roles: %w", err)
	}
	if count != len(unique) {
		return ErrNotFound
	}
	return nil
}
