package service

import (
	"context"
	"crypto/hmac"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/hash"
	"github.com/JiffyCRM/membership/internal/identitylink"
	"github.com/JiffyCRM/membership/internal/permission"
	dm "github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/store"
)

const (
	defaultInvitationHours int32 = 168
	maxInvitationHours     int32 = 720
)

func (s *MembershipService) CreateInvitation(ctx context.Context, req *membershipv1.CreateInvitationRequest) (*membershipv1.CreateInvitationResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	actor, actorPermissions, err := s.authorize(ctx, organizationID, userID, permission.InvitationsManage)
	if err != nil {
		return nil, err
	}

	email := strings.TrimSpace(req.GetEmail())
	if err := hash.Validate(email); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	roleIDs, err := normalizeRoleIDs(req.GetRoleIds())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if len(roleIDs) > 0 {
		roles, err := s.store.GetRolesByIDs(ctx, organizationID, roleIDs)
		if err != nil {
			return nil, s.mapStoreError("GetRolesByIDs", err)
		}
		if len(roles) != len(roleIDs) {
			return nil, status.Error(codes.NotFound, "one or more roles were not found")
		}
		for _, role := range roles {
			if err := requireRoleBelowActor(role, actor.HighestPosition); err != nil {
				return nil, err
			}
			if err := requirePermissionSubset(role.Permissions, actorPermissions); err != nil {
				return nil, err
			}
		}
	}

	expiresInHours := req.GetExpiresInHours()
	if expiresInHours == 0 {
		expiresInHours = defaultInvitationHours
	}
	if expiresInHours < 1 || expiresInHours > maxInvitationHours {
		return nil, status.Errorf(codes.InvalidArgument, "expires_in_hours must be between 1 and %d", maxInvitationHours)
	}

	var invitedInternalID *uuid.UUID
	existingID, err := s.identities.FindByEmail(ctx, email)
	switch {
	case err == nil:
		invitedInternalID = &existingID
		if _, err := s.store.GetMember(ctx, organizationID, existingID); err == nil {
			return nil, status.Error(codes.AlreadyExists, "user is already a member")
		} else if !errors.Is(err, store.ErrNotFound) {
			return nil, s.mapStoreError("GetMember", err)
		}
	case errors.Is(err, identitylink.ErrNotFound):
		invitedInternalID = nil
	default:
		return nil, s.mapIdentityError("FindByEmail", err)
	}

	token, tokenHash, err := hash.NewToken()
	if err != nil {
		s.logger.Error("generate invitation token", "error", err)
		return nil, status.Error(codes.Internal, "internal error")
	}

	invitation, err := s.store.CreateInvitation(ctx, store.CreateInvitationInput{
		ID:                newServiceID(),
		OrganizationID:    organizationID,
		EmailHash:         s.hasher.Hash(email),
		InvitedInternalID: invitedInternalID,
		InvitedBy:         userID,
		TokenHash:         tokenHash,
		ExpiresAt:         time.Now().Add(time.Duration(expiresInHours) * time.Hour),
		RoleIDs:           roleIDs,
	})
	if err != nil {
		return nil, s.mapStoreError("CreateInvitation", err)
	}

	return &membershipv1.CreateInvitationResponse{
		Invitation: invitationToProto(invitation),
		Token:      token,
	}, nil
}

func (s *MembershipService) AcceptInvitation(ctx context.Context, req *membershipv1.AcceptInvitationRequest) (*membershipv1.Member, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}

	token := strings.TrimSpace(req.GetToken())
	if err := hash.ValidateToken(token); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invitation token is invalid")
	}

	invitation, err := s.store.GetInvitationByTokenHash(ctx, hash.HashToken(token))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "invitation not found")
		}
		return nil, s.mapStoreError("GetInvitationByTokenHash", err)
	}

	if invitation.Status != "pending" {
		return nil, status.Error(codes.FailedPrecondition, "invitation is no longer pending")
	}
	if !invitation.ExpiresAt.After(time.Now()) {
		return nil, status.Error(codes.FailedPrecondition, "invitation has expired")
	}

	if invitation.InvitedInternalID != nil {
		if *invitation.InvitedInternalID != userID {
			return nil, status.Error(codes.PermissionDenied, "invitation belongs to a different user")
		}
	} else {
		email := strings.TrimSpace(req.GetEmail())
		if err := hash.Validate(email); err != nil {
			return nil, status.Error(codes.InvalidArgument, "email is required to accept this invitation")
		}
		if !hmac.Equal(invitation.EmailHash, s.hasher.Hash(email)) {
			return nil, status.Error(codes.PermissionDenied, "invitation email does not match")
		}

		identityID, err := s.identities.FindByEmail(ctx, email)
		if err != nil {
			if errors.Is(err, identitylink.ErrNotFound) {
				return nil, status.Error(codes.FailedPrecondition, "email is not registered")
			}
			return nil, s.mapIdentityError("FindByEmail", err)
		}
		if identityID != userID {
			return nil, status.Error(codes.PermissionDenied, "email belongs to a different user")
		}
	}

	member, err := s.store.AcceptInvitation(ctx, invitation.ID, userID)
	if err != nil {
		return nil, s.mapStoreError("AcceptInvitation", err)
	}
	dm.PermissionCache.Invalidate(invitation.OrganizationID.String())
	return memberToProto(member), nil
}

func (s *MembershipService) ListInvitations(ctx context.Context, req *membershipv1.ListInvitationsRequest) (*membershipv1.ListInvitationsResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if _, _, err := s.authorize(ctx, organizationID, userID, permission.InvitationsRead); err != nil {
		return nil, err
	}

	statusFilter := strings.TrimSpace(req.GetStatusFilter())
	if err := validateInvitationStatusFilter(statusFilter); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	invitations, err := s.store.ListInvitations(ctx, organizationID, statusFilter)
	if err != nil {
		return nil, s.mapStoreError("ListInvitations", err)
	}

	resp := &membershipv1.ListInvitationsResponse{
		Invitations: make([]*membershipv1.Invitation, 0, len(invitations)),
	}
	for _, invitation := range invitations {
		resp.Invitations = append(resp.Invitations, invitationToProto(invitation))
	}
	return resp, nil
}

func (s *MembershipService) RevokeInvitation(ctx context.Context, req *membershipv1.RevokeInvitationRequest) (*emptypb.Empty, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	invitationID, err := parseUUIDField("invitation_id", req.GetInvitationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if _, _, err := s.authorize(ctx, organizationID, userID, permission.InvitationsManage); err != nil {
		return nil, err
	}

	if err := s.store.RevokeInvitation(ctx, organizationID, invitationID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "invitation not found")
		}
		return nil, s.mapStoreError("RevokeInvitation", err)
	}
	return &emptypb.Empty{}, nil
}
