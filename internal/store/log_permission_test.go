package store_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func TestLogReadPermissionCatalogueAndOwnerWildcard(t *testing.T) {
	pool := setupTestDB(t)
	truncate(t, pool)
	st := store.NewPostgres(pool)
	ctx := context.Background()

	permissions, err := st.ListPermissions(ctx)
	if err != nil {
		t.Fatalf("ListPermissions() error = %v", err)
	}
	found := false
	for _, p := range permissions {
		if p.Code == permission.LogRead {
			found = true
		}
	}
	if !found {
		t.Fatalf("log.read missing from permission catalogue: %v", permissions)
	}

	creatorID := uuid.New()
	org := createOrganization(t, st, creatorID)

	effective, err := st.EffectivePermissions(ctx, org.ID, creatorID)
	if err != nil {
		t.Fatalf("EffectivePermissions(owner) error = %v", err)
	}
	if !slices.Contains(effective, permission.LogRead) {
		t.Fatalf("owner effective permissions missing log.read via *: %v", effective)
	}

	// A plain member (only the implicit @everyone role) must not receive it:
	// log.read is not seeded to @everyone by default.
	targetID := uuid.New()
	inviteAndAccept(t, st, org.ID, targetID, nil, "logperm")

	memberEffective, err := st.EffectivePermissions(ctx, org.ID, targetID)
	if err != nil {
		t.Fatalf("EffectivePermissions(member) error = %v", err)
	}
	if slices.Contains(memberEffective, permission.LogRead) {
		t.Fatalf("plain member unexpectedly has log.read: %v", memberEffective)
	}
}
