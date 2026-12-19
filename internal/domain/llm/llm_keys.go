package llm

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	dm "github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/store"
)

// CreateLLMKey creates an organization LLM provider key (encrypted client-side)
func CreateLLMKey(ctx context.Context, s store.Store, input store.CreateLLMKeyInput) (store.LLMProviderKey, error) {
	key, err := s.CreateLLMKey(ctx, input)
	if err != nil {
		return store.LLMProviderKey{}, dm.NewDomainError(err, codes.Internal)
	}
	return key, nil
}

// ListLLMKeys returns organization LLM provider keys
func ListLLMKeys(ctx context.Context, s store.Store, organizationID uuid.UUID, includeInactive bool) ([]store.LLMProviderKey, error) {
	keys, err := s.ListLLMKeys(ctx, organizationID, includeInactive)
	if err != nil {
		return nil, dm.NewDomainError(err, codes.Internal)
	}
	return keys, nil
}

// DeleteLLMKey removes an organization LLM provider key
func DeleteLLMKey(ctx context.Context, s store.Store, keyID, organizationID uuid.UUID) error {
	err := s.DeleteLLMKey(ctx, keyID, organizationID)
	if err != nil {
		return dm.NewDomainError(err, codes.Internal)
	}
	return nil
}

// GetMemberKeyWrapper returns a member's key wrapper
func GetMemberKeyWrapper(ctx context.Context, s store.Store, keyID, memberID uuid.UUID) (store.LLMKeyMemberWrapper, error) {
	wrapper, err := s.GetMemberWrapper(ctx, keyID, memberID)
	if err != nil {
		return store.LLMKeyMemberWrapper{}, dm.NewDomainError(err, codes.NotFound)
	}
	return wrapper, nil
}

// CreateMemberKeyWrapper creates a member's key wrapper
func CreateMemberKeyWrapper(ctx context.Context, s store.Store, keyID, memberID uuid.UUID, wrappedDEK, kekDerivation []byte) (store.LLMKeyMemberWrapper, error) {
	wrapper, err := s.CreateMemberWrapper(ctx, keyID, memberID, wrappedDEK, kekDerivation)
	if err != nil {
		return store.LLMKeyMemberWrapper{}, dm.NewDomainError(err, codes.Internal)
	}
	return wrapper, nil
}
