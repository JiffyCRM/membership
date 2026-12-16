package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func TestRoleLifecycle(t *testing.T) {
	pool := setupTestDB(t)
	st := store.NewPostgres(pool)
	truncate(t, pool)
	ctx := context.Background()

	org := createOrganization(t, st, uuid.New())

	roleOne, err := st.CreateRole(ctx, store.CreateRoleInput{
		ID:             uuid.New(),
		OrganizationID: org.ID,
		Name:           "Manager",
		ActorPosition:  store.OwnerPosition,
		Permissions:    []string{permission.MembersManage},
	})
	if err != nil {
		t.Fatalf("CreateRole() error = %v", err)
	}
	if roleOne.Position != 1 {
		t.Fatalf("role position = %d, want %d (first user role above @everyone)", roleOne.Position, 1)
	}

	roleTwo, err := st.CreateRole(ctx, store.CreateRoleInput{
		ID:             uuid.New(),
		OrganizationID: org.ID,
		Name:           "Support",
		ActorPosition:  store.OwnerPosition,
	})
	if err != nil {
		t.Fatalf("CreateRole() second error = %v", err)
	}
	if roleTwo.Position != 2 {
		t.Fatalf("role two position = %d, want %d (second user role)", roleTwo.Position, 2)
	}

	if _, err := st.CreateRole(ctx, store.CreateRoleInput{
		ID:             uuid.New(),
		OrganizationID: org.ID,
		Name:           "manager",
		ActorPosition:  store.OwnerPosition,
	}); !errors.Is(err, store.ErrAlreadyExists) {
		t.Fatalf("duplicate role name error = %v, want ErrAlreadyExists", err)
	}

	newName := "Team Manager"
	newColor := "#aabbcc"
	hoist := true
	mentionable := true
	updated, err := st.UpdateRole(ctx, store.UpdateRoleInput{
		OrganizationID:     org.ID,
		RoleID:             roleOne.ID,
		Name:               &newName,
		Color:              &newColor,
		Hoist:              &hoist,
		Mentionable:        &mentionable,
		Permissions:        []string{permission.RolesRead},
		ReplacePermissions: true,
	})
	if err != nil {
		t.Fatalf("UpdateRole() error = %v", err)
	}
	if updated.Name != newName || updated.Color != newColor || !updated.Hoist || !updated.Mentionable {
		t.Fatalf("updated role = %+v", updated)
	}
	if len(updated.Permissions) != 1 || updated.Permissions[0] != permission.RolesRead {
		t.Fatalf("updated permissions = %v", updated.Permissions)
	}

	reordered, err := st.ReorderRoles(ctx, org.ID, []uuid.UUID{roleTwo.ID, roleOne.ID}, store.OwnerPosition)
	if err != nil {
		t.Fatalf("ReorderRoles() error = %v", err)
	}
	positionByID := make(map[uuid.UUID]int32, len(reordered))
	for _, role := range reordered {
		positionByID[role.ID] = role.Position
	}
	if positionByID[roleTwo.ID] != 1 || positionByID[roleOne.ID] != 2 {
		t.Fatalf("reordered positions = %v", positionByID)
	}

	if err := st.DeleteRole(ctx, org.ID, roleTwo.ID); err != nil {
		t.Fatalf("DeleteRole() error = %v", err)
	}
	roles, err := st.ListRoles(ctx, org.ID)
	if err != nil {
		t.Fatalf("ListRoles() error = %v", err)
	}
	if len(roles) != 3 {
		t.Fatalf("roles after delete = %d, want 3", len(roles))
	}

	otherOrg := createOrganization(t, st, uuid.New())
	crossRoles, err := st.GetRolesByIDs(ctx, otherOrg.ID, []uuid.UUID{roleOne.ID})
	if err != nil {
		t.Fatalf("GetRolesByIDs() cross-org error = %v", err)
	}
	if len(crossRoles) != 0 {
		t.Fatalf("cross-org roles = %+v, want none", crossRoles)
	}
}
