package service

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func (s *MembershipService) CreateOrganization(ctx context.Context, req *membershipv1.CreateOrganizationRequest) (*membershipv1.Organization, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}

	name, err := normalizeRequiredName("name", req.GetName(), 100)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	slug, err := normalizeSlug(req.GetSlug())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	org, err := s.store.CreateOrganization(ctx, store.CreateOrganizationInput{
		ID:        newServiceID(),
		Name:      name,
		Slug:      slug,
		CreatorID: userID,
	})
	if err != nil {
		return nil, s.mapStoreError("CreateOrganization", err)
	}
	return organizationToProto(org), nil
}

func (s *MembershipService) GetOrganization(ctx context.Context, req *membershipv1.GetOrganizationRequest) (*membershipv1.Organization, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if _, _, err := s.authorize(ctx, organizationID, userID, permission.OrgRead); err != nil {
		return nil, err
	}

	org, err := s.store.GetOrganization(ctx, organizationID)
	if err != nil {
		return nil, s.mapStoreError("GetOrganization", err)
	}
	return organizationToProto(org), nil
}

func (s *MembershipService) UpdateOrganization(ctx context.Context, req *membershipv1.UpdateOrganizationRequest) (*membershipv1.Organization, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if _, _, err := s.authorize(ctx, organizationID, userID, permission.OrgUpdate); err != nil {
		return nil, err
	}

	var input store.UpdateOrganizationInput
	if req.Name != nil {
		name, err := normalizeRequiredName("name", req.GetName(), 100)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		input.Name = &name
	}
	if req.Slug != nil {
		slug, err := normalizeSlug(req.GetSlug())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		input.Slug = &slug
	}
	if req.Status != nil {
		orgStatus := req.GetStatus()
		if err := validateOrganizationStatus(orgStatus); err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		input.Status = &orgStatus
	}
	if input.Name == nil && input.Slug == nil && input.Status == nil {
		return nil, status.Error(codes.InvalidArgument, "at least one field must be provided")
	}

	org, err := s.store.UpdateOrganization(ctx, organizationID, input)
	if err != nil {
		return nil, s.mapStoreError("UpdateOrganization", err)
	}
	return organizationToProto(org), nil
}

func (s *MembershipService) ListMyOrganizations(ctx context.Context, _ *membershipv1.ListMyOrganizationsRequest) (*membershipv1.ListOrganizationsResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}

	organizations, err := s.store.ListOrganizationsForUser(ctx, userID)
	if err != nil {
		return nil, s.mapStoreError("ListOrganizationsForUser", err)
	}

	resp := &membershipv1.ListOrganizationsResponse{
		Organizations: make([]*membershipv1.Organization, 0, len(organizations)),
	}
	for _, org := range organizations {
		resp.Organizations = append(resp.Organizations, organizationToProto(org))
	}
	return resp, nil
}
