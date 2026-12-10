package organization

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	dm "github.com/JiffyCRM/membership/internal/domain"
	dmpermission "github.com/JiffyCRM/membership/internal/domain/permission"
	perm "github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

// CreateOrganization creates a new organization with @everyone and Owner roles.
// The slug is required and must be unique; the display name is optional and
// defaults to the slug when omitted.
func CreateOrganization(ctx context.Context, s store.Store, creatorID uuid.UUID, name, slug string) (store.Organization, error) {
	normalizedSlug, err := normalizeRequiredSlug(slug)
	if err != nil {
		return store.Organization{}, dm.NewDomainError(err, codes.InvalidArgument)
	}
	normalizedName := strings.TrimSpace(name)
	if normalizedName == "" {
		normalizedName = normalizedSlug
	} else if err := validateOptionalName(normalizedName); err != nil {
		return store.Organization{}, dm.NewDomainError(err, codes.InvalidArgument)
	}

	org, err := s.CreateOrganization(ctx, store.CreateOrganizationInput{
		ID:        newServiceID(),
		Name:      normalizedName,
		Slug:      normalizedSlug,
		CreatorID: creatorID,
	})
	if err != nil {
		if errors.Is(err, store.ErrAlreadyExists) {
			return store.Organization{}, dm.NewDomainError(errors.New("slug is already taken"), codes.AlreadyExists)
		}
		return store.Organization{}, dm.NewDomainError(err, codes.Internal)
	}
	return org, nil
}

// GetOrganization returns an organization if the actor has read permission
func GetOrganization(ctx context.Context, s store.Store, organizationID, actorID uuid.UUID) (store.Organization, error) {
	member, err := s.GetMember(ctx, organizationID, actorID)
	if err != nil {
		return store.Organization{}, dm.NewDomainError(dm.ErrNotMember, codes.PermissionDenied)
	}
	if member.Status != "active" {
		return store.Organization{}, dm.NewDomainError(dm.ErrNotActive, codes.PermissionDenied)
	}

	_, err = dmpermission.CheckPermission(ctx, s, organizationID, actorID, perm.OrgRead)
	if err != nil {
		return store.Organization{}, err
	}

	org, err := s.GetOrganization(ctx, organizationID)
	if err != nil {
		return store.Organization{}, dm.NewDomainError(err, codes.Internal)
	}
	return org, nil
}

// UpdateOrganization updates an organization if the actor has update permission
func UpdateOrganization(ctx context.Context, s store.Store, organizationID uuid.UUID, actorID uuid.UUID, input store.UpdateOrganizationInput) (store.Organization, error) {
	member, err := s.GetMember(ctx, organizationID, actorID)
	if err != nil {
		return store.Organization{}, dm.NewDomainError(dm.ErrNotMember, codes.PermissionDenied)
	}
	if member.Status != "active" {
		return store.Organization{}, dm.NewDomainError(dm.ErrNotActive, codes.PermissionDenied)
	}

	_, err = dmpermission.CheckPermission(ctx, s, organizationID, actorID, perm.OrgUpdate)
	if err != nil {
		return store.Organization{}, err
	}

	if input.Name != nil {
		name, err := normalizeRequiredName("name", *input.Name, 100)
		if err != nil {
			return store.Organization{}, dm.NewDomainError(err, codes.InvalidArgument)
		}
		input.Name = &name
	}
	if input.Slug != nil && strings.TrimSpace(*input.Slug) != "" {
		slug, err := normalizeRequiredSlug(*input.Slug)
		if err != nil {
			return store.Organization{}, dm.NewDomainError(err, codes.InvalidArgument)
		}
		input.Slug = &slug
	}
	if input.Status != nil {
		if err := validateOrganizationStatus(*input.Status); err != nil {
			return store.Organization{}, dm.NewDomainError(err, codes.InvalidArgument)
		}
	}
	if input.Name == nil && input.Slug == nil && input.Status == nil {
		return store.Organization{}, dm.NewDomainError(dm.ErrInvalidArgument, codes.InvalidArgument)
	}

	org, err := s.UpdateOrganization(ctx, organizationID, input)
	if err != nil {
		if errors.Is(err, store.ErrAlreadyExists) {
			return store.Organization{}, dm.NewDomainError(errors.New("slug is already taken"), codes.AlreadyExists)
		}
		return store.Organization{}, dm.NewDomainError(err, codes.Internal)
	}
	return org, nil
}

// ListOrganizationsForUser returns all organizations for a user
func ListOrganizationsForUser(ctx context.Context, s store.Store, userID uuid.UUID) ([]store.Organization, error) {
	organizations, err := s.ListOrganizationsForUser(ctx, userID)
	if err != nil {
		return nil, dm.NewDomainError(err, codes.Internal)
	}
	return organizations, nil
}

// Helper functions

func normalizeRequiredName(field, raw string, maxLength int) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", dm.ErrInvalidArgument
	}
	if len(value) > maxLength {
		return "", dm.ErrInvalidArgument
	}
	if strings.ContainsAny(value, "\r\n\t") {
		return "", dm.ErrInvalidArgument
	}
	return value, nil
}

func normalizeSlug(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", nil
	}
	if len(value) > 64 {
		return "", dm.ErrInvalidArgument
	}
	return value, nil
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func normalizeRequiredSlug(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", errors.New("slug is required")
	}
	if len(value) > 64 {
		return "", errors.New("slug must be at most 64 characters")
	}
	if !slugPattern.MatchString(value) {
		return "", errors.New("slug must contain only lowercase letters, digits, and single hyphens")
	}
	return value, nil
}

// validateOptionalName applies the same rules as normalizeRequiredName to a
// name the caller actually provided (already trimmed, non-empty).
func validateOptionalName(value string) error {
	if len(value) > 100 {
		return errors.New("name must be at most 100 characters")
	}
	if strings.ContainsAny(value, "\r\n\t") {
		return errors.New("name must not contain control characters")
	}
	return nil
}

func validateOrganizationStatus(status string) error {
	switch status {
	case "active", "suspended":
		return nil
	default:
		return dm.ErrInvalidArgument
	}
}

func newServiceID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}
