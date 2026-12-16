package role

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	dm "github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/store"
)

type fakeStoreRole struct {
	store.Store

	getMemberFn  func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error)
	getRoleFn    func(context.Context, uuid.UUID, uuid.UUID) (store.Role, error)
	listRolesFn  func(context.Context, uuid.UUID) ([]store.Role, error)
	effectiveFn  func(context.Context, uuid.UUID, uuid.UUID) ([]string, error)
	createRoleFn func(context.Context, store.CreateRoleInput) (store.Role, error)
	updateRoleFn func(context.Context, store.UpdateRoleInput) (store.Role, error)
	deleteRoleFn func(context.Context, uuid.UUID, uuid.UUID) error
}

func (f *fakeStoreRole) GetMember(ctx context.Context, organizationID, internalID uuid.UUID) (store.Member, error) {
	if f.getMemberFn != nil {
		return f.getMemberFn(ctx, organizationID, internalID)
	}
	return store.Member{}, store.ErrNotFound
}

func (f *fakeStoreRole) GetRole(ctx context.Context, organizationID, roleID uuid.UUID) (store.Role, error) {
	if f.getRoleFn != nil {
		return f.getRoleFn(ctx, organizationID, roleID)
	}
	return store.Role{}, store.ErrNotFound
}

func (f *fakeStoreRole) ListRoles(ctx context.Context, organizationID uuid.UUID) ([]store.Role, error) {
	if f.listRolesFn != nil {
		return f.listRolesFn(ctx, organizationID)
	}
	return nil, store.ErrNotFound
}

func (f *fakeStoreRole) EffectivePermissions(ctx context.Context, organizationID, internalID uuid.UUID) ([]string, error) {
	if f.effectiveFn != nil {
		return f.effectiveFn(ctx, organizationID, internalID)
	}
	return nil, store.ErrNotFound
}

func (f *fakeStoreRole) CreateRole(ctx context.Context, input store.CreateRoleInput) (store.Role, error) {
	if f.createRoleFn != nil {
		return f.createRoleFn(ctx, input)
	}
	return store.Role{}, store.ErrNotFound
}

func (f *fakeStoreRole) UpdateRole(ctx context.Context, input store.UpdateRoleInput) (store.Role, error) {
	if f.updateRoleFn != nil {
		return f.updateRoleFn(ctx, input)
	}
	return store.Role{}, store.ErrNotFound
}

func (f *fakeStoreRole) DeleteRole(ctx context.Context, organizationID, roleID uuid.UUID) error {
	if f.deleteRoleFn != nil {
		return f.deleteRoleFn(ctx, organizationID, roleID)
	}
	return store.ErrNotFound
}

func TestListRoles(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()

	setup := &fakeStoreRole{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{Status: "active"}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.roles.read"}, nil
		},
		listRolesFn: func(context.Context, uuid.UUID) ([]store.Role, error) {
			return []store.Role{
				{Name: "Role 1"},
				{Name: "Role 2"},
			}, nil
		},
	}

	roles, err := ListRoles(ctx, setup, orgID, userID)
	if err != nil {
		t.Fatalf("ListRoles() error = %v", err)
	}
	if len(roles) != 2 {
		t.Errorf("ListRoles() = %d roles, want 2", len(roles))
	}
}

func TestCreateRole(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()

	setup := &fakeStoreRole{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{
				Status:          "active",
				HighestPosition: 10,
				Roles: []store.Role{
					{Name: "admin", Position: 10, Permissions: []string{"org.members.read"}},
				},
			}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.roles.manage"}, nil
		},
		createRoleFn: func(context.Context, store.CreateRoleInput) (store.Role, error) {
			return store.Role{Name: "New Role"}, nil
		},
	}

	input := store.CreateRoleInput{
		OrganizationID: orgID,
		Name:           "New Role",
		Position:       posPtr(50),
		ActorPosition:  10,
		Permissions:    []string{"org.members.read"},
	}

	_, err := CreateRole(ctx, setup, orgID, userID, input)
	if err != nil {
		t.Fatalf("CreateRole() error = %v", err)
	}
}

func TestCreateRolePositionTooHigh(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()

	setup := &fakeStoreRole{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{
				Status:          "active",
				HighestPosition: 10,
				Roles: []store.Role{
					{Name: "admin", Position: 10, Permissions: []string{"org.members.read"}},
				},
			}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.roles.manage"}, nil
		},
	}

	input := store.CreateRoleInput{
		OrganizationID: orgID,
		Name:           "New Role",
		Position:       posPtr(5),
		ActorPosition:  10,
		Permissions:    []string{"org.members.read"},
	}

	_, err := CreateRole(ctx, setup, orgID, userID, input)
	if err == nil {
		t.Fatal("CreateRole() expected error, got nil")
	}
	if err.Error() != "invalid argument" {
		t.Errorf("CreateRole() error = %q, want %q", err.Error(), "invalid argument")
	}
}

func TestCreateRoleDuplicateName(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()

	setup := &fakeStoreRole{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{
				Status:          "active",
				HighestPosition: 50,
				Roles: []store.Role{
					{Name: "admin", Position: 50, Permissions: []string{"org.members.read"}},
				},
			}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.roles.manage"}, nil
		},
		createRoleFn: func(context.Context, store.CreateRoleInput) (store.Role, error) {
			return store.Role{}, store.ErrAlreadyExists
		},
	}

	input := store.CreateRoleInput{
		OrganizationID: orgID,
		Name:           "Support",
		Permissions:    []string{"org.members.read"},
	}

	_, err := CreateRole(ctx, setup, orgID, userID, input)
	if err == nil {
		t.Fatal("CreateRole() expected error, got nil")
	}
	var derr dm.DomainError
	if !errors.As(err, &derr) {
		t.Fatalf("CreateRole() error = %T, want dm.DomainError", err)
	}
	if derr.Code != codes.AlreadyExists {
		t.Errorf("CreateRole() code = %v, want %v", derr.Code, codes.AlreadyExists)
	}
	if !strings.Contains(err.Error(), `"Support"`) {
		t.Errorf("CreateRole() error = %q, want it to name the duplicate role", err.Error())
	}
}

func TestDeleteRole(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()
	roleID := uuid.New()

	setup := &fakeStoreRole{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{
				Status:          "active",
				HighestPosition: 10,
				Roles: []store.Role{
					{Name: "admin", Position: 10, Permissions: []string{"org.members.read"}},
				},
			}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.roles.manage"}, nil
		},
		getRoleFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Role, error) {
			return store.Role{Position: 50, IsEveryone: false}, nil
		},
		deleteRoleFn: func(context.Context, uuid.UUID, uuid.UUID) error {
			return nil
		},
	}

	err := DeleteRole(ctx, setup, orgID, userID, roleID)
	if err != nil {
		t.Fatalf("DeleteRole() error = %v", err)
	}
}

func TestDeleteRoleEveryone(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()
	roleID := uuid.New()

	setup := &fakeStoreRole{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{
				Status:          "active",
				HighestPosition: 50,
				Roles: []store.Role{
					{Name: "admin", Position: 50, Permissions: []string{"org.members.read"}},
				},
			}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.roles.manage"}, nil
		},
		getRoleFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Role, error) {
			return store.Role{Position: store.EveryonePosition, IsEveryone: true}, nil
		},
	}

	err := DeleteRole(ctx, setup, orgID, userID, roleID)
	if err == nil {
		t.Fatal("DeleteRole() expected error, got nil")
	}
	if err.Error() != "invalid argument" {
		t.Errorf("DeleteRole() error = %q, want %q", err.Error(), "invalid argument")
	}
}

func posPtr(i int32) *int32 {
	return &i
}
