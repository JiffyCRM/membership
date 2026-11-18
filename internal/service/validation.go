package service

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

var (
	slugPattern           = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	colorPattern          = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	permissionCodePattern = regexp.MustCompile(`^[a-z0-9_]+(?:\.[a-z0-9_]+)+$`)
)

func parseUUIDField(field, raw string) (uuid.UUID, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return uuid.Nil, fmt.Errorf("%s is required", field)
	}
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fmt.Errorf("%s must be a valid UUID", field)
	}
	return id, nil
}

func normalizeRequiredName(field, raw string, maxLength int) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("%s is required", field)
	}
	if len(value) > maxLength {
		return "", fmt.Errorf("%s must be at most %d characters", field, maxLength)
	}
	if strings.ContainsAny(value, "\r\n\t") {
		return "", fmt.Errorf("%s must not contain control characters", field)
	}
	return value, nil
}

func normalizeSlug(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", nil
	}
	if len(value) > 64 {
		return "", errors.New("slug must be at most 64 characters")
	}
	if !slugPattern.MatchString(value) {
		return "", errors.New("slug must contain only lowercase letters, digits, and single hyphens")
	}
	return value, nil
}

func normalizeColor(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", nil
	}
	if !colorPattern.MatchString(value) {
		return "", errors.New("color must be a #rrggbb hex value")
	}
	return value, nil
}

func validateOrganizationStatus(status string) error {
	switch status {
	case "active", "suspended":
		return nil
	default:
		return errors.New("status must be active or suspended")
	}
}

func validateMemberStatus(status string) error {
	switch status {
	case "active", "suspended":
		return nil
	default:
		return errors.New("status must be active or suspended")
	}
}

func validateInvitationStatusFilter(status string) error {
	switch status {
	case "", "pending", "accepted", "revoked", "expired":
		return nil
	default:
		return errors.New("status_filter must be pending, accepted, revoked, or expired")
	}
}

func normalizePermissionCodes(codes []string) ([]string, error) {
	seen := make(map[string]bool, len(codes))
	result := make([]string, 0, len(codes))
	for _, raw := range codes {
		code := strings.TrimSpace(raw)
		if code == "" {
			return nil, errors.New("permission codes must not be empty")
		}
		if code == "*" {
			return nil, errors.New("the * permission is reserved")
		}
		if len(code) > 128 || !permissionCodePattern.MatchString(code) {
			return nil, fmt.Errorf("invalid permission code %q", code)
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		result = append(result, code)
	}
	return result, nil
}

func normalizeRoleIDs(raw []string) ([]uuid.UUID, error) {
	seen := make(map[uuid.UUID]bool, len(raw))
	result := make([]uuid.UUID, 0, len(raw))
	for _, value := range raw {
		id, err := parseUUIDField("role_id", value)
		if err != nil {
			return nil, err
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, id)
	}
	return result, nil
}
