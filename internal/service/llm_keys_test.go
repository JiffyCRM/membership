package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func TestRegisterLLMProviderKeyCreatesKey(t *testing.T) {
	organizationID := uuid.New()
	userID := uuid.New()
	var got store.CreateLLMKeyInput

	fake := &fakeStore{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{OrganizationID: organizationID, InternalID: userID, Status: "active"}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{permission.LLMKeysManage}, nil
		},
		createLLMKeyFn: func(_ context.Context, input store.CreateLLMKeyInput) (store.LLMProviderKey, error) {
			got = input
			return store.LLMProviderKey{ID: input.ID, OrganizationID: input.OrganizationID, CreatedBy: input.CreatedBy, Name: input.Name, Provider: input.Provider, Model: input.Model, Active: true}, nil
		},
	}
	svc := New(fake, testHasher(t), &fakeIdentities{}, nil, testLogger())
	ctx := contextForUser(t, userID)

	resp, err := svc.RegisterLLMProviderKey(ctx, &membershipv1.RegisterLLMProviderKeyRequest{
		OrganizationId: organizationID.String(),
		Name:           "My Gemini Key",
		Provider:       "Google",
		Model:          stringPtr("gemini-1.5-pro"),
		EncryptedKey:   []byte("enc"),
		OrgWrappedDek:  []byte("dek"),
		KeyHash:        "hash-1",
	})
	if err != nil {
		t.Fatalf("RegisterLLMProviderKey() error = %v", err)
	}
	if resp.GetName() != "My Gemini Key" || resp.GetProvider() != "google" || resp.GetModel() != "gemini-1.5-pro" {
		t.Fatalf("response = %+v, want normalized key metadata", resp)
	}
	if got.CreatedBy != userID || got.OrganizationID != organizationID {
		t.Fatalf("input ids = org:%s user:%s", got.OrganizationID, got.CreatedBy)
	}
	if string(got.EncryptedKey) != "enc" || string(got.OrgWrappedDEK) != "dek" {
		t.Fatalf("encrypted blobs not passed through: %+v", got)
	}
}

func TestRegisterLLMProviderKeyRequiresPermission(t *testing.T) {
	organizationID := uuid.New()
	userID := uuid.New()
	fake := &fakeStore{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{OrganizationID: organizationID, InternalID: userID, Status: "active"}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{permission.LLMKeysRead}, nil
		},
	}
	svc := New(fake, testHasher(t), &fakeIdentities{}, nil, testLogger())
	_, err := svc.RegisterLLMProviderKey(contextForUser(t, userID), &membershipv1.RegisterLLMProviderKeyRequest{
		OrganizationId: organizationID.String(),
		Name:           "k",
		Provider:       "openai",
		EncryptedKey:   []byte("enc"),
		OrgWrappedDek:  []byte("dek"),
		KeyHash:        "hash",
	})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("RegisterLLMProviderKey() code = %v, want PermissionDenied (err=%v)", status.Code(err), err)
	}
}

func TestListLLMProviderKeysReturnsMetadataOnly(t *testing.T) {
	organizationID := uuid.New()
	userID := uuid.New()
	keyID := uuid.New()
	fake := &fakeStore{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{OrganizationID: organizationID, InternalID: userID, Status: "active"}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{permission.LLMKeysRead}, nil
		},
		listLLMKeysFn: func(_ context.Context, gotOrg uuid.UUID, includeInactive bool) ([]store.LLMProviderKey, error) {
			if gotOrg != organizationID || !includeInactive {
				t.Fatalf("ListLLMKeys args org=%s includeInactive=%v", gotOrg, includeInactive)
			}
			return []store.LLMProviderKey{{ID: keyID, OrganizationID: organizationID, CreatedBy: userID, Name: "k", Provider: "openai", Active: true, EncryptedKey: []byte("secret"), OrgWrappedDEK: []byte("dek"), KeyHash: "hash"}}, nil
		},
	}
	svc := New(fake, testHasher(t), &fakeIdentities{}, nil, testLogger())
	resp, err := svc.ListLLMProviderKeys(contextForUser(t, userID), &membershipv1.ListLLMProviderKeysRequest{OrganizationId: organizationID.String(), IncludeInactive: true})
	if err != nil {
		t.Fatalf("ListLLMProviderKeys() error = %v", err)
	}
	if len(resp.GetKeys()) != 1 || resp.GetKeys()[0].GetKeyId() != keyID.String() || resp.GetKeys()[0].GetProvider() != "openai" {
		t.Fatalf("keys = %+v", resp.GetKeys())
	}
}

func TestGetMemberLLMKeyWrapperRequiresAgentsExecute(t *testing.T) {
	organizationID := uuid.New()
	userID := uuid.New()
	keyID := uuid.New()
	fake := &fakeStore{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{OrganizationID: organizationID, InternalID: userID, Status: "active"}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{permission.LLMKeysRead}, nil
		},
	}
	svc := New(fake, testHasher(t), &fakeIdentities{}, nil, testLogger())
	_, err := svc.GetMemberLLMKeyWrapper(contextForUser(t, userID), &membershipv1.GetMemberLLMKeyWrapperRequest{OrganizationId: organizationID.String(), KeyId: keyID.String()})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("GetMemberLLMKeyWrapper() code = %v, want PermissionDenied (err=%v)", status.Code(err), err)
	}
}

func TestCreateMemberLLMKeyWrapperCreatesOwnWrapper(t *testing.T) {
	organizationID := uuid.New()
	userID := uuid.New()
	keyID := uuid.New()
	fake := &fakeStore{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{OrganizationID: organizationID, InternalID: userID, Status: "active"}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{permission.AgentsExecute}, nil
		},
		getLLMKeyFn: func(context.Context, uuid.UUID, uuid.UUID) (store.LLMProviderKey, error) {
			return store.LLMProviderKey{ID: keyID, OrganizationID: organizationID, Active: true}, nil
		},
		createLLMWrapperFn: func(_ context.Context, gotKeyID, gotMemberID uuid.UUID, wrappedDEK, kekDerivation []byte) (store.LLMKeyMemberWrapper, error) {
			if gotKeyID != keyID || gotMemberID != userID {
				t.Fatalf("ids key=%s member=%s", gotKeyID, gotMemberID)
			}
			return store.LLMKeyMemberWrapper{KeyID: gotKeyID, MemberID: gotMemberID, WrappedDEK: wrappedDEK, KEKDerivation: kekDerivation}, nil
		},
	}
	svc := New(fake, testHasher(t), &fakeIdentities{}, nil, testLogger())
	resp, err := svc.CreateMemberLLMKeyWrapper(contextForUser(t, userID), &membershipv1.CreateMemberLLMKeyWrapperRequest{
		OrganizationId: organizationID.String(),
		KeyId:          keyID.String(),
		WrappedDek:     []byte("wrapped"),
		KekDerivation:  []byte(`{"alg":"PBKDF2"}`),
	})
	if err != nil {
		t.Fatalf("CreateMemberLLMKeyWrapper() error = %v", err)
	}
	if resp.GetMemberId() != userID.String() || resp.GetKeyId() != keyID.String() {
		t.Fatalf("wrapper = %+v", resp)
	}
}

func TestDeleteLLMProviderKeyRequiresPermission(t *testing.T) {
	organizationID := uuid.New()
	userID := uuid.New()
	keyID := uuid.New()
	fake := &fakeStore{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{OrganizationID: organizationID, InternalID: userID, Status: "active"}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{permission.LLMKeysRead}, nil
		},
	}
	svc := New(fake, testHasher(t), &fakeIdentities{}, nil, testLogger())
	_, err := svc.DeleteLLMProviderKey(contextForUser(t, userID), &membershipv1.DeleteLLMProviderKeyRequest{OrganizationId: organizationID.String(), KeyId: keyID.String()})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("DeleteLLMProviderKey() code = %v, want PermissionDenied (err=%v)", status.Code(err), err)
	}
	_ = emptypb.Empty{}
}
