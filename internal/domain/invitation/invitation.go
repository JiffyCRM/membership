package invitation

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	dm "github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/store"
)

// CreateInvitation creates an organization invitation
func CreateInvitation(ctx context.Context, s store.Store, input store.CreateInvitationInput) (store.Invitation, error) {
	invitation, err := s.CreateInvitation(ctx, input)
	if err != nil {
		return store.Invitation{}, dm.NewDomainError(err, codes.Internal)
	}
	return invitation, nil
}

// AcceptInvitation accepts an invitation
func AcceptInvitation(ctx context.Context, s store.Store, invitationID, internalID uuid.UUID) (store.Member, error) {
	member, err := s.AcceptInvitation(ctx, invitationID, internalID)
	if err != nil {
		return store.Member{}, dm.NewDomainError(err, codes.Internal)
	}
	return member, nil
}

// ListInvitations returns invitations for an organization
func ListInvitations(ctx context.Context, s store.Store, organizationID uuid.UUID, statusFilter string) ([]store.Invitation, error) {
	invitations, err := s.ListInvitations(ctx, organizationID, statusFilter)
	if err != nil {
		return nil, dm.NewDomainError(err, codes.Internal)
	}
	return invitations, nil
}

// RevokeInvitation revokes an invitation
func RevokeInvitation(ctx context.Context, s store.Store, organizationID, invitationID uuid.UUID) error {
	err := s.RevokeInvitation(ctx, organizationID, invitationID)
	if err != nil {
		return dm.NewDomainError(err, codes.Internal)
	}
	return nil
}
