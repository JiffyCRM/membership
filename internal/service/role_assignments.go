package service

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/audit"
	dm "github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func (s *MembershipService) AssignRoles(ctx context.Context, req *membershipv1.AssignRolesRequest) (*membershipv1.Member, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	internalID, err := parseUUIDField("internal_id", req.GetInternalId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	actor, actorPermissions, err := s.authorize(ctx, organizationID, userID, permission.RolesAssign)
	if err != nil {
		return nil, err
	}

	roleIDs, err := normalizeRoleIDs(req.GetRoleIds())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if len(roleIDs) == 0 {
		return nil, status.Error(codes.InvalidArgument, "role_ids is required")
	}

	target, err := s.store.GetMember(ctx, organizationID, internalID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "member not found")
		}
		return nil, s.mapStoreError("GetMember", err)
	}
	if !actorHasWildcard(actorPermissions) {
		if err := requireStrictlyBelow(actor.HighestPosition, target.HighestPosition, "member"); err != nil {
			return nil, err
		}
	}

	roles, err := s.store.GetRolesByIDs(ctx, organizationID, roleIDs)
	if err != nil {
		return nil, s.mapStoreError("GetRolesByIDs", err)
	}
	if len(roles) != len(roleIDs) {
		return nil, status.Error(codes.NotFound, "one or more roles were not found")
	}
	for _, role := range roles {
		if !actorHasWildcard(actorPermissions) {
			if err := requireRoleBelowActor(role, actor.HighestPosition); err != nil {
				return nil, err
			}
		}
		if err := requirePermissionSubset(role.Permissions, actorPermissions); err != nil {
			return nil, err
		}
	}

	member, err := s.store.AssignRoles(ctx, organizationID, internalID, roleIDs, userID)
	if err != nil {
		return nil, s.mapStoreError("AssignRoles", err)
	}
	dm.PermissionCache.Invalidate(organizationID.String())
	s.auditRoleAssignment(ctx, userID, organizationID, audit.EventAssignRoles, roleIDs, internalID, req.GetIsAgentic())
	return memberToProto(member), nil
}

func (s *MembershipService) RemoveRoles(ctx context.Context, req *membershipv1.RemoveRolesRequest) (*membershipv1.Member, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	internalID, err := parseUUIDField("internal_id", req.GetInternalId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	actor, actorPermissions, err := s.authorize(ctx, organizationID, userID, permission.RolesAssign)
	if err != nil {
		return nil, err
	}

	roleIDs, err := normalizeRoleIDs(req.GetRoleIds())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if len(roleIDs) == 0 {
		return nil, status.Error(codes.InvalidArgument, "role_ids is required")
	}

	target, err := s.store.GetMember(ctx, organizationID, internalID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "member not found")
		}
		return nil, s.mapStoreError("GetMember", err)
	}
	if !actorHasWildcard(actorPermissions) {
		if err := requireStrictlyBelow(actor.HighestPosition, target.HighestPosition, "member"); err != nil {
			return nil, err
		}
	}

	roles, err := s.store.GetRolesByIDs(ctx, organizationID, roleIDs)
	if err != nil {
		return nil, s.mapStoreError("GetRolesByIDs", err)
	}
	if len(roles) != len(roleIDs) {
		return nil, status.Error(codes.NotFound, "one or more roles were not found")
	}
	for _, role := range roles {
		if !actorHasWildcard(actorPermissions) {
			if err := requireRoleBelowActor(role, actor.HighestPosition); err != nil {
				return nil, err
			}
		}
	}

	member, err := s.store.RemoveRoles(ctx, organizationID, internalID, roleIDs)
	if err != nil {
		return nil, s.mapStoreError("RemoveRoles", err)
	}
	dm.PermissionCache.Invalidate(organizationID.String())
	s.auditRoleAssignment(ctx, userID, organizationID, audit.EventRemoveRoles, roleIDs, internalID, req.GetIsAgentic())
	return memberToProto(member), nil
}
