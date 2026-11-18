package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func TestInvitationMembershipAndEffectivePermissions(t *testing.T) {
	pool := setupTestDB(t)
	st := store.NewPostgres(pool)
	truncate(t, pool)
	ctx := context.Background()

	org := createOrganization(t, st, uuid.New())
	role, err := st.CreateRole(ctx, store.CreateRoleInput{
		ID:             uuid.New(),
		OrganizationID: org.ID,
		Name:           "Member Manager",
		ActorPosition:  store.OwnerPosition,
		Permissions:    []string{permission.MembersManage},
	})
	if err != nil {
		t.Fatalf("CreateRole() error = %v", err)
	}

	targetID := uuid.New()
	invitation, err := st.CreateInvitation(ctx, store.CreateInvitationInput{
		ID:                uuid.New(),
		OrganizationID:    org.ID,
		EmailHash:         []byte("target-email-hash"),
		InvitedInternalID: &targetID,
		InvitedBy:         uuid.New(),
		TokenHash:         []byte("target-token-hash"),
		ExpiresAt:         time.Now().Add(time.Hour),
		RoleIDs:           []uuid.UUID{role.ID},
	})
	if err != nil {
		t.Fatalf("CreateInvitation() error = %v", err)
	}
	if len(invitation.Roles) != 1 || invitation.Roles[0].ID != role.ID {
		t.Fatalf("invitation roles = %+v", invitation.Roles)
	}

	if _, err := st.CreateInvitation(ctx, store.CreateInvitationInput{
		ID:                uuid.New(),
		OrganizationID:    org.ID,
		EmailHash:         []byte("target-email-hash"),
		InvitedInternalID: &targetID,
		InvitedBy:         uuid.New(),
		TokenHash:         []byte("other-token-hash"),
		ExpiresAt:         time.Now().Add(time.Hour),
	}); !errors.Is(err, store.ErrInvitationExists) {
		t.Fatalf("duplicate invitation error = %v, want ErrInvitationExists", err)
	}

	member, err := st.AcceptInvitation(ctx, invitation.ID, targetID)
	if err != nil {
		t.Fatalf("AcceptInvitation() error = %v", err)
	}
	if member.Status != "active" || member.HighestPosition != role.Position {
		t.Fatalf("accepted member = %+v", member)
	}
	if len(member.Roles) != 1 || member.Roles[0].ID != role.ID {
		t.Fatalf("accepted member roles = %+v", member.Roles)
	}

	effective, err := st.EffectivePermissions(ctx, org.ID, targetID)
	if err != nil {
		t.Fatalf("EffectivePermissions() error = %v", err)
	}
	effectiveSet := make(map[string]bool, len(effective))
	for _, code := range effective {
		effectiveSet[code] = true
	}
	if !effectiveSet[permission.MembersManage] {
		t.Fatalf("effective permissions missing %s: %v", permission.MembersManage, effective)
	}
	for _, code := range permission.Everyone {
		if !effectiveSet[code] {
			t.Fatalf("effective permissions missing @everyone code %s: %v", code, effective)
		}
	}

	members, err := st.ListMembers(ctx, org.ID, "active")
	if err != nil {
		t.Fatalf("ListMembers() error = %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("active members = %d, want 2", len(members))
	}

	if _, err := st.AcceptInvitation(ctx, invitation.ID, targetID); !errors.Is(err, store.ErrInvitationNotPending) {
		t.Fatalf("second accept error = %v, want ErrInvitationNotPending", err)
	}

	repeatInvitation, err := st.CreateInvitation(ctx, store.CreateInvitationInput{
		ID:                uuid.New(),
		OrganizationID:    org.ID,
		EmailHash:         []byte("target-email-hash-2"),
		InvitedInternalID: &targetID,
		InvitedBy:         uuid.New(),
		TokenHash:         []byte("target-token-hash-2"),
		ExpiresAt:         time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateInvitation() for existing member error = %v", err)
	}
	if _, err := st.AcceptInvitation(ctx, repeatInvitation.ID, targetID); !errors.Is(err, store.ErrAlreadyMember) {
		t.Fatalf("accept for existing member error = %v, want ErrAlreadyMember", err)
	}

	invitations, err := st.ListInvitations(ctx, org.ID, "accepted")
	if err != nil {
		t.Fatalf("ListInvitations() error = %v", err)
	}
	if len(invitations) != 1 || invitations[0].Status != "accepted" {
		t.Fatalf("accepted invitations = %+v", invitations)
	}

	if _, err := st.RemoveRoles(ctx, org.ID, targetID, []uuid.UUID{role.ID}); err != nil {
		t.Fatalf("RemoveRoles() error = %v", err)
	}
	effective, err = st.EffectivePermissions(ctx, org.ID, targetID)
	if err != nil {
		t.Fatalf("EffectivePermissions() after removal error = %v", err)
	}
	for _, code := range effective {
		if code == permission.MembersManage {
			t.Fatalf("effective permissions still include %s", permission.MembersManage)
		}
	}

	revokedTarget := uuid.New()
	revoked, err := st.CreateInvitation(ctx, store.CreateInvitationInput{
		ID:                uuid.New(),
		OrganizationID:    org.ID,
		EmailHash:         []byte("revoked-email-hash"),
		InvitedInternalID: &revokedTarget,
		InvitedBy:         uuid.New(),
		TokenHash:         []byte("revoked-token-hash"),
		ExpiresAt:         time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateInvitation() revoked error = %v", err)
	}
	if err := st.RevokeInvitation(ctx, org.ID, revoked.ID); err != nil {
		t.Fatalf("RevokeInvitation() error = %v", err)
	}
	if _, err := st.AcceptInvitation(ctx, revoked.ID, revokedTarget); !errors.Is(err, store.ErrInvitationNotPending) {
		t.Fatalf("accept revoked error = %v, want ErrInvitationNotPending", err)
	}

	expiredTarget := uuid.New()
	expired, err := st.CreateInvitation(ctx, store.CreateInvitationInput{
		ID:                uuid.New(),
		OrganizationID:    org.ID,
		EmailHash:         []byte("expired-email-hash"),
		InvitedInternalID: &expiredTarget,
		InvitedBy:         uuid.New(),
		TokenHash:         []byte("expired-token-hash"),
		ExpiresAt:         time.Now().Add(-time.Minute),
	})
	if err != nil {
		t.Fatalf("CreateInvitation() expired error = %v", err)
	}
	if _, err := st.AcceptInvitation(ctx, expired.ID, expiredTarget); !errors.Is(err, store.ErrInvitationExpired) {
		t.Fatalf("accept expired error = %v, want ErrInvitationExpired", err)
	}
}
