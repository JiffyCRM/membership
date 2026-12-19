package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/hash"
	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func TestCreateInvitationDefaultsAndHashesEmail(t *testing.T) {
	organizationID := uuid.New()
	actorID := uuid.New()
	var captured store.CreateInvitationInput

	fake := &fakeStore{
		getMemberFn: func(_ context.Context, organizationIDArg, internalID uuid.UUID) (store.Member, error) {
			if organizationIDArg != organizationID || internalID != actorID {
				return store.Member{}, store.ErrNotFound
			}
			return store.Member{
				OrganizationID:  organizationID,
				InternalID:      actorID,
				Status:          "active",
				Roles:           []store.Role{{Position: store.OwnerPosition}},
				HighestPosition: store.OwnerPosition,
			}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{permission.InvitationsManage}, nil
		},
		createInvitationFn: func(_ context.Context, input store.CreateInvitationInput) (store.Invitation, error) {
			captured = input
			return store.Invitation{
				ID:             input.ID,
				OrganizationID: input.OrganizationID,
				InvitedBy:      input.InvitedBy,
				Status:         "pending",
				ExpiresAt:      input.ExpiresAt,
				CreatedAt:      time.Now(),
			}, nil
		},
	}
	svc := New(fake, testHasher(t), &fakeIdentities{}, &fakeAudit{}, testLogger())
	ctx := contextForUser(t, actorID)

	resp, err := svc.CreateInvitation(ctx, &membershipv1.CreateInvitationRequest{
		OrganizationId: organizationID.String(),
		Email:          " Invitee@Example.com ",
	})
	if err != nil {
		t.Fatalf("CreateInvitation() error = %v", err)
	}
	if err := hash.ValidateToken(resp.GetToken()); err != nil {
		t.Fatalf("returned token is invalid: %v", err)
	}
	if captured.InvitedInternalID != nil {
		t.Fatal("unknown email should not resolve an internal id")
	}
	if string(captured.EmailHash) == "" {
		t.Fatal("invitation email hash was not captured")
	}
	if got := captured.ExpiresAt.Sub(time.Now()); got < 167*time.Hour || got > 169*time.Hour {
		t.Fatalf("default expiry = %v, want ~168h", got)
	}
	if len(captured.RoleIDs) != 0 {
		t.Fatalf("role ids = %v, want empty", captured.RoleIDs)
	}
}

func TestCreateInvitationRejectsExistingMember(t *testing.T) {
	organizationID := uuid.New()
	actorID := uuid.New()
	existingID := uuid.New()

	fake := &fakeStore{
		getMemberFn: func(_ context.Context, _ uuid.UUID, internalID uuid.UUID) (store.Member, error) {
			switch internalID {
			case actorID:
				return store.Member{
					OrganizationID:  organizationID,
					InternalID:      actorID,
					Status:          "active",
					HighestPosition: store.OwnerPosition,
				}, nil
			case existingID:
				return store.Member{OrganizationID: organizationID, InternalID: existingID, Status: "active"}, nil
			default:
				return store.Member{}, store.ErrNotFound
			}
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{permission.InvitationsManage}, nil
		},
	}
	identities := &fakeIdentities{
		findByEmailFn: func(context.Context, string) (uuid.UUID, error) {
			return existingID, nil
		},
	}
	svc := New(fake, testHasher(t), identities, &fakeAudit{}, testLogger())
	ctx := contextForUser(t, actorID)

	_, err := svc.CreateInvitation(ctx, &membershipv1.CreateInvitationRequest{
		OrganizationId: organizationID.String(),
		Email:          "member@example.com",
	})
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("status = %s, want AlreadyExists (error: %v)", status.Code(err), err)
	}
}

func TestAcceptInvitation(t *testing.T) {
	organizationID := uuid.New()
	inviterID := uuid.New()
	userID := uuid.New()
	hasher := testHasher(t)
	token, _, err := hash.NewToken()
	if err != nil {
		t.Fatalf("hash.NewToken() error = %v", err)
	}

	baseInvitation := store.Invitation{
		ID:             uuid.New(),
		OrganizationID: organizationID,
		EmailHash:      hasher.Hash("invitee@example.com"),
		InvitedBy:      inviterID,
		Status:         "pending",
		ExpiresAt:      time.Now().Add(time.Hour),
		CreatedAt:      time.Now(),
	}
	accepted := false
	fake := &fakeStore{
		getInvitationFn: func(context.Context, []byte) (store.Invitation, error) {
			return baseInvitation, nil
		},
		acceptInvitationFn: func(_ context.Context, invitationID, internalID uuid.UUID) (store.Member, error) {
			if invitationID != baseInvitation.ID || internalID != userID {
				t.Fatalf("AcceptInvitation called with %s/%s", invitationID, internalID)
			}
			accepted = true
			return store.Member{
				OrganizationID:  organizationID,
				InternalID:      userID,
				Status:          "active",
				HighestPosition: 0,
			}, nil
		},
	}
	identities := &fakeIdentities{
		findByEmailFn: func(context.Context, string) (uuid.UUID, error) {
			return userID, nil
		},
	}
	svc := New(fake, hasher, identities, &fakeAudit{}, testLogger())
	ctx := contextForUser(t, userID)

	member, err := svc.AcceptInvitation(ctx, &membershipv1.AcceptInvitationRequest{
		Token: token,
		Email: "invitee@example.com",
	})
	if err != nil {
		t.Fatalf("AcceptInvitation() error = %v", err)
	}
	if !accepted || member.GetInternalId() != userID.String() {
		t.Fatal("AcceptInvitation() did not accept the invitation")
	}
	if _, err := svc.AcceptInvitation(ctx, &membershipv1.AcceptInvitationRequest{
		Token: token,
		Email: "other@example.com",
	}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("wrong email status = %s, want PermissionDenied", status.Code(err))
	}

	otherID := uuid.New()
	baseInvitation.InvitedInternalID = &otherID
	if _, err := svc.AcceptInvitation(ctx, &membershipv1.AcceptInvitationRequest{Token: token}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("wrong internal id status = %s, want PermissionDenied", status.Code(err))
	}
}

func TestAcceptInvitationRejectsNonPending(t *testing.T) {
	userID := uuid.New()
	hasher := testHasher(t)
	token, _, err := hash.NewToken()
	if err != nil {
		t.Fatalf("hash.NewToken() error = %v", err)
	}
	fake := &fakeStore{
		getInvitationFn: func(context.Context, []byte) (store.Invitation, error) {
			return store.Invitation{
				ID:             uuid.New(),
				OrganizationID: uuid.New(),
				Status:         "accepted",
				ExpiresAt:      time.Now().Add(time.Hour),
			}, nil
		},
	}
	svc := New(fake, hasher, &fakeIdentities{}, &fakeAudit{}, testLogger())
	ctx := contextForUser(t, userID)

	if _, err := svc.AcceptInvitation(ctx, &membershipv1.AcceptInvitationRequest{Token: token}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("status = %s, want FailedPrecondition", status.Code(err))
	}
}
