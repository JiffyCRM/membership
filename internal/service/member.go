package service

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

func (s *MembershipService) ListMembers(ctx context.Context, req *membershipv1.ListMembersRequest) (*membershipv1.ListMembersResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if _, _, err := s.authorize(ctx, organizationID, userID, permission.MembersRead); err != nil {
		return nil, err
	}

	statusFilter := strings.TrimSpace(req.GetStatusFilter())
	switch statusFilter {
	case "", "invited", "active", "suspended":
	default:
		return nil, status.Error(codes.InvalidArgument, "status_filter must be invited, active, or suspended")
	}

	members, err := s.store.ListMembers(ctx, organizationID, statusFilter)
	if err != nil {
		return nil, s.mapStoreError("ListMembers", err)
	}

	resp := &membershipv1.ListMembersResponse{
		Members: make([]*membershipv1.Member, 0, len(members)),
	}
	for _, member := range members {
		resp.Members = append(resp.Members, memberToProto(member))
	}
	return resp, nil
}

func (s *MembershipService) GetMember(ctx context.Context, req *membershipv1.GetMemberRequest) (*membershipv1.Member, error) {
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

	if _, _, err := s.authorize(ctx, organizationID, userID, permission.MembersRead); err != nil {
		return nil, err
	}

	member, err := s.store.GetMember(ctx, organizationID, internalID)
	if err != nil {
		return nil, s.mapStoreError("GetMember", err)
	}
	return memberToProto(member), nil
}

func (s *MembershipService) RemoveMember(ctx context.Context, req *membershipv1.RemoveMemberRequest) (*emptypb.Empty, error) {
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

	actor, _, err := s.authorize(ctx, organizationID, userID, permission.MembersManage)
	if err != nil {
		return nil, err
	}

	target, err := s.store.GetMember(ctx, organizationID, internalID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "member not found")
		}
		return nil, s.mapStoreError("GetMember", err)
	}
	if err := requireStrictlyBelow(actor.HighestPosition, target.HighestPosition, "member"); err != nil {
		return nil, err
	}

	if err := s.store.RemoveMember(ctx, organizationID, internalID); err != nil {
		return nil, s.mapStoreError("RemoveMember", err)
	}
	s.cache.invalidateOrganization(organizationID)
	return &emptypb.Empty{}, nil
}

func (s *MembershipService) UpdateMemberStatus(ctx context.Context, req *membershipv1.UpdateMemberStatusRequest) (*membershipv1.Member, error) {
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
	memberStatus := strings.TrimSpace(req.GetStatus())
	if err := validateMemberStatus(memberStatus); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	actor, _, err := s.authorize(ctx, organizationID, userID, permission.MembersManage)
	if err != nil {
		return nil, err
	}

	target, err := s.store.GetMember(ctx, organizationID, internalID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "member not found")
		}
		return nil, s.mapStoreError("GetMember", err)
	}
	if err := requireStrictlyBelow(actor.HighestPosition, target.HighestPosition, "member"); err != nil {
		return nil, err
	}

	member, err := s.store.UpdateMemberStatus(ctx, organizationID, internalID, memberStatus)
	if err != nil {
		return nil, s.mapStoreError("UpdateMemberStatus", err)
	}
	s.cache.invalidateOrganization(organizationID)
	return memberToProto(member), nil
}
