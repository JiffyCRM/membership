package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	EveryonePosition int32 = 0
	OwnerPosition    int32 = 1000000
)

var (
	ErrNotFound             = errors.New("not found")
	ErrAlreadyExists        = errors.New("already exists")
	ErrAlreadyMember        = errors.New("user is already a member")
	ErrInvitationExists     = errors.New("pending invitation already exists")
	ErrInvitationNotPending = errors.New("invitation is not pending")
	ErrInvitationExpired    = errors.New("invitation has expired")
	ErrNoRolePosition       = errors.New("no free role position below the caller's highest role")
	ErrUnknownPermission    = errors.New("unknown permission code")
	ErrConflict             = errors.New("concurrent modification conflict")
)

type Organization struct {
	ID        uuid.UUID
	Name      string
	Slug      string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Member struct {
	OrganizationID  uuid.UUID
	InternalID      uuid.UUID
	Status          string
	JoinedAt        *time.Time
	InvitedBy       *uuid.UUID
	Roles           []Role
	HighestPosition int32
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type Role struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Name           string
	Position       int32
	IsEveryone     bool
	IsDefault      bool
	Color          string
	Hoist          bool
	Mentionable    bool
	Permissions    []string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type Permission struct {
	ID          uuid.UUID
	Code        string
	Description string
}

type Invitation struct {
	ID                uuid.UUID
	OrganizationID    uuid.UUID
	EmailHash         []byte
	InvitedInternalID *uuid.UUID
	InvitedBy         uuid.UUID
	Status            string
	ExpiresAt         time.Time
	AcceptedAt        *time.Time
	CreatedAt         time.Time
	Roles             []Role
}

type LLMProviderKey struct {
	ID              uuid.UUID
	OrganizationID  uuid.UUID
	CreatedBy       uuid.UUID
	Name            string
	Provider        string
	Model           string
	EncryptedKey    []byte
	OrgWrappedDEK   []byte
	KeyHash         string
	Active          bool
	LastUsedAt      *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type LLMKeyMemberWrapper struct {
	KeyID           uuid.UUID
	MemberID        uuid.UUID
	WrappedDEK      []byte
	KEKDerivation   []byte
	CreatedAt       time.Time
	LastUsedAt      *time.Time
}

type CreateLLMKeyInput struct {
	ID              uuid.UUID
	OrganizationID  uuid.UUID
	CreatedBy       uuid.UUID
	Name            string
	Provider        string
	Model           string
	EncryptedKey    []byte
	OrgWrappedDEK   []byte
	KeyHash         string
}

type CreateOrganizationInput struct {
	ID        uuid.UUID
	Name      string
	Slug      string
	CreatorID uuid.UUID
}

type UpdateOrganizationInput struct {
	Name   *string
	Slug   *string
	Status *string
}

type CreateRoleInput struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Name           string
	Position       *int32
	ActorPosition  int32
	Color          string
	Hoist          bool
	Mentionable    bool
	Permissions    []string
}

type UpdateRoleInput struct {
	OrganizationID     uuid.UUID
	RoleID             uuid.UUID
	Name               *string
	Color              *string
	Hoist              *bool
	Mentionable        *bool
	Permissions        []string
	ReplacePermissions bool
}

type CreateInvitationInput struct {
	ID                uuid.UUID
	OrganizationID    uuid.UUID
	EmailHash         []byte
	InvitedInternalID *uuid.UUID
	InvitedBy         uuid.UUID
	TokenHash         []byte
	ExpiresAt         time.Time
	RoleIDs           []uuid.UUID
}

type Store interface {
	Ping(ctx context.Context) error

	CreateOrganization(ctx context.Context, input CreateOrganizationInput) (Organization, error)
	GetOrganization(ctx context.Context, organizationID uuid.UUID) (Organization, error)
	UpdateOrganization(ctx context.Context, organizationID uuid.UUID, input UpdateOrganizationInput) (Organization, error)
	ListOrganizationsForUser(ctx context.Context, internalID uuid.UUID) ([]Organization, error)

	ListMembers(ctx context.Context, organizationID uuid.UUID, statusFilter string) ([]Member, error)
	GetMember(ctx context.Context, organizationID, internalID uuid.UUID) (Member, error)
	UpdateMemberStatus(ctx context.Context, organizationID, internalID uuid.UUID, status string) (Member, error)
	RemoveMember(ctx context.Context, organizationID, internalID uuid.UUID) error
	IsActiveMember(ctx context.Context, organizationID, internalID uuid.UUID) (bool, error)

	ListRoles(ctx context.Context, organizationID uuid.UUID) ([]Role, error)
	GetRole(ctx context.Context, organizationID, roleID uuid.UUID) (Role, error)
	GetRolesByIDs(ctx context.Context, organizationID uuid.UUID, roleIDs []uuid.UUID) ([]Role, error)
	CreateRole(ctx context.Context, input CreateRoleInput) (Role, error)
	UpdateRole(ctx context.Context, input UpdateRoleInput) (Role, error)
	DeleteRole(ctx context.Context, organizationID, roleID uuid.UUID) error
	ReorderRoles(ctx context.Context, organizationID uuid.UUID, roleIDs []uuid.UUID, actorPosition int32) ([]Role, error)

	AssignRoles(ctx context.Context, organizationID, internalID uuid.UUID, roleIDs []uuid.UUID, assignedBy uuid.UUID) (Member, error)
	RemoveRoles(ctx context.Context, organizationID, internalID uuid.UUID, roleIDs []uuid.UUID) (Member, error)

	ListPermissions(ctx context.Context) ([]Permission, error)
	ListPermissionCodes(ctx context.Context) ([]string, error)
	EffectivePermissions(ctx context.Context, organizationID, internalID uuid.UUID) ([]string, error)

	CreateInvitation(ctx context.Context, input CreateInvitationInput) (Invitation, error)
	GetInvitationByTokenHash(ctx context.Context, tokenHash []byte) (Invitation, error)
	AcceptInvitation(ctx context.Context, invitationID, internalID uuid.UUID) (Member, error)
	ListInvitations(ctx context.Context, organizationID uuid.UUID, statusFilter string) ([]Invitation, error)
	RevokeInvitation(ctx context.Context, organizationID, invitationID uuid.UUID) error

	CreateLLMKey(ctx context.Context, input CreateLLMKeyInput) (LLMProviderKey, error)
	GetLLMKey(ctx context.Context, keyID, organizationID uuid.UUID) (LLMProviderKey, error)
	ListLLMKeys(ctx context.Context, organizationID uuid.UUID, includeInactive bool) ([]LLMProviderKey, error)
	DeleteLLMKey(ctx context.Context, keyID, organizationID uuid.UUID) error
	UpdateLLMKeyLastUsed(ctx context.Context, keyID uuid.UUID) error

	GetMemberWrapper(ctx context.Context, keyID, memberID uuid.UUID) (LLMKeyMemberWrapper, error)
	CreateMemberWrapper(ctx context.Context, keyID, memberID uuid.UUID, wrappedDEK, kekDerivation []byte) (LLMKeyMemberWrapper, error)
	UpdateMemberWrapperLastUsed(ctx context.Context, keyID, memberID uuid.UUID) error
}
