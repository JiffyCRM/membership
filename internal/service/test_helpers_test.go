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
