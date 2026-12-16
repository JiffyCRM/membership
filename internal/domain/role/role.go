package role

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	dm "github.com/JiffyCRM/membership/internal/domain"
	dmpermission "github.com/JiffyCRM/membership/internal/domain/permission"
	perm "github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

// ListRoles returns roles for an organization
func ListRoles(ctx context.Context, s store.Store, organizationID, actorID uuid.UUID) ([]store.Role, error) {
	member, err := s.GetMember(ctx, organizationID, actorID)
	if err != nil {
		return nil, dm.NewDomainError(dm.ErrNotMember, codes.PermissionDenied)
	}
	if member.Status != "active" {
		return nil, dm.NewDomainError(dm.ErrNotActive, codes.PermissionDenied)
	}

	_, err = dmpermission.CheckPermission(ctx, s, organizationID, actorID, perm.RolesRead)
	if err != nil {
		return nil, err
	}

	roles, err := s.ListRoles(ctx, organizationID)
	if err != nil {
		return nil, dm.NewDomainError(err, codes.Internal)
	}
	return roles, nil
}

// CreateRole creates a new role
func CreateRole(ctx context.Context, s store.Store, organizationID, actorID uuid.UUID, input store.CreateRoleInput) (*store.Role, error) {
	actor, err := s.GetMember(ctx, organizationID, actorID)
	if err != nil {
		return nil, dm.NewDomainError(dm.ErrNotMember, codes.PermissionDenied)
	}
	if actor.Status != "active" {
		return nil, dm.NewDomainError(dm.ErrNotActive, codes.PermissionDenied)
	}

	_, err = dmpermission.CheckPermission(ctx, s, organizationID, actorID, perm.RolesManage)
	if err != nil {
		return nil, err
	}

	if input.Position != nil {
		if *input.Position < 1 || *input.Position <= actor.HighestPosition {
			return nil, dm.NewDomainError(dm.ErrInvalidArgument, codes.InvalidArgument)
		}
	}

	if err := requirePermissionSubset(input.Permissions, actor); err != nil {
		return nil, err
	}

	input.ActorPosition = actor.HighestPosition
	role, err := s.CreateRole(ctx, input)
	if err != nil {
		return nil, storeRoleError(err, input.Name)
	}
	return &role, nil
}

// storeRoleError maps store errors from role writes to domain errors. A
// duplicate role name (case-insensitive unique index on lower(name)) is an
// AlreadyExists naming the role, not an internal error.
func storeRoleError(err error, name string) error {
	if errors.Is(err, store.ErrAlreadyExists) {
		return dm.NewDomainError(
			fmt.Errorf("a role named %q already exists", name),
			codes.AlreadyExists,
		)
	}
	return dm.NewDomainError(err, codes.Internal)
}

// UpdateRole updates a role
func UpdateRole(ctx context.Context, s store.Store, organizationID, actorID, roleID uuid.UUID, input store.UpdateRoleInput) (*store.Role, error) {
	actor, err := s.GetMember(ctx, organizationID, actorID)
	if err != nil {
		return nil, dm.NewDomainError(dm.ErrNotMember, codes.PermissionDenied)
	}
	if actor.Status != "active" {
		return nil, dm.NewDomainError(dm.ErrNotActive, codes.PermissionDenied)
	}

	_, err = dmpermission.CheckPermission(ctx, s, organizationID, actorID, perm.RolesManage)
	if err != nil {
		return nil, err
	}

	role, err := s.GetRole(ctx, organizationID, roleID)
	if err != nil {
		return nil, dm.NewDomainError(err, codes.Internal)
	}
	if role.Position <= actor.HighestPosition {
		return nil, dm.NewDomainError(dm.ErrPermissionDenied, codes.PermissionDenied)
	}
	if role.IsEveryone && input.Name != nil {
		return nil, dm.NewDomainError(dm.ErrInvalidArgument, codes.InvalidArgument)
	}

	updated, err := s.UpdateRole(ctx, input)
	if err != nil {
		name := ""
		if input.Name != nil {
			name = *input.Name
		}
		return nil, storeRoleError(err, name)
	}
	return &updated, nil
}

// DeleteRole deletes a role
func DeleteRole(ctx context.Context, s store.Store, organizationID, actorID, roleID uuid.UUID) error {
	actor, err := s.GetMember(ctx, organizationID, actorID)
	if err != nil {
		return dm.NewDomainError(dm.ErrNotMember, codes.PermissionDenied)
	}
	if actor.Status != "active" {
		return dm.NewDomainError(dm.ErrNotActive, codes.PermissionDenied)
	}

	_, err = dmpermission.CheckPermission(ctx, s, organizationID, actorID, perm.RolesManage)
	if err != nil {
		return err
	}

	role, err := s.GetRole(ctx, organizationID, roleID)
	if err != nil {
		return dm.NewDomainError(err, codes.Internal)
	}
	if role.IsEveryone {
		return dm.NewDomainError(dm.ErrInvalidArgument, codes.InvalidArgument)
	}
	if role.Position <= actor.HighestPosition {
		return dm.NewDomainError(dm.ErrPermissionDenied, codes.PermissionDenied)
	}

	if err := s.DeleteRole(ctx, organizationID, roleID); err != nil {
		return dm.NewDomainError(err, codes.Internal)
	}
	return nil
}

// requirePermissionSubset checks that all requested permissions are held by actor
func requirePermissionSubset(permissions []string, actor store.Member) error {
	actorPerms := make(map[string]struct{})
	for _, role := range actor.Roles {
		for _, code := range role.Permissions {
			actorPerms[code] = struct{}{}
		}
	}
	for _, code := range permissions {
		if code == "*" {
			return dm.NewDomainError(dm.ErrInvalidArgument, codes.InvalidArgument)
		}
		if _, hasWildcard := actorPerms["*"]; hasWildcard {
			continue
		}
		if _, ok := actorPerms[code]; !ok {
			return dm.NewDomainError(dm.ErrPermissionDenied, codes.PermissionDenied)
		}
	}
	return nil
}
