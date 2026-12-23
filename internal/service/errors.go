package service

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/JiffyCRM/membership/internal/identitylink"
	"github.com/JiffyCRM/membership/internal/store"
)

func (s *MembershipService) mapStoreError(method string, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, store.ErrAlreadyExists):
		return status.Error(codes.AlreadyExists, "already exists")
	case errors.Is(err, store.ErrAlreadyMember):
		return status.Error(codes.AlreadyExists, "user is already a member")
	case errors.Is(err, store.ErrInvitationExists):
		return status.Error(codes.AlreadyExists, "a pending invitation already exists for this email")
	case errors.Is(err, store.ErrInvitationNotPending):
		return status.Error(codes.FailedPrecondition, "invitation is no longer pending")
	case errors.Is(err, store.ErrInvitationExpired):
		return status.Error(codes.FailedPrecondition, "invitation has expired")
	case errors.Is(err, store.ErrNoRolePosition):
		return status.Error(codes.FailedPrecondition, "no free role position below your highest role")
	case errors.Is(err, store.ErrUnknownPermission):
		return status.Error(codes.InvalidArgument, "unknown permission code")
	case errors.Is(err, store.ErrLLMKeyNotFound), errors.Is(err, store.ErrMemberWrapperNotFound):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, store.ErrConflict):
		return status.Error(codes.Aborted, "concurrent modification conflict, retry the request")
	default:
		s.logger.Error("membership store error", "method", method, "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}

func (s *MembershipService) mapIdentityError(method string, err error) error {
	if errors.Is(err, identitylink.ErrNotFound) {
		return status.Error(codes.NotFound, "identity not found")
	}
	if status.Code(err) == codes.Unavailable {
		return status.Error(codes.Unavailable, "identity service is unavailable")
	}
	s.logger.Error("identity-link error", "method", method, "error", err)
	return status.Error(codes.Internal, "internal error")
}
