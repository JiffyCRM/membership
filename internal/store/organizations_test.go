package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func TestOrganizationBootstrap(t *testing.T) {
	pool := setupTestDB(t)
	st := store.NewPostgres(pool)
	truncate(t, pool)
	ctx := context.Background()

	creatorID := uuid.New()
	org := createOrganization(t, st, creatorID)

	if org.Status != "active" || org.Name != "Acme" {
		t.Fatalf("organization = %+v", org)
	}

	roles, err := st.ListRoles(ctx, org.ID)
	if err != nil {
		t.Fatalf("ListRoles() error = %v", err)
	}
	if len(roles) != 2 {
		t.Fatalf("roles = %d, want 2", len(roles))
	}

	var everyone, owner store.Role
	for _, role := range roles {
		switch {
		case role.IsEveryone:
			everyone = role
		case role.Name == "Owner":
			owner = role
		}
	}
	if !everyone.IsEveryone || everyone.Position != store.EveryonePosition {
		t.Fatalf("@everyone role = %+v", everyone)
	}
	if len(everyone.Permissions) != len(permission.Everyone) {
		t.Fatalf("@everyone permissions = %v", everyone.Permissions)
	}
	if owner.Position != store.OwnerPosition || len(owner.Permissions) != 1 || owner.Permissions[0] != "*" {
		t.Fatalf("owner role = %+v", owner)
	}

	member, err := st.GetMember(ctx, org.ID, creatorID)
	if err != nil {
		t.Fatalf("GetMember() error = %v", err)
	}
	if member.Status != "active" || member.HighestPosition != store.OwnerPosition {
		t.Fatalf("member = %+v", member)
	}
	if len(member.Roles) != 1 || member.Roles[0].Name != "Owner" {
		t.Fatalf("member roles = %+v", member.Roles)
	}

	codes, err := st.ListPermissionCodes(ctx)
	if err != nil {
		t.Fatalf("ListPermissionCodes() error = %v", err)
	}
	effective, err := st.EffectivePermissions(ctx, org.ID, creatorID)
	if err != nil {
		t.Fatalf("EffectivePermissions() error = %v", err)
	}
	if len(effective) != len(codes) {
		t.Fatalf("owner effective permissions = %d, want %d", len(effective), len(codes))
	}
	for i := range codes {
		if effective[i] != codes[i] {
			t.Fatalf("effective[%d] = %q, want %q", i, effective[i], codes[i])
		}
	}

	organizations, err := st.ListOrganizationsForUser(ctx, creatorID)
	if err != nil {
		t.Fatalf("ListOrganizationsForUser() error = %v", err)
	}
	if len(organizations) != 1 || organizations[0].ID != org.ID {
		t.Fatalf("organizations = %+v", organizations)
	}

	newName := "Acme CRM"
	newSlug := "acme-crm"
	newStatus := "suspended"
	updated, err := st.UpdateOrganization(ctx, org.ID, store.UpdateOrganizationInput{
		Name:   &newName,
		Slug:   &newSlug,
		Status: &newStatus,
	})
	if err != nil {
		t.Fatalf("UpdateOrganization() error = %v", err)
	}
	if updated.Name != newName || updated.Slug != newSlug || updated.Status != newStatus {
		t.Fatalf("updated organization = %+v", updated)
	}

	if _, err := st.CreateOrganization(ctx, store.CreateOrganizationInput{
		ID:        uuid.New(),
		Name:      "Other",
		Slug:      newSlug,
		CreatorID: uuid.New(),
	}); !errors.Is(err, store.ErrAlreadyExists) {
		t.Fatalf("duplicate slug error = %v, want ErrAlreadyExists", err)
	}
}
