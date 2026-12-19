package permission

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/store"
)

// ListPermissions returns all permissions for an organization
func ListPermissions(ctx context.Context, s store.Store, organizationID uuid.UUID) ([]store.Permission, error) {
	return s.ListPermissions(ctx)
}

// GetEffectivePermissions returns effective permissions for a target
func GetEffectivePermissions(ctx context.Context, s store.Store, organizationID, targetID uuid.UUID) ([]string, error) {
	permissionSet, err := effectivePermissionSet(ctx, s, organizationID, targetID)
	if err != nil {
		return nil, err
	}
	permissions := make([]string, 0, len(permissionSet))
	for code := range permissionSet {
		permissions = append(permissions, code)
	}
	sort.Strings(permissions)
	return permissions, nil
}

// CheckPermission checks if a target has a specific permission
func CheckPermission(ctx context.Context, s store.Store, organizationID, targetID uuid.UUID, code string) (bool, error) {
	permissions, err := effectivePermissionSet(ctx, s, organizationID, targetID)
	if err != nil {
		return false, err
	}
	_, allowed := permissions[code]
	return allowed, nil
}

// CheckPermissions checks if a target has all specified permissions
func CheckPermissions(ctx context.Context, s store.Store, organizationID, targetID uuid.UUID, codes []string) (bool, []string, map[string]bool, error) {
	permissions, err := effectivePermissionSet(ctx, s, organizationID, targetID)
	if err != nil {
		return false, nil, nil, err
	}

	result := make(map[string]bool, len(codes))
	missing := make([]string, 0)
	for _, code := range codes {
		_, allowed := permissions[code]
		result[code] = allowed
		if !allowed {
			missing = append(missing, code)
		}
	}
	sort.Strings(missing)

	return len(missing) == 0, missing, result, nil
}

// effectivePermissionSet is the internal function to get effective permissions
func effectivePermissionSet(ctx context.Context, s store.Store, organizationID, internalID uuid.UUID) (map[string]struct{}, error) {
	orgIDStr := organizationID.String()
	intIDStr := internalID.String()

	cached, ok := domain.PermissionCache.Get(orgIDStr, intIDStr)
	if ok {
		return cached, nil
	}

	permCodes, err := s.EffectivePermissions(ctx, organizationID, internalID)
	if err != nil {
		return nil, err
	}
	set := make(map[string]struct{}, len(permCodes))
	for _, code := range permCodes {
		set[code] = struct{}{}
	}
	domain.PermissionCache.Set(orgIDStr, intIDStr, set)
	return set, nil
}

// ValidatePermissionCodes normalizes and validates permission codes
func ValidatePermissionCodes(codes []string) ([]string, error) {
	seen := make(map[string]bool, len(codes))
	result := make([]string, 0, len(codes))
	for _, raw := range codes {
		code := strings.TrimSpace(raw)
		if code == "" {
			return nil, domain.ErrInvalidArgument
		}
		if code == "*" {
			return nil, domain.ErrInvalidArgument
		}
		if len(code) > 128 {
			return nil, domain.ErrInvalidArgument
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		result = append(result, code)
	}
	return result, nil
}
