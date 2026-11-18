package service

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func (s *MembershipService) ListRoles(ctx context.Context, req *membershipv1.ListRolesRequest) (*membershipv1.ListRolesResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if _, _, err := s.authorize(ctx, organizationID, userID, permission.RolesRead); err != nil {
		return nil, err
	}

	roles, err := s.store.ListRoles(ctx, organizationID)
	if err != nil {
		return nil, s.mapStoreError("ListRoles", err)
	}
	return &membershipv1.ListRolesResponse{Roles: rolesToProto(roles)}, nil
}

func (s *MembershipService) CreateRole(ctx context.Context, req *membershipv1.CreateRoleRequest) (*membershipv1.Role, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	actor, actorPermissions, err := s.authorize(ctx, organizationID, userID, permission.RolesManage)
	if err != nil {
		return nil, err
	}

	name, err := normalizeRequiredName("name", req.GetName(), 64)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	color, err := normalizeColor(req.GetColor())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	permissions, err := s.validateRolePermissions(ctx, req.GetPermissions())
	if err != nil {
		return nil, err
	}
	if err := requirePermissionSubset(permissions, actorPermissions); err != nil {
		return nil, err
	}

	var position *int32
	if req.Position != nil {
		value := req.GetPosition()
		if value < 1 || value >= actor.HighestPosition {
			return nil, status.Error(codes.InvalidArgument, "position must be at least 1 and below your highest role")
		}
		position = &value
	}

	role, err := s.store.CreateRole(ctx, store.CreateRoleInput{
		ID:             newServiceID(),
		OrganizationID: organizationID,
		Name:           name,
		Position:       position,
		ActorPosition:  actor.HighestPosition,
		Color:          color,
		Hoist:          req.GetHoist(),
		Mentionable:    req.GetMentionable(),
		Permissions:    permissions,
	})
	if err != nil {
		return nil, s.mapStoreError("CreateRole", err)
	}
	s.cache.invalidateOrganization(organizationID)
	return roleToProto(role), nil
}

func (s *MembershipService) UpdateRole(ctx context.Context, req *membershipv1.UpdateRoleRequest) (*membershipv1.Role, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	roleID, err := parseUUIDField("role_id", req.GetRoleId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	actor, actorPermissions, err := s.authorize(ctx, organizationID, userID, permission.RolesManage)
	if err != nil {
		return nil, err
	}

	role, err := s.store.GetRole(ctx, organizationID, roleID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "role not found")
		}
		return nil, s.mapStoreError("GetRole", err)
	}
	if role.Position >= actor.HighestPosition {
		return nil, status.Error(codes.PermissionDenied, "cannot edit a role at or above your highest role")
	}
	if role.IsEveryone && req.Name != nil {
		return nil, status.Error(codes.InvalidArgument, "the @everyone role cannot be renamed")
	}

	var input store.UpdateRoleInput
	input.OrganizationID = organizationID
	input.RoleID = roleID

	if req.Name != nil {
		name, err := normalizeRequiredName("name", req.GetName(), 64)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		input.Name = &name
	}
	if req.Color != nil {
		color, err := normalizeColor(req.GetColor())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		input.Color = &color
	}
	if req.Hoist != nil {
		value := req.GetHoist()
		input.Hoist = &value
	}
	if req.Mentionable != nil {
		value := req.GetMentionable()
		input.Mentionable = &value
	}
	if req.ReplacePermissions {
		permissions, err := s.validateRolePermissions(ctx, req.GetPermissions())
		if err != nil {
			return nil, err
		}
		if err := requirePermissionSubset(permissions, actorPermissions); err != nil {
			return nil, err
		}
		input.Permissions = permissions
		input.ReplacePermissions = true
	} else if len(req.GetPermissions()) > 0 {
		return nil, status.Error(codes.InvalidArgument, "replace_permissions must be true when permissions are provided")
	}

	if input.Name == nil && input.Color == nil && input.Hoist == nil &&
		input.Mentionable == nil && !input.ReplacePermissions {
		return nil, status.Error(codes.InvalidArgument, "at least one field must be provided")
	}

	updated, err := s.store.UpdateRole(ctx, input)
	if err != nil {
		return nil, s.mapStoreError("UpdateRole", err)
	}
	s.cache.invalidateOrganization(organizationID)
	return roleToProto(updated), nil
}

func (s *MembershipService) DeleteRole(ctx context.Context, req *membershipv1.DeleteRoleRequest) (*emptypb.Empty, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	roleID, err := parseUUIDField("role_id", req.GetRoleId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	actor, _, err := s.authorize(ctx, organizationID, userID, permission.RolesManage)
	if err != nil {
		return nil, err
	}

	role, err := s.store.GetRole(ctx, organizationID, roleID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "role not found")
		}
		return nil, s.mapStoreError("GetRole", err)
	}
	if role.IsEveryone {
		return nil, status.Error(codes.InvalidArgument, "the @everyone role cannot be deleted")
	}
	if role.Position >= actor.HighestPosition {
		return nil, status.Error(codes.PermissionDenied, "cannot delete a role at or above your highest role")
	}

	if err := s.store.DeleteRole(ctx, organizationID, roleID); err != nil {
		return nil, s.mapStoreError("DeleteRole", err)
	}
	s.cache.invalidateOrganization(organizationID)
	return &emptypb.Empty{}, nil
}
