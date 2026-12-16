package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type querier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanOrganization(row rowScanner) (Organization, error) {
	return scanOrganizationRow(row)
}

func scanOrganizationRow(row rowScanner) (Organization, error) {
	var org Organization
	var slug *string
	if err := row.Scan(&org.ID, &org.Name, &slug, &org.Status, &org.CreatedAt, &org.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Organization{}, ErrNotFound
		}
		return Organization{}, err
	}
	if slug != nil {
		org.Slug = *slug
	}
	return org, nil
}

func scanMemberRow(row rowScanner) (Member, error) {
	var member Member
	if err := row.Scan(
		&member.OrganizationID,
		&member.InternalID,
		&member.Status,
		&member.JoinedAt,
		&member.InvitedBy,
		&member.CreatedAt,
		&member.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Member{}, ErrNotFound
		}
		return Member{}, err
	}
	return member, nil
}

func highestPosition(roles []Role) int32 {
	if len(roles) == 0 {
		return EveryonePosition
	}
	highest := roles[0].Position
	for _, role := range roles {
		if role.Position < highest {
			highest = role.Position
		}
	}
	return highest
}

func lockOrganization(ctx context.Context, tx pgx.Tx, organizationID uuid.UUID) error {
	if _, err := tx.Exec(ctx, query("organization_lock"), organizationID.String()); err != nil {
		return fmt.Errorf("lock organization: %w", err)
	}
	return nil
}

func optionalString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func newID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

func uniqueConstraint(err error) (string, bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return pgErr.ConstraintName, true
	}
	return "", false
}

func optionalBool(value *bool) any {
	if value == nil {
		return nil
	}
	return *value
}

func dedupeStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func dedupeUUIDs(values []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(values))
	result := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}
