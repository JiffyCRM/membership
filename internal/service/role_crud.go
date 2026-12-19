package service

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/audit"
	dm "github.com/JiffyCRM/membership/internal/domain"
	dmrole "github.com/JiffyCRM/membership/internal/domain/role"
	perm "github.com/JiffyCRM/membership/internal/permission"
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

	_, _, err = s.authorize(ctx, organizationID, userID, perm.RolesRead)
	if err != nil {
		return nil, err
	}

	roles, err := dmrole.ListRoles(ctx, s.store, organizationID, userID)
	if err != nil {
		return nil, s.mapDomainError(err)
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

	input := store.CreateRoleInput{
		ID:             newServiceID(),
		OrganizationID: organizationID,
		Name:           req.GetName(),
		Position:       req.Position,
		Color:          req.GetColor(),
		Hoist:          req.GetHoist(),
		Mentionable:    req.GetMentionable(),
		Permissions:    req.GetPermissions(),
	}

	role, err := dmrole.CreateRole(ctx, s.store, organizationID, userID, input)
	if err != nil {
		return nil, s.mapDomainError(err)
	}
	s.auditRoleEvent(ctx, userID, organizationID, audit.EventCreateRole, role.ID, req.GetIsAgentic())
	return roleToProto(*role), nil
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

	var input store.UpdateRoleInput
	input.OrganizationID = organizationID
	input.RoleID = roleID

	if req.Name != nil {
		name := req.GetName()
		input.Name = &name
	}
	if req.Color != nil {
		color := req.GetColor()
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
		input.Permissions = req.GetPermissions()
		input.ReplacePermissions = true
	}

	updated, err := dmrole.UpdateRole(ctx, s.store, organizationID, userID, roleID, input)
	if err != nil {
		return nil, s.mapDomainError(err)
	}
	s.auditRoleEvent(ctx, userID, organizationID, audit.EventUpdateRole, updated.ID, req.GetIsAgentic())
	return roleToProto(*updated), nil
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

	_, _, err = s.authorize(ctx, organizationID, userID, perm.RolesManage)
	if err != nil {
		return nil, err
	}

	err = dmrole.DeleteRole(ctx, s.store, organizationID, userID, roleID)
	if err != nil {
		if derr, ok := err.(dm.DomainError); ok {
			if derr.Code == codes.NotFound {
				return nil, status.Error(codes.NotFound, "role not found")
			}
			if derr.Code == codes.InvalidArgument {
				return nil, status.Error(codes.InvalidArgument, derr.Err.Error())
			}
		}
		return nil, s.mapDomainError(err)
	}
	dm.PermissionCache.Invalidate(organizationID.String())
	s.auditRoleEvent(ctx, userID, organizationID, audit.EventDeleteRole, roleID, req.GetIsAgentic())
	return &emptypb.Empty{}, nil
}
