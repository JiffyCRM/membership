package permission

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	dm "github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/store"
)

type fakeStorePerm struct {
	store.Store

	listPermissionsFn func(context.Context) ([]store.Permission, error)
	effectiveFn       func(context.Context, uuid.UUID, uuid.UUID) ([]string, error)
}

func (f *fakeStorePerm) ListPermissions(ctx context.Context) ([]store.Permission, error) {
	if f.listPermissionsFn != nil {
		return f.listPermissionsFn(ctx)
	}
	return nil, store.ErrNotFound
}

func (f *fakeStorePerm) EffectivePermissions(ctx context.Context, organizationID, internalID uuid.UUID) ([]string, error) {
	if f.effectiveFn != nil {
		return f.effectiveFn(ctx, organizationID, internalID)
	}
	return nil, store.ErrNotFound
}

func TestListPermissions(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()

	setup := &fakeStorePerm{
		listPermissionsFn: func(context.Context) ([]store.Permission, error) {
			return []store.Permission{
				{Code: "org.members.read"},
				{Code: "org.organization.read"},
			}, nil
		},
	}

	perms, err := ListPermissions(ctx, setup, orgID)
	if err != nil {
		t.Fatalf("ListPermissions() error = %v", err)
	}
	if len(perms) != 2 {
		t.Errorf("ListPermissions() = %d permissions, want 2", len(perms))
	}
	if perms[0].Code != "org.members.read" || perms[1].Code != "org.organization.read" {
		t.Errorf("ListPermissions() = %v, want [org.members.read org.organization.read]", perms)
	}
}

func TestGetEffectivePermissions(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()

	setup := &fakeStorePerm{
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.members.read", "org.roles.read"}, nil
		},
	}

	perms, err := GetEffectivePermissions(ctx, setup, orgID, userID)
	if err != nil {
		t.Fatalf("GetEffectivePermissions() error = %v", err)
	}
	if len(perms) != 2 {
		t.Errorf("GetEffectivePermissions() = %d permissions, want 2", len(perms))
	}
}

func TestCheckPermission(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()

	tests := []struct {
		name   string
		setup  *fakeStorePerm
		code   string
		want   bool
	}{
		{
			name:   "has permission",
			setup: &fakeStorePerm{
				effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
					return []string{"org.members.read"}, nil
				},
			},
			code: "org.members.read",
			want: true,
		},
		{
			name:   "missing permission",
			setup: &fakeStorePerm{
				effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
					return []string{"org.members.read"}, nil
				},
			},
			code: "org.members.manage",
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allowed, err := CheckPermission(ctx, tt.setup, orgID, userID, tt.code)
			if err != nil {
				t.Fatalf("CheckPermission() error = %v", err)
			}
			if allowed != tt.want {
				t.Errorf("CheckPermission() = %v, want %v", allowed, tt.want)
			}
		})
	}
}

func TestCheckPermissions(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()

	setup := &fakeStorePerm{
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.members.read", "org.roles.read"}, nil
		},
	}

	allowed, missing, results, err := CheckPermissions(ctx, setup, orgID, userID, []string{"org.members.read", "org.members.manage"})
	if err != nil {
		t.Fatalf("CheckPermissions() error = %v", err)
	}
	if allowed {
		t.Error("CheckPermissions() allowed = true, want false")
	}
	if len(missing) != 1 || missing[0] != "org.members.manage" {
		t.Errorf("CheckPermissions() missing = %v, want [org.members.manage]", missing)
	}
	if _, ok := results["org.members.read"]; !ok || !results["org.members.read"] {
		t.Errorf("CheckPermissions() results[org.members.read] = %v, want true", results["org.members.read"])
	}
}

func TestValidatePermissionCodes(t *testing.T) {
	tests := []struct {
		name    string
		input   []string
		want    []string
		wantErr bool
	}{
		{name: "valid codes", input: []string{"org.members.read", "org.roles.read"}, want: []string{"org.members.read", "org.roles.read"}},
		{name: "empty code returns error", input: []string{"", "org.members.read"}, wantErr: true},
		{name: "wildcard returns error", input: []string{"*"}, wantErr: true},
		{name: "duplicates removed", input: []string{"org.members.read", "org.members.read"}, want: []string{"org.members.read"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ValidatePermissionCodes(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ValidatePermissionCodes() expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidatePermissionCodes() error = %v", err)
			}
			if len(got) != len(tt.want) {
				t.Errorf("ValidatePermissionCodes() = %v, want %v", got, tt.want)
			}
		})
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