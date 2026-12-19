package service

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	dm "github.com/JiffyCRM/membership/internal/domain"
	dmorg "github.com/JiffyCRM/membership/internal/domain/organization"
	"github.com/JiffyCRM/membership/internal/store"
)

func (s *MembershipService) CreateOrganization(ctx context.Context, req *membershipv1.CreateOrganizationRequest) (*membershipv1.Organization, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}

	org, err := dmorg.CreateOrganization(ctx, s.store, userID, req.GetName(), req.GetSlug())
	if err != nil {
		return nil, s.mapDomainError(err)
	}
	s.auditCreateOrganization(ctx, userID, org.ID, req.GetIsAgentic())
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

	org, err := dmorg.GetOrganization(ctx, s.store, organizationID, userID)
	if err != nil {
		return nil, s.mapDomainError(err)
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

	input := store.UpdateOrganizationInput{}
	if req.Name != nil {
		name := req.GetName()
		input.Name = &name
	}
	if req.Slug != nil {
		slug := req.GetSlug()
		input.Slug = &slug
	}
	if req.Status != nil {
		status := *req.Status
		input.Status = &status
	}

	org, err := dmorg.UpdateOrganization(ctx, s.store, organizationID, userID, input)
	if err != nil {
		return nil, s.mapDomainError(err)
	}
	return organizationToProto(org), nil
}

func (s *MembershipService) ListMyOrganizations(ctx context.Context, _ *membershipv1.ListMyOrganizationsRequest) (*membershipv1.ListOrganizationsResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}

	organizations, err := dmorg.ListOrganizationsForUser(ctx, s.store, userID)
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

// mapDomainError converts a domain error to a gRPC status error
func (s *MembershipService) mapDomainError(err error) error {
	if derr, ok := err.(dm.DomainError); ok {
		return status.Error(derr.Code, derr.Err.Error())
	}
	return status.Error(codes.Internal, err.Error())
}
