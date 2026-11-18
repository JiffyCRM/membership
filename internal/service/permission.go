package service

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/permission"
)

func (s *MembershipService) ListPermissions(ctx context.Context, req *membershipv1.ListPermissionsRequest) (*membershipv1.ListPermissionsResponse, error) {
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

	permissions, err := s.store.ListPermissions(ctx)
	if err != nil {
		return nil, s.mapStoreError("ListPermissions", err)
	}

	resp := &membershipv1.ListPermissionsResponse{
		Permissions: make([]*membershipv1.Permission, 0, len(permissions)),
	}
	for _, item := range permissions {
		resp.Permissions = append(resp.Permissions, permissionToProto(item))
	}
	return resp, nil
}

func (s *MembershipService) GetEffectivePermissions(ctx context.Context, req *membershipv1.GetEffectivePermissionsRequest) (*membershipv1.EffectivePermissions, error) {
	callerID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	targetID := callerID
	if req.InternalId != nil {
		targetID, err = parseUUIDField("internal_id", req.GetInternalId())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
	}

	permissionSet, err := s.effectivePermissionSet(ctx, organizationID, targetID)
	if err != nil {
		return nil, err
	}
	permissions := make([]string, 0, len(permissionSet))
	for code := range permissionSet {
		permissions = append(permissions, code)
	}
	sort.Strings(permissions)

	return &membershipv1.EffectivePermissions{
		OrganizationId: organizationID.String(),
		InternalId:     targetID.String(),
		Permissions:    permissions,
	}, nil
}

func (s *MembershipService) CheckPermission(ctx context.Context, req *membershipv1.CheckPermissionRequest) (*membershipv1.CheckPermissionResponse, error) {
	callerID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	targetID, code, err := resolvePermissionCheck(ctx, callerID, req.GetInternalId(), req.GetPermission())
	if err != nil {
		return nil, err
	}

	permissions, err := s.effectivePermissionSet(ctx, organizationID, targetID)
	if err != nil {
		return nil, err
	}
	_, allowed := permissions[code]
	return &membershipv1.CheckPermissionResponse{Allowed: allowed, Permission: code}, nil
}

func (s *MembershipService) CheckPermissions(ctx context.Context, req *membershipv1.CheckPermissionsRequest) (*membershipv1.CheckPermissionsResponse, error) {
	callerID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	targetID := callerID
	if req.InternalId != nil {
		targetID, err = parseUUIDField("internal_id", req.GetInternalId())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
	}

	normalizedCodes, err := normalizePermissionCodes(req.GetPermissions())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if len(normalizedCodes) == 0 {
		return nil, status.Error(codes.InvalidArgument, "permissions is required")
	}

	permissions, err := s.effectivePermissionSet(ctx, organizationID, targetID)
	if err != nil {
		return nil, err
	}

	result := make(map[string]bool, len(normalizedCodes))
	missing := make([]string, 0)
	for _, code := range normalizedCodes {
		_, allowed := permissions[code]
		result[code] = allowed
		if !allowed {
			missing = append(missing, code)
		}
	}
	sort.Strings(missing)

	return &membershipv1.CheckPermissionsResponse{
		Allowed:            len(missing) == 0,
		MissingPermissions: missing,
		Results:            result,
	}, nil
}

func resolvePermissionCheck(ctx context.Context, callerID uuid.UUID, rawInternalID, rawCode string) (uuid.UUID, string, error) {
	targetID := callerID
	if strings.TrimSpace(rawInternalID) != "" {
		parsed, err := parseUUIDField("internal_id", rawInternalID)
		if err != nil {
			return uuid.Nil, "", status.Error(codes.InvalidArgument, err.Error())
		}
		targetID = parsed
	}

	code := strings.TrimSpace(rawCode)
	if code == "" {
		return uuid.Nil, "", status.Error(codes.InvalidArgument, "permission is required")
	}
	normalized, err := normalizePermissionCodes([]string{code})
	if err != nil {
		return uuid.Nil, "", status.Error(codes.InvalidArgument, err.Error())
	}
	return targetID, normalized[0], nil
}
