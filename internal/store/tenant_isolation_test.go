package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func TestTenantIsolationForRoleAssignment(t *testing.T) {
	pool := setupTestDB(t)
	st := store.NewPostgres(pool)
	truncate(t, pool)
	ctx := context.Background()

	orgA := createOrganization(t, st, uuid.New())
	orgB := createOrganization(t, st, uuid.New())

	roleA, err := st.CreateRole(ctx, store.CreateRoleInput{
		ID:             uuid.New(),
		OrganizationID: orgA.ID,
		Name:           "Org A Role",
		ActorPosition:  store.OwnerPosition,
		Permissions:    []string{permission.MembersManage},
	})
	if err != nil {
		t.Fatalf("CreateRole() error = %v", err)
	}

	targetID := uuid.New()
	inviteAndAccept(t, st, orgB.ID, targetID, nil, "tenant-b")

	if _, err := st.AssignRoles(ctx, orgB.ID, targetID, []uuid.UUID{roleA.ID}, uuid.New()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-org AssignRoles error = %v, want ErrNotFound", err)
	}

	effective, err := st.EffectivePermissions(ctx, orgB.ID, targetID)
	if err != nil {
		t.Fatalf("EffectivePermissions() error = %v", err)
	}
	for _, code := range effective {
		if code == permission.MembersManage {
			t.Fatal("cross-org role permission leaked into effective permissions")
		}
	}

	if ok, err := st.IsActiveMember(ctx, orgB.ID, targetID); err != nil || !ok {
		t.Fatalf("IsActiveMember() = %v, %v", ok, err)
	}
	if ok, err := st.IsActiveMember(ctx, orgA.ID, targetID); err != nil || ok {
		t.Fatalf("IsActiveMember() in org A = %v, %v", ok, err)
	}
}
