package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrLLMKeyNotFound        = errors.New("LLM provider key not found")
	ErrMemberWrapperNotFound = errors.New("member key wrapper not found")
)

func (s *Postgres) CreateLLMKey(ctx context.Context, input CreateLLMKeyInput) (LLMProviderKey, error) {
	row := s.pool.QueryRow(ctx, query("llm_key_create"),
		input.ID, input.OrganizationID, input.CreatedBy, input.Name, input.Provider, input.Model,
		input.EncryptedKey, input.OrgWrappedDEK, input.KeyHash)

	key, err := scanLLMKey(row)
	if err != nil {
		if constraint, ok := uniqueConstraint(err); ok && constraint == "unique_org_provider_name" {
			return LLMProviderKey{}, ErrAlreadyExists
		}
		return LLMProviderKey{}, err
	}
	return key, nil
}

func (s *Postgres) GetLLMKey(ctx context.Context, keyID, organizationID uuid.UUID) (LLMProviderKey, error) {
	row := s.pool.QueryRow(ctx, query("llm_key_get"), keyID, organizationID)
	return scanLLMKey(row)
}

func (s *Postgres) ListLLMKeys(ctx context.Context, organizationID uuid.UUID, includeInactive bool) ([]LLMProviderKey, error) {
	rows, err := s.pool.Query(ctx, query("llm_key_list"), organizationID, includeInactive)
	if err != nil {
		return nil, fmt.Errorf("query llm keys: %w", err)
	}
	defer rows.Close()

	keys := make([]LLMProviderKey, 0)
	for rows.Next() {
		key, err := scanLLMKeyRow(rows)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate llm keys: %w", err)
	}
	return keys, nil
}

func (s *Postgres) DeleteLLMKey(ctx context.Context, keyID, organizationID uuid.UUID) error {
	cmd, err := s.pool.Exec(ctx, query("llm_key_delete"), keyID, organizationID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return ErrLLMKeyNotFound
	}
	return nil
}

func (s *Postgres) UpdateLLMKeyLastUsed(ctx context.Context, keyID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, query("llm_key_update_last_used"), keyID)
	return err
}

func (s *Postgres) GetMemberWrapper(ctx context.Context, keyID, memberID uuid.UUID) (LLMKeyMemberWrapper, error) {
	row := s.pool.QueryRow(ctx, query("member_wrapper_get"), keyID, memberID)
	return scanMemberWrapper(row)
}

func (s *Postgres) CreateMemberWrapper(ctx context.Context, keyID, memberID uuid.UUID, wrappedDEK, kekDerivation []byte) (LLMKeyMemberWrapper, error) {
	row := s.pool.QueryRow(ctx, query("member_wrapper_create"), keyID, memberID, wrappedDEK, kekDerivation)
	wrapper, err := scanMemberWrapper(row)
	if err != nil {
		if constraint, ok := uniqueConstraint(err); ok && constraint == "llm_key_member_wrappers_pkey" {
			return LLMKeyMemberWrapper{}, ErrAlreadyExists
		}
		return LLMKeyMemberWrapper{}, err
	}
	return wrapper, nil
}

func (s *Postgres) UpdateMemberWrapperLastUsed(ctx context.Context, keyID, memberID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, query("member_wrapper_update_last_used"), keyID, memberID)
	return err
}

func scanLLMKey(row rowScanner) (LLMProviderKey, error) {
	var key LLMProviderKey
	var model *string
	var lastUsedAt *time.Time
	if err := row.Scan(
		&key.ID, &key.OrganizationID, &key.CreatedBy, &key.Name, &key.Provider, &model,
		&key.EncryptedKey, &key.OrgWrappedDEK, &key.KeyHash, &key.Active, &lastUsedAt, &key.CreatedAt, &key.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LLMProviderKey{}, ErrLLMKeyNotFound
		}
		return LLMProviderKey{}, err
	}
	if model != nil {
		key.Model = *model
	}
	key.LastUsedAt = lastUsedAt
	return key, nil
}

func scanLLMKeyRow(row rowScanner) (LLMProviderKey, error) {
	var key LLMProviderKey
	var model *string
	var lastUsedAt *time.Time
	if err := row.Scan(
		&key.ID, &key.OrganizationID, &key.CreatedBy, &key.Name, &key.Provider, &model,
		&key.EncryptedKey, &key.OrgWrappedDEK, &key.KeyHash, &key.Active, &lastUsedAt, &key.CreatedAt, &key.UpdatedAt,
	); err != nil {
		return LLMProviderKey{}, err
	}
	if model != nil {
		key.Model = *model
	}
	key.LastUsedAt = lastUsedAt
	return key, nil
}

func scanMemberWrapper(row rowScanner) (LLMKeyMemberWrapper, error) {
	var wrapper LLMKeyMemberWrapper
	var lastUsedAt *time.Time
	if err := row.Scan(
		&wrapper.KeyID, &wrapper.MemberID, &wrapper.WrappedDEK, &wrapper.KEKDerivation,
		&wrapper.CreatedAt, &lastUsedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LLMKeyMemberWrapper{}, ErrMemberWrapperNotFound
		}
		return LLMKeyMemberWrapper{}, err
	}
	wrapper.LastUsedAt = lastUsedAt
	return wrapper, nil
}
