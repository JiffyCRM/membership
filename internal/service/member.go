package service

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	dm "github.com/JiffyCRM/membership/internal/domain"
	dmmember "github.com/JiffyCRM/membership/internal/domain/member"
	perm "github.com/JiffyCRM/membership/internal/permission"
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

	_, _, err = s.authorize(ctx, organizationID, userID, perm.MembersRead)
	if err != nil {
		return nil, err
	}

	statusFilter := strings.TrimSpace(req.GetStatusFilter())
	switch statusFilter {
	case "", "invited", "active", "suspended":
	default:
		return nil, status.Error(codes.InvalidArgument, "status_filter must be invited, active, or suspended")
	}

	members, err := dmmember.ListMembers(ctx, s.store, organizationID, userID, statusFilter)
	if err != nil {
		return nil, s.mapDomainError(err)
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

	_, _, err = s.authorize(ctx, organizationID, userID, perm.MembersRead)
	if err != nil {
		return nil, err
	}

	member, err := dmmember.GetMember(ctx, s.store, organizationID, userID, internalID)
	if err != nil {
		return nil, s.mapDomainError(err)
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

	_, _, err = s.authorize(ctx, organizationID, userID, perm.MembersManage)
	if err != nil {
		return nil, err
	}

	err = dmmember.RemoveMember(ctx, s.store, organizationID, userID, internalID)
	if err != nil {
		if derr, ok := err.(dm.DomainError); ok && derr.Code == codes.NotFound {
			return nil, status.Error(codes.NotFound, "member not found")
		}
		return nil, s.mapDomainError(err)
	}
	dm.PermissionCache.Invalidate(organizationID.String())
	s.auditRemoveMember(ctx, userID, organizationID, internalID, req.GetIsAgentic())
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

	_, _, err = s.authorize(ctx, organizationID, userID, perm.MembersManage)
	if err != nil {
		return nil, err
	}

	member, err := dmmember.UpdateMemberStatus(ctx, s.store, organizationID, userID, internalID, memberStatus)
	if err != nil {
		if derr, ok := err.(dm.DomainError); ok && derr.Code == codes.NotFound {
			return nil, status.Error(codes.NotFound, "member not found")
		}
		return nil, s.mapDomainError(err)
	}
	dm.PermissionCache.Invalidate(organizationID.String())
	return memberToProto(member), nil
}
