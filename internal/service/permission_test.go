package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/permission"
)

func TestCheckPermissionUsesCacheAndInvalidates(t *testing.T) {
	organizationID := uuid.New()
	userID := uuid.New()
	calls := 0

	fake := &fakeStore{
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			calls++
			return []string{permission.MembersRead}, nil
		},
	}
	svc := New(fake, testHasher(t), &fakeIdentities{}, &fakeAudit{}, testLogger())
	ctx := contextForUser(t, userID)

	resp, err := svc.CheckPermission(ctx, &membershipv1.CheckPermissionRequest{
		OrganizationId: organizationID.String(),
		Permission:     permission.MembersRead,
	})
	if err != nil {
		t.Fatalf("CheckPermission() error = %v", err)
	}
	if !resp.GetAllowed() {
		t.Fatal("CheckPermission() denied a held permission")
	}
	if calls != 1 {
		t.Fatalf("EffectivePermissions calls = %d, want 1", calls)
	}

	denied, err := svc.CheckPermission(ctx, &membershipv1.CheckPermissionRequest{
		OrganizationId: organizationID.String(),
		Permission:     permission.OrgUpdate,
	})
	if err != nil {
		t.Fatalf("CheckPermission() denied call error = %v", err)
	}
	if denied.GetAllowed() {
		t.Fatal("CheckPermission() allowed an unheld permission")
	}
	if calls != 1 {
		t.Fatalf("EffectivePermissions calls = %d, want 1 after cache hit", calls)
	}

	domain.PermissionCache.Invalidate(organizationID.String())
	if _, err := svc.CheckPermission(ctx, &membershipv1.CheckPermissionRequest{
		OrganizationId: organizationID.String(),
		Permission:     permission.MembersRead,
	}); err != nil {
		t.Fatalf("CheckPermission() after invalidation error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("EffectivePermissions calls = %d, want 2 after invalidation", calls)
	}
}

func TestCheckPermissionsReportsMissing(t *testing.T) {
	organizationID := uuid.New()
	userID := uuid.New()

	fake := &fakeStore{
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{permission.MembersRead, permission.RolesRead}, nil
		},
	}
	svc := New(fake, testHasher(t), &fakeIdentities{}, &fakeAudit{}, testLogger())
	ctx := contextForUser(t, userID)

	resp, err := svc.CheckPermissions(ctx, &membershipv1.CheckPermissionsRequest{
		OrganizationId: organizationID.String(),
		Permissions:    []string{permission.MembersRead, permission.OrgUpdate, permission.RolesRead},
	})
	if err != nil {
		t.Fatalf("CheckPermissions() error = %v", err)
	}
	if resp.GetAllowed() {
		t.Fatal("CheckPermissions() allowed a set with a missing permission")
	}
	if len(resp.GetMissingPermissions()) != 1 || resp.GetMissingPermissions()[0] != permission.OrgUpdate {
		t.Fatalf("missing permissions = %v", resp.GetMissingPermissions())
	}
	if !resp.GetResults()[permission.MembersRead] || resp.GetResults()[permission.OrgUpdate] {
		t.Fatalf("results map = %v", resp.GetResults())
	}

	if _, err := svc.CheckPermissions(ctx, &membershipv1.CheckPermissionsRequest{
		OrganizationId: organizationID.String(),
		Permissions:    []string{"*"},
	}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("wildcard check status = %s, want InvalidArgument", status.Code(err))
	}
}

func TestGetEffectivePermissionsTargetOverride(t *testing.T) {
	organizationID := uuid.New()
	callerID := uuid.New()
	targetID := uuid.New()

	fake := &fakeStore{
		effectiveFn: func(_ context.Context, organizationIDArg, internalID uuid.UUID) ([]string, error) {
			if organizationIDArg != organizationID || internalID != targetID {
				t.Fatalf("EffectivePermissions called with %s/%s", organizationIDArg, internalID)
			}
			return []string{permission.MembersRead}, nil
		},
	}
	svc := New(fake, testHasher(t), &fakeIdentities{}, &fakeAudit{}, testLogger())
	ctx := contextForUser(t, callerID)

	resp, err := svc.GetEffectivePermissions(ctx, &membershipv1.GetEffectivePermissionsRequest{
		OrganizationId: organizationID.String(),
		InternalId:     stringPtr(targetID.String()),
	})
	if err != nil {
		t.Fatalf("GetEffectivePermissions() error = %v", err)
	}
	if resp.GetInternalId() != targetID.String() {
		t.Fatalf("internal_id = %s, want %s", resp.GetInternalId(), targetID)
	}
}

func TestCurrentUserRequired(t *testing.T) {
	svc := New(&fakeStore{}, testHasher(t), &fakeIdentities{}, &fakeAudit{}, testLogger())
	_, err := svc.CheckPermission(context.Background(), &membershipv1.CheckPermissionRequest{
		OrganizationId: uuid.NewString(),
		Permission:     permission.MembersRead,
	})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("status = %s, want Unauthenticated", status.Code(err))
	}
}
