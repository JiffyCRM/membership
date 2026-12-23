package service

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/JiffyCRM/membership/internal/auth"
	"github.com/JiffyCRM/membership/internal/hash"
	"github.com/JiffyCRM/membership/internal/identitylink"
	"github.com/JiffyCRM/membership/internal/store"
)

const testSecret = "0123456789abcdef0123456789abcdef"

type fakeStore struct {
	store.Store

	getMemberFn           func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error)
	effectiveFn           func(context.Context, uuid.UUID, uuid.UUID) ([]string, error)
	getRolesFn            func(context.Context, uuid.UUID, []uuid.UUID) ([]store.Role, error)
	listPermissionCodesFn func(context.Context) ([]string, error)
	createInvitationFn    func(context.Context, store.CreateInvitationInput) (store.Invitation, error)
	getInvitationFn       func(context.Context, []byte) (store.Invitation, error)
	acceptInvitationFn    func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error)
	createOrganizationFn func(context.Context, store.CreateOrganizationInput) (store.Organization, error)
	removeMemberFn       func(context.Context, uuid.UUID, uuid.UUID) error
	updateMemberStatusFn func(context.Context, uuid.UUID, uuid.UUID, string) (store.Member, error)
	getRoleFn            func(context.Context, uuid.UUID, uuid.UUID) (store.Role, error)
	createRoleFn         func(context.Context, store.CreateRoleInput) (store.Role, error)
	updateRoleFn         func(context.Context, store.UpdateRoleInput) (store.Role, error)
	deleteRoleFn         func(context.Context, uuid.UUID, uuid.UUID) error
	listRolesFn          func(context.Context, uuid.UUID) ([]store.Role, error)
	reorderRolesFn       func(context.Context, uuid.UUID, []uuid.UUID, int32) ([]store.Role, error)
	assignRolesFn        func(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID, uuid.UUID) (store.Member, error)
	removeRolesFn        func(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) (store.Member, error)

	createLLMKeyFn        func(context.Context, store.CreateLLMKeyInput) (store.LLMProviderKey, error)
	listLLMKeysFn         func(context.Context, uuid.UUID, bool) ([]store.LLMProviderKey, error)
	getLLMKeyFn           func(context.Context, uuid.UUID, uuid.UUID) (store.LLMProviderKey, error)
	deleteLLMKeyFn        func(context.Context, uuid.UUID, uuid.UUID) error
	getLLMWrapperFn       func(context.Context, uuid.UUID, uuid.UUID) (store.LLMKeyMemberWrapper, error)
	createLLMWrapperFn    func(context.Context, uuid.UUID, uuid.UUID, []byte, []byte) (store.LLMKeyMemberWrapper, error)
}

func (f *fakeStore) GetMember(ctx context.Context, organizationID, internalID uuid.UUID) (store.Member, error) {
	if f.getMemberFn != nil {
		return f.getMemberFn(ctx, organizationID, internalID)
	}
	return store.Member{}, store.ErrNotFound
}

func (f *fakeStore) EffectivePermissions(ctx context.Context, organizationID, internalID uuid.UUID) ([]string, error) {
	if f.effectiveFn != nil {
		return f.effectiveFn(ctx, organizationID, internalID)
	}
	return nil, store.ErrNotFound
}

func (f *fakeStore) GetRolesByIDs(ctx context.Context, organizationID uuid.UUID, roleIDs []uuid.UUID) ([]store.Role, error) {
	if f.getRolesFn != nil {
		return f.getRolesFn(ctx, organizationID, roleIDs)
	}
	return nil, store.ErrNotFound
}

func (f *fakeStore) ListPermissionCodes(ctx context.Context) ([]string, error) {
	if f.listPermissionCodesFn != nil {
		return f.listPermissionCodesFn(ctx)
	}
	return nil, store.ErrNotFound
}

func (f *fakeStore) CreateInvitation(ctx context.Context, input store.CreateInvitationInput) (store.Invitation, error) {
	if f.createInvitationFn != nil {
		return f.createInvitationFn(ctx, input)
	}
	return store.Invitation{}, store.ErrNotFound
}

func (f *fakeStore) GetInvitationByTokenHash(ctx context.Context, tokenHash []byte) (store.Invitation, error) {
	if f.getInvitationFn != nil {
		return f.getInvitationFn(ctx, tokenHash)
	}
	return store.Invitation{}, store.ErrNotFound
}

func (f *fakeStore) AcceptInvitation(ctx context.Context, invitationID, internalID uuid.UUID) (store.Member, error) {
	if f.acceptInvitationFn != nil {
		return f.acceptInvitationFn(ctx, invitationID, internalID)
	}
	return store.Member{}, store.ErrNotFound
}

// CreateOrganization delegates to createOrganizationFn.
func (f *fakeStore) CreateOrganization(ctx context.Context, input store.CreateOrganizationInput) (store.Organization, error) {
	if f.createOrganizationFn != nil {
		return f.createOrganizationFn(ctx, input)
	}
	return store.Organization{}, store.ErrNotFound
}

// RemoveMember delegates to removeMemberFn.
func (f *fakeStore) RemoveMember(ctx context.Context, organizationID, internalID uuid.UUID) error {
	if f.removeMemberFn != nil {
		return f.removeMemberFn(ctx, organizationID, internalID)
	}
	return store.ErrNotFound
}

// UpdateMemberStatus delegates to updateMemberStatusFn.
func (f *fakeStore) UpdateMemberStatus(ctx context.Context, organizationID, internalID uuid.UUID, status string) (store.Member, error) {
	if f.updateMemberStatusFn != nil {
		return f.updateMemberStatusFn(ctx, organizationID, internalID, status)
	}
	return store.Member{}, store.ErrNotFound
}

// GetRole delegates to getRoleFn.
func (f *fakeStore) GetRole(ctx context.Context, organizationID, roleID uuid.UUID) (store.Role, error) {
	if f.getRoleFn != nil {
		return f.getRoleFn(ctx, organizationID, roleID)
	}
	return store.Role{}, store.ErrNotFound
}

// CreateRole delegates to createRoleFn.
func (f *fakeStore) CreateRole(ctx context.Context, input store.CreateRoleInput) (store.Role, error) {
	if f.createRoleFn != nil {
		return f.createRoleFn(ctx, input)
	}
	return store.Role{}, store.ErrNotFound
}

// UpdateRole delegates to updateRoleFn.
func (f *fakeStore) UpdateRole(ctx context.Context, input store.UpdateRoleInput) (store.Role, error) {
	if f.updateRoleFn != nil {
		return f.updateRoleFn(ctx, input)
	}
	return store.Role{}, store.ErrNotFound
}

// DeleteRole delegates to deleteRoleFn.
func (f *fakeStore) DeleteRole(ctx context.Context, organizationID, roleID uuid.UUID) error {
	if f.deleteRoleFn != nil {
		return f.deleteRoleFn(ctx, organizationID, roleID)
	}
	return store.ErrNotFound
}

// ListRoles delegates to listRolesFn.
func (f *fakeStore) ListRoles(ctx context.Context, organizationID uuid.UUID) ([]store.Role, error) {
	if f.listRolesFn != nil {
		return f.listRolesFn(ctx, organizationID)
	}
	return nil, store.ErrNotFound
}

// ReorderRoles delegates to reorderRolesFn.
func (f *fakeStore) ReorderRoles(ctx context.Context, organizationID uuid.UUID, roleIDs []uuid.UUID, actorPosition int32) ([]store.Role, error) {
	if f.reorderRolesFn != nil {
		return f.reorderRolesFn(ctx, organizationID, roleIDs, actorPosition)
	}
	return nil, store.ErrNotFound
}

// AssignRoles delegates to assignRolesFn.
func (f *fakeStore) AssignRoles(ctx context.Context, organizationID, internalID uuid.UUID, roleIDs []uuid.UUID, assignedBy uuid.UUID) (store.Member, error) {
	if f.assignRolesFn != nil {
		return f.assignRolesFn(ctx, organizationID, internalID, roleIDs, assignedBy)
	}
	return store.Member{}, store.ErrNotFound
}

// RemoveRoles delegates to removeRolesFn.
func (f *fakeStore) RemoveRoles(ctx context.Context, organizationID, internalID uuid.UUID, roleIDs []uuid.UUID) (store.Member, error) {
	if f.removeRolesFn != nil {
		return f.removeRolesFn(ctx, organizationID, internalID, roleIDs)
	}
	return store.Member{}, store.ErrNotFound
}

type fakeIdentities struct {
	findByEmailFn func(context.Context, string) (uuid.UUID, error)
}

func (f *fakeIdentities) FindByEmail(ctx context.Context, email string) (uuid.UUID, error) {
	if f.findByEmailFn != nil {
		return f.findByEmailFn(ctx, email)
	}
	return uuid.Nil, identitylink.ErrNotFound
}

func testHasher(t *testing.T) *hash.Hasher {
	t.Helper()
	hasher, err := hash.New([]byte(testSecret))
	if err != nil {
		t.Fatalf("hash.New() error = %v", err)
	}
	return hasher
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func contextForUser(t *testing.T, userID uuid.UUID) context.Context {
	t.Helper()

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(auth.MetadataKey, userID.String()))
	interceptor := auth.UnaryServerInterceptor()
	var captured context.Context
	_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{
		FullMethod: "/membership.v1.MembershipService/CheckPermission",
	}, func(ctx context.Context, _ any) (any, error) {
		captured = ctx
		return nil, nil
	})
	if err != nil {
		t.Fatalf("auth interceptor error = %v", err)
	}
	return captured
}

func stringPtr(value string) *string {
	return &value
}
func (f *fakeStore) CreateLLMKey(ctx context.Context, input store.CreateLLMKeyInput) (store.LLMProviderKey, error) {
	if f.createLLMKeyFn != nil {
		return f.createLLMKeyFn(ctx, input)
	}
	return store.LLMProviderKey{}, store.ErrNotFound
}

func (f *fakeStore) GetLLMKey(ctx context.Context, keyID, organizationID uuid.UUID) (store.LLMProviderKey, error) {
	if f.getLLMKeyFn != nil {
		return f.getLLMKeyFn(ctx, keyID, organizationID)
	}
	return store.LLMProviderKey{}, store.ErrLLMKeyNotFound
}

func (f *fakeStore) ListLLMKeys(ctx context.Context, organizationID uuid.UUID, includeInactive bool) ([]store.LLMProviderKey, error) {
	if f.listLLMKeysFn != nil {
		return f.listLLMKeysFn(ctx, organizationID, includeInactive)
	}
	return nil, nil
}

func (f *fakeStore) DeleteLLMKey(ctx context.Context, keyID, organizationID uuid.UUID) error {
	if f.deleteLLMKeyFn != nil {
		return f.deleteLLMKeyFn(ctx, keyID, organizationID)
	}
	return store.ErrLLMKeyNotFound
}

func (f *fakeStore) UpdateLLMKeyLastUsed(ctx context.Context, keyID uuid.UUID) error {
	return nil
}

func (f *fakeStore) GetMemberWrapper(ctx context.Context, keyID, memberID uuid.UUID) (store.LLMKeyMemberWrapper, error) {
	if f.getLLMWrapperFn != nil {
		return f.getLLMWrapperFn(ctx, keyID, memberID)
	}
	return store.LLMKeyMemberWrapper{}, store.ErrMemberWrapperNotFound
}

func (f *fakeStore) CreateMemberWrapper(ctx context.Context, keyID, memberID uuid.UUID, wrappedDEK, kekDerivation []byte) (store.LLMKeyMemberWrapper, error) {
	if f.createLLMWrapperFn != nil {
		return f.createLLMWrapperFn(ctx, keyID, memberID, wrappedDEK, kekDerivation)
	}
	return store.LLMKeyMemberWrapper{}, store.ErrNotFound
}

func (f *fakeStore) UpdateMemberWrapperLastUsed(ctx context.Context, keyID, memberID uuid.UUID) error {
	return nil
}
