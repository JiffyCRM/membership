package member

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	dm "github.com/JiffyCRM/membership/internal/domain"
	dmpermission "github.com/JiffyCRM/membership/internal/domain/permission"
	perm "github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

// ListMembers returns members for an organization
func ListMembers(ctx context.Context, s store.Store, organizationID, actorID uuid.UUID, statusFilter string) ([]store.Member, error) {
	actor, err := s.GetMember(ctx, organizationID, actorID)
	if err != nil {
		return nil, dm.NewDomainError(dm.ErrNotMember, codes.PermissionDenied)
	}
	if actor.Status != "active" {
		return nil, dm.NewDomainError(dm.ErrNotActive, codes.PermissionDenied)
	}

	_, err = dmpermission.CheckPermission(ctx, s, organizationID, actorID, perm.MembersRead)
	if err != nil {
		return nil, err
	}

	members, err := s.ListMembers(ctx, organizationID, statusFilter)
	if err != nil {
		return nil, dm.NewDomainError(err, codes.Internal)
	}
	return members, nil
}

// GetMember returns a member if the actor has read permission
func GetMember(ctx context.Context, s store.Store, organizationID, actorID, targetID uuid.UUID) (store.Member, error) {
	actor, err := s.GetMember(ctx, organizationID, actorID)
	if err != nil {
		return store.Member{}, dm.NewDomainError(dm.ErrNotMember, codes.PermissionDenied)
	}
	if actor.Status != "active" {
		return store.Member{}, dm.NewDomainError(dm.ErrNotActive, codes.PermissionDenied)
	}

	_, err = dmpermission.CheckPermission(ctx, s, organizationID, actorID, perm.MembersRead)
	if err != nil {
		return store.Member{}, err
	}

	target, err := s.GetMember(ctx, organizationID, targetID)
	if err != nil {
		return store.Member{}, dm.NewDomainError(err, codes.Internal)
	}
	return target, nil
}

// RemoveMember removes a member if the actor has manage permission and is above target
func RemoveMember(ctx context.Context, s store.Store, organizationID, actorID, targetID uuid.UUID) error {
	actor, err := s.GetMember(ctx, organizationID, actorID)
	if err != nil {
		return dm.NewDomainError(dm.ErrNotMember, codes.PermissionDenied)
	}
	if actor.Status != "active" {
		return dm.NewDomainError(dm.ErrNotActive, codes.PermissionDenied)
	}

	_, err = dmpermission.CheckPermission(ctx, s, organizationID, actorID, perm.MembersManage)
	if err != nil {
		return err
	}

	target, err := s.GetMember(ctx, organizationID, targetID)
	if err != nil {
		return dm.NewDomainError(err, codes.Internal)
	}
	if target.HighestPosition >= actor.HighestPosition {
		return dm.NewDomainError(dm.ErrPermissionDenied, codes.PermissionDenied)
	}

	if err := s.RemoveMember(ctx, organizationID, targetID); err != nil {
		return dm.NewDomainError(err, codes.Internal)
	}
	return nil
}

// UpdateMemberStatus updates a member's status
func UpdateMemberStatus(ctx context.Context, s store.Store, organizationID, actorID, targetID uuid.UUID, status string) (store.Member, error) {
	actor, err := s.GetMember(ctx, organizationID, actorID)
	if err != nil {
		return store.Member{}, dm.NewDomainError(dm.ErrNotMember, codes.PermissionDenied)
	}
	if actor.Status != "active" {
		return store.Member{}, dm.NewDomainError(dm.ErrNotActive, codes.PermissionDenied)
	}

	_, err = dmpermission.CheckPermission(ctx, s, organizationID, actorID, perm.MembersManage)
	if err != nil {
		return store.Member{}, err
	}

	target, err := s.GetMember(ctx, organizationID, targetID)
	if err != nil {
		return store.Member{}, dm.NewDomainError(err, codes.Internal)
	}
	if target.HighestPosition >= actor.HighestPosition {
		return store.Member{}, dm.NewDomainError(dm.ErrPermissionDenied, codes.PermissionDenied)
	}

	if err := validateMemberStatus(status); err != nil {
		return store.Member{}, dm.NewDomainError(err, codes.InvalidArgument)
	}

	member, err := s.UpdateMemberStatus(ctx, organizationID, targetID, status)
	if err != nil {
		return store.Member{}, dm.NewDomainError(err, codes.Internal)
	}
	return member, nil
}

// Helper functions

func validateMemberStatus(status string) error {
	switch status {
	case "active", "suspended":
		return nil
	default:
		return dm.ErrInvalidArgument
	}
}
