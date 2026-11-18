package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Postgres) CreateInvitation(ctx context.Context, input CreateInvitationInput) (Invitation, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invitation{}, fmt.Errorf("begin create invitation transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := lockOrganization(ctx, tx, input.OrganizationID); err != nil {
		return Invitation{}, err
	}

	if _, err := tx.Exec(ctx, query("invitation_expire_for_email"), input.OrganizationID, input.EmailHash); err != nil {
		return Invitation{}, fmt.Errorf("expire stale invitation: %w", err)
	}

	invitation, err := scanInvitationRow(tx.QueryRow(ctx, query("invitation_create"), input.ID, input.OrganizationID, input.EmailHash, input.InvitedInternalID,
		input.InvitedBy, input.TokenHash, input.ExpiresAt))
	if err != nil {
		if constraint, ok := uniqueConstraint(err); ok {
			if constraint == "organization_invitation_pending_email_unique" {
				return Invitation{}, ErrInvitationExists
			}
			return Invitation{}, ErrConflict
		}
		return Invitation{}, fmt.Errorf("insert invitation: %w", err)
	}

	if len(input.RoleIDs) > 0 {
		if _, err := tx.Exec(ctx, query("invitation_roles_create"), input.OrganizationID, invitation.ID, dedupeUUIDs(input.RoleIDs)); err != nil {
			return Invitation{}, fmt.Errorf("insert invitation roles: %w", err)
		}
	}

	roles, err := loadInvitationRoles(ctx, tx, input.OrganizationID, []uuid.UUID{invitation.ID})
	if err != nil {
		return Invitation{}, err
	}
	invitation.Roles = roles[invitation.ID]

	if err := tx.Commit(ctx); err != nil {
		return Invitation{}, fmt.Errorf("commit create invitation transaction: %w", err)
	}
	return invitation, nil
}

func (s *Postgres) GetInvitationByTokenHash(ctx context.Context, tokenHash []byte) (Invitation, error) {
	invitation, err := scanInvitationRow(s.pool.QueryRow(ctx, query("invitation_get_by_token_hash"), tokenHash))
	if err != nil {
		return Invitation{}, err
	}

	roles, err := loadInvitationRoles(ctx, s.pool, invitation.OrganizationID, []uuid.UUID{invitation.ID})
	if err != nil {
		return Invitation{}, err
	}
	invitation.Roles = roles[invitation.ID]
	return invitation, nil
}

func (s *Postgres) AcceptInvitation(ctx context.Context, invitationID, internalID uuid.UUID) (Member, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Member{}, fmt.Errorf("begin accept invitation transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var organizationID, invitedBy uuid.UUID
	var status string
	var expiresAt time.Time
	if err := tx.QueryRow(ctx, query("invitation_get_for_update"), invitationID).Scan(&organizationID, &invitedBy, &status, &expiresAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Member{}, ErrNotFound
		}
		return Member{}, fmt.Errorf("load invitation for update: %w", err)
	}

	if status != "pending" {
		return Member{}, ErrInvitationNotPending
	}
	if !expiresAt.After(time.Now()) {
		if _, err := tx.Exec(ctx, query("invitation_mark_expired"), invitationID); err != nil {
			return Member{}, fmt.Errorf("mark invitation expired: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return Member{}, fmt.Errorf("commit expired invitation: %w", err)
		}
		return Member{}, ErrInvitationExpired
	}

	tag, err := tx.Exec(ctx, query("member_insert_from_invitation"), organizationID, internalID, invitedBy)
	if err != nil {
		return Member{}, fmt.Errorf("insert invited member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Member{}, ErrAlreadyMember
	}

	if _, err := tx.Exec(ctx, query("user_role_insert_from_invitation"), invitationID, internalID, invitedBy); err != nil {
		return Member{}, fmt.Errorf("assign invitation roles: %w", err)
	}

	if _, err := tx.Exec(ctx, query("invitation_mark_accepted"), invitationID); err != nil {
		return Member{}, fmt.Errorf("mark invitation accepted: %w", err)
	}

	member, err := getMember(ctx, tx, organizationID, internalID)
	if err != nil {
		return Member{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Member{}, fmt.Errorf("commit accept invitation transaction: %w", err)
	}
	return member, nil
}

func (s *Postgres) ListInvitations(ctx context.Context, organizationID uuid.UUID, statusFilter string) ([]Invitation, error) {
	rows, err := s.pool.Query(ctx, query("invitation_list"), organizationID, statusFilter)
	if err != nil {
		return nil, fmt.Errorf("query invitations: %w", err)
	}
	defer rows.Close()

	invitations := make([]Invitation, 0)
	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		invitation, err := scanInvitationRow(rows)
		if err != nil {
			return nil, err
		}
		invitations = append(invitations, invitation)
		ids = append(ids, invitation.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate invitations: %w", err)
	}

	roles, err := loadInvitationRoles(ctx, s.pool, organizationID, ids)
	if err != nil {
		return nil, err
	}
	for i := range invitations {
		invitations[i].Roles = roles[invitations[i].ID]
	}
	return invitations, nil
}

func (s *Postgres) RevokeInvitation(ctx context.Context, organizationID, invitationID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, query("invitation_revoke"), organizationID, invitationID)
	if err != nil {
		return fmt.Errorf("revoke invitation: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}

	var status string
	err = s.pool.QueryRow(ctx, query("invitation_status_get"), organizationID, invitationID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("check invitation after revoke: %w", err)
	}
	return ErrInvitationNotPending
}

func scanInvitationRow(row rowScanner) (Invitation, error) {
	var invitation Invitation
	if err := row.Scan(
		&invitation.ID,
		&invitation.OrganizationID,
		&invitation.EmailHash,
		&invitation.InvitedInternalID,
		&invitation.InvitedBy,
		&invitation.Status,
		&invitation.ExpiresAt,
		&invitation.AcceptedAt,
		&invitation.CreatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Invitation{}, ErrNotFound
		}
		return Invitation{}, err
	}
	return invitation, nil
}

func loadInvitationRoles(ctx context.Context, q querier, organizationID uuid.UUID, invitationIDs []uuid.UUID) (map[uuid.UUID][]Role, error) {
	result := make(map[uuid.UUID][]Role, len(invitationIDs))
	if len(invitationIDs) == 0 {
		return result, nil
	}

	rows, err := q.Query(ctx, query("invitation_roles_list"), organizationID, invitationIDs)
	if err != nil {
		return nil, fmt.Errorf("query invitation roles: %w", err)
	}
	defer rows.Close()

	type assignment struct {
		invitationID uuid.UUID
		roleID       uuid.UUID
	}
	assignments := make([]assignment, 0)
	roleIDs := make([]uuid.UUID, 0)
	for rows.Next() {
		var item assignment
		if err := rows.Scan(&item.invitationID, &item.roleID); err != nil {
			return nil, fmt.Errorf("scan invitation role: %w", err)
		}
		assignments = append(assignments, item)
		roleIDs = append(roleIDs, item.roleID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate invitation roles: %w", err)
	}

	roles, err := getRolesByIDs(ctx, q, organizationID, roleIDs)
	if err != nil {
		return nil, err
	}
	roleByID := make(map[uuid.UUID]Role, len(roles))
	for _, role := range roles {
		roleByID[role.ID] = role
	}

	for _, item := range assignments {
		if role, ok := roleByID[item.roleID]; ok {
			result[item.invitationID] = append(result[item.invitationID], role)
		}
	}
	return result, nil
}
