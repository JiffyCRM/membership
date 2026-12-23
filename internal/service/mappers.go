package service

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/store"
)

func organizationToProto(org store.Organization) *membershipv1.Organization {
	return &membershipv1.Organization{
		OrganizationId: org.ID.String(),
		Name:           org.Name,
		Slug:           org.Slug,
		Status:         org.Status,
		CreatedAt:      timestamppb.New(org.CreatedAt),
		UpdatedAt:      timestamppb.New(org.UpdatedAt),
	}
}

func roleToProto(role store.Role) *membershipv1.Role {
	return &membershipv1.Role{
		RoleId:         role.ID.String(),
		OrganizationId: role.OrganizationID.String(),
		Name:           role.Name,
		Position:       role.Position,
		IsEveryone:     role.IsEveryone,
		IsDefault:      role.IsDefault,
		Color:          role.Color,
		Hoist:          role.Hoist,
		Mentionable:    role.Mentionable,
		Permissions:    role.Permissions,
		CreatedAt:      timestamppb.New(role.CreatedAt),
		UpdatedAt:      timestamppb.New(role.UpdatedAt),
	}
}

func rolesToProto(roles []store.Role) []*membershipv1.Role {
	result := make([]*membershipv1.Role, 0, len(roles))
	for _, role := range roles {
		result = append(result, roleToProto(role))
	}
	return result
}

func memberToProto(member store.Member) *membershipv1.Member {
	return &membershipv1.Member{
		OrganizationId:  member.OrganizationID.String(),
		InternalId:      member.InternalID.String(),
		Status:          member.Status,
		JoinedAt:        timestampOrNil(member.JoinedAt),
		Roles:           rolesToProto(member.Roles),
		HighestPosition: member.HighestPosition,
		CreatedAt:       timestamppb.New(member.CreatedAt),
		UpdatedAt:       timestamppb.New(member.UpdatedAt),
	}
}

func permissionToProto(item store.Permission) *membershipv1.Permission {
	return &membershipv1.Permission{
		PermissionId: item.ID.String(),
		Code:         item.Code,
		Description:  item.Description,
	}
}

func invitationToProto(invitation store.Invitation) *membershipv1.Invitation {
	invitedInternalID := ""
	if invitation.InvitedInternalID != nil {
		invitedInternalID = invitation.InvitedInternalID.String()
	}
	return &membershipv1.Invitation{
		InvitationId:      invitation.ID.String(),
		OrganizationId:    invitation.OrganizationID.String(),
		InvitedInternalId: invitedInternalID,
		Roles:             rolesToProto(invitation.Roles),
		Status:            invitation.Status,
		InvitedBy:         invitation.InvitedBy.String(),
		ExpiresAt:         timestamppb.New(invitation.ExpiresAt),
		CreatedAt:         timestamppb.New(invitation.CreatedAt),
		AcceptedAt:        timestampOrNil(invitation.AcceptedAt),
	}
}

func timestampOrNil(value *time.Time) *timestamppb.Timestamp {
	if value == nil {
		return nil
	}
	return timestamppb.New(*value)
}

// llmKeyToProto maps only non-secret metadata; encrypted_key, org_wrapped_dek,
// and key_hash are intentionally never included in any gRPC response.
func llmKeyToProto(key store.LLMProviderKey) *membershipv1.LLMKey {
	return &membershipv1.LLMKey{
		KeyId:          key.ID.String(),
		OrganizationId: key.OrganizationID.String(),
		CreatedBy:      key.CreatedBy.String(),
		Name:           key.Name,
		Provider:       key.Provider,
		Model:          key.Model,
		Active:         key.Active,
		LastUsedAt:     timestampOrNil(key.LastUsedAt),
		CreatedAt:      timestamppb.New(key.CreatedAt),
		UpdatedAt:      timestamppb.New(key.UpdatedAt),
	}
}

func llmKeyMemberWrapperToProto(wrapper store.LLMKeyMemberWrapper) *membershipv1.LLMKeyMemberWrapper {
	return &membershipv1.LLMKeyMemberWrapper{
		KeyId:         wrapper.KeyID.String(),
		MemberId:      wrapper.MemberID.String(),
		WrappedDek:    wrapper.WrappedDEK,
		KekDerivation: wrapper.KEKDerivation,
		CreatedAt:     timestamppb.New(wrapper.CreatedAt),
		LastUsedAt:    timestampOrNil(wrapper.LastUsedAt),
	}
}
