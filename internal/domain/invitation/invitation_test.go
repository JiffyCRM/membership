package invitation

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	dm "github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/store"
)

type fakeStoreInvitation struct {
	store.Store

	createFn   func(context.Context, store.CreateInvitationInput) (store.Invitation, error)
	acceptFn   func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error)
	listFn     func(context.Context, uuid.UUID, string) ([]store.Invitation, error)
	revokeFn   func(context.Context, uuid.UUID, uuid.UUID) error
}

func (f *fakeStoreInvitation) CreateInvitation(ctx context.Context, input store.CreateInvitationInput) (store.Invitation, error) {
	if f.createFn != nil {
		return f.createFn(ctx, input)
	}
	return store.Invitation{}, store.ErrNotFound
}

func (f *fakeStoreInvitation) AcceptInvitation(ctx context.Context, invitationID, internalID uuid.UUID) (store.Member, error) {
	if f.acceptFn != nil {
		return f.acceptFn(ctx, invitationID, internalID)
	}
	return store.Member{}, store.ErrNotFound
}

func (f *fakeStoreInvitation) ListInvitations(ctx context.Context, organizationID uuid.UUID, statusFilter string) ([]store.Invitation, error) {
	if f.listFn != nil {
		return f.listFn(ctx, organizationID, statusFilter)
	}
	return nil, store.ErrNotFound
}

func (f *fakeStoreInvitation) RevokeInvitation(ctx context.Context, organizationID, invitationID uuid.UUID) error {
	if f.revokeFn != nil {
		return f.revokeFn(ctx, organizationID, invitationID)
	}
	return store.ErrNotFound
}

func TestCreateInvitation(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()

	setup := &fakeStoreInvitation{
		createFn: func(context.Context, store.CreateInvitationInput) (store.Invitation, error) {
			return store.Invitation{ID: uuid.New()}, nil
		},
	}

	input := store.CreateInvitationInput{
		OrganizationID: orgID,
		InvitedBy:      uuid.New(),
		EmailHash:      []byte("hash"),
		RoleIDs:        []uuid.UUID{uuid.New()},
	}

	_, err := CreateInvitation(ctx, setup, input)
	if err != nil {
		t.Fatalf("CreateInvitation() error = %v", err)
	}
}

func TestCreateInvitationStoreError(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()

	setup := &fakeStoreInvitation{
		createFn: func(context.Context, store.CreateInvitationInput) (store.Invitation, error) {
			return store.Invitation{}, errors.New("db error")
		},
	}

	input := store.CreateInvitationInput{OrganizationID: orgID}

	_, err := CreateInvitation(ctx, setup, input)
	if err == nil {
		t.Fatal("CreateInvitation() expected error, got nil")
	}
	if err.Error() != "db error" {
		t.Errorf("CreateInvitation() error = %q, want %q", err.Error(), "db error")
	}
}

func TestListInvitations(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()

	setup := &fakeStoreInvitation{
		listFn: func(context.Context, uuid.UUID, string) ([]store.Invitation, error) {
			return []store.Invitation{
				{ID: uuid.New()},
				{ID: uuid.New()},
			}, nil
		},
	}

	invitations, err := ListInvitations(ctx, setup, orgID, "pending")
	if err != nil {
		t.Fatalf("ListInvitations() error = %v", err)
	}
	if len(invitations) != 2 {
		t.Errorf("ListInvitations() = %d invitations, want 2", len(invitations))
	}
}

func TestRevokeInvitation(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	invID := uuid.New()

	setup := &fakeStoreInvitation{
		revokeFn: func(context.Context, uuid.UUID, uuid.UUID) error {
			return nil
		},
	}

	err := RevokeInvitation(ctx, setup, orgID, invID)
	if err != nil {
		t.Fatalf("RevokeInvitation() error = %v", err)
	}
}

func TestRevokeInvitationStoreError(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	invID := uuid.New()

	setup := &fakeStoreInvitation{
		revokeFn: func(context.Context, uuid.UUID, uuid.UUID) error {
			return errors.New("db error")
		},
	}

	err := RevokeInvitation(ctx, setup, orgID, invID)
	if err == nil {
		t.Fatal("RevokeInvitation() expected error, got nil")
	}
	if err.Error() != "db error" {
		t.Errorf("RevokeInvitation() error = %q, want %q", err.Error(), "db error")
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