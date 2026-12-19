package service

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	dm "github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/permission"
)

func (s *MembershipService) ReorderRoles(ctx context.Context, req *membershipv1.ReorderRolesRequest) (*membershipv1.ListRolesResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	actor, _, err := s.authorize(ctx, organizationID, userID, permission.RolesManage)
	if err != nil {
		return nil, err
	}

	roleIDs, err := normalizeRoleIDs(req.GetRoleIds())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if len(roleIDs) != len(req.GetRoleIds()) {
		return nil, status.Error(codes.InvalidArgument, "role_ids must not contain duplicates")
	}

	roles, err := s.store.ListRoles(ctx, organizationID)
	if err != nil {
		return nil, s.mapStoreError("ListRoles", err)
	}
	manageable := rolesBelowActor(roles, actor.HighestPosition)
	if len(manageable) != len(roleIDs) {
		return nil, status.Error(codes.InvalidArgument, "role_ids must contain every role below your highest role")
	}
	manageableSet := make(map[uuid.UUID]bool, len(manageable))
	for _, role := range manageable {
		manageableSet[role.ID] = true
	}
	for _, roleID := range roleIDs {
		if !manageableSet[roleID] {
			return nil, status.Error(codes.InvalidArgument, "role_ids must contain only roles below your highest role")
		}
	}

	updated, err := s.store.ReorderRoles(ctx, organizationID, roleIDs, actor.HighestPosition)
	if err != nil {
		return nil, s.mapStoreError("ReorderRoles", err)
	}
	dm.PermissionCache.Invalidate(organizationID.String())
	s.auditReorderRoles(ctx, userID, organizationID, req.GetIsAgentic())
	return &membershipv1.ListRolesResponse{Roles: rolesToProto(updated)}, nil
}
