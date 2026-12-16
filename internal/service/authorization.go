package service

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func (s *MembershipService) validateRolePermissions(ctx context.Context, rawCodes []string) ([]string, error) {
	normalized, err := normalizePermissionCodes(rawCodes)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if len(normalized) == 0 {
		return normalized, nil
	}

	known, err := s.store.ListPermissionCodes(ctx)
	if err != nil {
		return nil, s.mapStoreError("ListPermissionCodes", err)
	}
	knownSet := make(map[string]struct{}, len(known))
	for _, code := range known {
		knownSet[code] = struct{}{}
	}
	for _, code := range normalized {
		if _, ok := knownSet[code]; !ok {
			return nil, status.Errorf(codes.InvalidArgument, "unknown permission code %q", code)
		}
	}
	return normalized, nil
}

func requirePermissionSubset(roleCodes []string, actorPermissions map[string]struct{}) error {
	for _, code := range roleCodes {
		if code == permission.Wildcard {
			return status.Error(codes.InvalidArgument, "the * permission is reserved")
		}
		if _, ok := actorPermissions[code]; !ok {
			return status.Errorf(codes.PermissionDenied, "cannot grant permission %q that you do not hold", code)
		}
	}
	return nil
}

func rolesBelowActor(roles []store.Role, actorPosition int32) []store.Role {
	manageable := make([]store.Role, 0, len(roles))
	for _, role := range roles {
		if role.Position < store.EveryonePosition && role.Position > actorPosition {
			manageable = append(manageable, role)
		}
	}
	return manageable
}

func roleMapByID(roles []store.Role) map[uuid.UUID]store.Role {
	result := make(map[uuid.UUID]store.Role, len(roles))
	for _, role := range roles {
		result[role.ID] = role
	}
	return result
}

func requireStrictlyBelow(actorPosition, targetPosition int32, subject string) error {
	if targetPosition <= actorPosition {
		return status.Errorf(codes.PermissionDenied, "cannot manage a %s at or above your highest role", subject)
	}
	return nil
}

func requireRoleBelowActor(role store.Role, actorPosition int32) error {
	if role.IsEveryone {
		return status.Error(codes.InvalidArgument, "the @everyone role cannot be assigned or deleted")
	}
	if role.Position <= actorPosition {
		return status.Errorf(codes.PermissionDenied, "cannot manage role %q at or above your highest role", role.Name)
	}
	return nil
}

// actorHasWildcard reports whether the caller holds the wildcard (*)
// permission, which exempts them from role-hierarchy checks.
func actorHasWildcard(permissions map[string]struct{}) bool {
	_, ok := permissions[permission.Wildcard]
	return ok
}
