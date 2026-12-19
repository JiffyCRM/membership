package llm

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	dm "github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/store"
)

type fakeStoreLLM struct {
	store.Store

	createFn   func(context.Context, store.CreateLLMKeyInput) (store.LLMProviderKey, error)
	listFn     func(context.Context, uuid.UUID, bool) ([]store.LLMProviderKey, error)
	getFn      func(context.Context, uuid.UUID, uuid.UUID) (store.LLMProviderKey, error)
	deleteFn   func(context.Context, uuid.UUID, uuid.UUID) error
	getWrapper func(context.Context, uuid.UUID, uuid.UUID) (store.LLMKeyMemberWrapper, error)
	createWrap func(context.Context, uuid.UUID, uuid.UUID, []byte, []byte) (store.LLMKeyMemberWrapper, error)
}

func (f *fakeStoreLLM) CreateLLMKey(ctx context.Context, input store.CreateLLMKeyInput) (store.LLMProviderKey, error) {
	if f.createFn != nil {
		return f.createFn(ctx, input)
	}
	return store.LLMProviderKey{}, store.ErrNotFound
}

func (f *fakeStoreLLM) ListLLMKeys(ctx context.Context, organizationID uuid.UUID, includeInactive bool) ([]store.LLMProviderKey, error) {
	if f.listFn != nil {
		return f.listFn(ctx, organizationID, includeInactive)
	}
	return nil, store.ErrNotFound
}

func (f *fakeStoreLLM) GetLLMKey(ctx context.Context, keyID, organizationID uuid.UUID) (store.LLMProviderKey, error) {
	if f.getFn != nil {
		return f.getFn(ctx, keyID, organizationID)
	}
	return store.LLMProviderKey{}, store.ErrNotFound
}

func (f *fakeStoreLLM) DeleteLLMKey(ctx context.Context, keyID, organizationID uuid.UUID) error {
	if f.deleteFn != nil {
		return f.deleteFn(ctx, keyID, organizationID)
	}
	return store.ErrNotFound
}

func (f *fakeStoreLLM) GetMemberWrapper(ctx context.Context, keyID, memberID uuid.UUID) (store.LLMKeyMemberWrapper, error) {
	if f.getWrapper != nil {
		return f.getWrapper(ctx, keyID, memberID)
	}
	return store.LLMKeyMemberWrapper{}, store.ErrNotFound
}

func (f *fakeStoreLLM) CreateMemberWrapper(ctx context.Context, keyID, memberID uuid.UUID, wrappedDEK, kekDerivation []byte) (store.LLMKeyMemberWrapper, error) {
	if f.createWrap != nil {
		return f.createWrap(ctx, keyID, memberID, wrappedDEK, kekDerivation)
	}
	return store.LLMKeyMemberWrapper{}, store.ErrNotFound
}

func TestCreateLLMKey(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()

	setup := &fakeStoreLLM{
		createFn: func(context.Context, store.CreateLLMKeyInput) (store.LLMProviderKey, error) {
			return store.LLMProviderKey{ID: uuid.New()}, nil
		},
	}

	input := store.CreateLLMKeyInput{
		OrganizationID: orgID,
		CreatedBy:      userID,
		Name:           "My Gemini Key",
		Provider:       "google",
		Model:          "gemini-1.5-pro",
		EncryptedKey:   []byte("encrypted"),
		OrgWrappedDEK:  []byte("wrapped"),
		KeyHash:        "hash",
	}

	_, err := CreateLLMKey(ctx, setup, input)
	if err != nil {
		t.Fatalf("CreateLLMKey() error = %v", err)
	}
}

func TestListLLMKeys(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()

	setup := &fakeStoreLLM{
		listFn: func(context.Context, uuid.UUID, bool) ([]store.LLMProviderKey, error) {
			return []store.LLMProviderKey{
				{Name: "Key 1"},
				{Name: "Key 2"},
			}, nil
		},
	}

	keys, err := ListLLMKeys(ctx, setup, orgID, false)
	if err != nil {
		t.Fatalf("ListLLMKeys() error = %v", err)
	}
	if len(keys) != 2 {
		t.Errorf("ListLLMKeys() = %d keys, want 2", len(keys))
	}
}

func TestDomainError(t *testing.T) {
	err := dm.NewDomainError(errors.New("boom"), codes.InvalidArgument)
	if err.Error() != "boom" {
		t.Errorf("DomainError.Error() = %q, want %q", err.Error(), "boom")
	}
	if err.Code != codes.InvalidArgument {
		t.Errorf("DomainError.Code = %v, want %v", err.Code, codes.InvalidArgument)
	}
}
