package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

func (s *Postgres) ListMembers(ctx context.Context, organizationID uuid.UUID, statusFilter string) ([]Member, error) {
	rows, err := s.pool.Query(ctx, query("member_list"), organizationID, statusFilter)
	if err != nil {
		return nil, fmt.Errorf("query members: %w", err)
	}
	defer rows.Close()

	members := make([]Member, 0)
	memberIndex := make(map[uuid.UUID]int)
	for rows.Next() {
		member, err := scanMemberRow(rows)
		if err != nil {
			return nil, err
		}
		memberIndex[member.InternalID] = len(members)
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate members: %w", err)
	}

	roles, err := s.ListRoles(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	roleByID := make(map[uuid.UUID]Role, len(roles))
	for _, role := range roles {
		roleByID[role.ID] = role
	}

	assignmentRows, err := s.pool.Query(ctx, query("user_role_list_for_organization"), organizationID)
	if err != nil {
		return nil, fmt.Errorf("query member roles: %w", err)
	}
	defer assignmentRows.Close()

	for assignmentRows.Next() {
		var internalID, roleID uuid.UUID
		if err := assignmentRows.Scan(&internalID, &roleID); err != nil {
			return nil, fmt.Errorf("scan member role: %w", err)
		}
		index, ok := memberIndex[internalID]
		if !ok {
			continue
		}
		if role, ok := roleByID[roleID]; ok {
			members[index].Roles = append(members[index].Roles, role)
		}
	}
	if err := assignmentRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate member roles: %w", err)
	}

	for i := range members {
		members[i].HighestPosition = highestPosition(members[i].Roles)
	}
	return members, nil
}

func (s *Postgres) GetMember(ctx context.Context, organizationID, internalID uuid.UUID) (Member, error) {
	return getMember(ctx, s.pool, organizationID, internalID)
}

func (s *Postgres) UpdateMemberStatus(ctx context.Context, organizationID, internalID uuid.UUID, status string) (Member, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Member{}, fmt.Errorf("begin member status transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	member, err := scanMemberRow(tx.QueryRow(ctx, query("member_update_status"), organizationID, internalID, status))
	if err != nil {
		return Member{}, err
	}

	member, err = attachMemberRoles(ctx, tx, member)
	if err != nil {
		return Member{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Member{}, fmt.Errorf("commit member status transaction: %w", err)
	}
	return member, nil
}

func (s *Postgres) RemoveMember(ctx context.Context, organizationID, internalID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, query("member_delete"), organizationID, internalID)
	if err != nil {
		return fmt.Errorf("delete member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Postgres) IsActiveMember(ctx context.Context, organizationID, internalID uuid.UUID) (bool, error) {
	var active bool
	if err := s.pool.QueryRow(ctx, query("member_is_active"), organizationID, internalID).Scan(&active); err != nil {
		return false, fmt.Errorf("check active member: %w", err)
	}
	return active, nil
}

func getMember(ctx context.Context, q querier, organizationID, internalID uuid.UUID) (Member, error) {
	member, err := scanMemberRow(q.QueryRow(ctx, query("member_get"), organizationID, internalID))
	if err != nil {
		return Member{}, err
	}
	return attachMemberRoles(ctx, q, member)
}

func attachMemberRoles(ctx context.Context, q querier, member Member) (Member, error) {
	roles, err := rolesForMember(ctx, q, member.OrganizationID, member.InternalID)
	if err != nil {
		return Member{}, err
	}
	member.Roles = roles
	member.HighestPosition = highestPosition(roles)
	return member, nil
}

func ensureMemberExists(ctx context.Context, q querier, organizationID, internalID uuid.UUID) error {
	var exists bool
	if err := q.QueryRow(ctx, query("member_exists"), organizationID, internalID).Scan(&exists); err != nil {
		return fmt.Errorf("check member exists: %w", err)
	}
	if !exists {
		return ErrNotFound
	}
	return nil
}
