package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/auth"
	"github.com/JiffyCRM/membership/internal/hash"
	"github.com/JiffyCRM/membership/internal/store"
)

type IdentityResolver interface {
	FindByEmail(ctx context.Context, email string) (uuid.UUID, error)
}

type MembershipService struct {
	membershipv1.UnimplementedMembershipServiceServer

	store      store.Store
	hasher     *hash.Hasher
	identities IdentityResolver
	logger     *slog.Logger
	cache      *permissionCache
}

func New(st store.Store, hasher *hash.Hasher, identities IdentityResolver, logger *slog.Logger) *MembershipService {
	return &MembershipService{
		store:      st,
		hasher:     hasher,
		identities: identities,
		logger:     logger,
		cache:      newPermissionCache(30 * time.Second),
	}
}

func currentUserID(ctx context.Context) (uuid.UUID, error) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return uuid.Nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	return userID, nil
}

// authorize requires an active membership and a specific permission. It
// returns the caller's member record (for hierarchy checks) and the caller's
// effective permission set (for permission-subset checks).
func (s *MembershipService) authorize(ctx context.Context, organizationID, userID uuid.UUID, code string) (store.Member, map[string]struct{}, error) {
	member, err := s.store.GetMember(ctx, organizationID, userID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.Member{}, nil, status.Error(codes.PermissionDenied, "not a member of this organization")
		}
		return store.Member{}, nil, s.mapStoreError("GetMember", err)
	}
	if member.Status != "active" {
		return store.Member{}, nil, status.Error(codes.PermissionDenied, "membership is not active")
	}

	permissions, err := s.effectivePermissionSet(ctx, organizationID, userID)
	if err != nil {
		return store.Member{}, nil, err
	}
	if _, ok := permissions[code]; !ok {
		return store.Member{}, nil, status.Errorf(codes.PermissionDenied, "missing permission %q", code)
	}
	return member, permissions, nil
}

func (s *MembershipService) effectivePermissionSet(ctx context.Context, organizationID, userID uuid.UUID) (map[string]struct{}, error) {
	if cached, ok := s.cache.get(organizationID, userID); ok {
		return cached, nil
	}

	codes, err := s.store.EffectivePermissions(ctx, organizationID, userID)
	if err != nil {
		return nil, s.mapStoreError("EffectivePermissions", err)
	}
	set := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		set[code] = struct{}{}
	}
	s.cache.set(organizationID, userID, set)
	return set, nil
}

func newServiceID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}
