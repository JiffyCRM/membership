package service

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/permission"
	"github.com/JiffyCRM/membership/internal/store"
)

const (
	maxEncryptedKeyBytes  = 64 * 1024
	maxKEKDerivationBytes = 16 * 1024
)

var llmProviderPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func normalizeLLMProvider(raw string) (string, error) {
	provider := strings.ToLower(strings.TrimSpace(raw))
	if !llmProviderPattern.MatchString(provider) {
		return "", errors.New("provider must be 1-64 lowercase letters, digits, hyphens, or underscores")
	}
	return provider, nil
}

func normalizeLLMModel(raw string) (string, error) {
	model := strings.TrimSpace(raw)
	if len(model) > 128 || !utf8.ValidString(model) || strings.ContainsAny(model, "\r\n\t") {
		return "", errors.New("model must be at most 128 characters without control characters")
	}
	return model, nil
}

func normalizeKeyHash(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("key_hash is required")
	}
	if len(value) > 256 || strings.ContainsAny(value, "\r\n\t") {
		return "", errors.New("key_hash must be at most 256 characters without control characters")
	}
	return value, nil
}

func validateEncryptedBlob(field string, value []byte, maxBytes int) error {
	if len(value) == 0 {
		return status.Errorf(codes.InvalidArgument, "%s is required", field)
	}
	if len(value) > maxBytes {
		return status.Errorf(codes.InvalidArgument, "%s must be at most %d bytes", field, maxBytes)
	}
	return nil
}

func validateKEKDerivation(value []byte) error {
	if err := validateEncryptedBlob("kek_derivation", value, maxKEKDerivationBytes); err != nil {
		return err
	}
	if !json.Valid(value) {
		return status.Error(codes.InvalidArgument, "kek_derivation must be valid JSON")
	}
	return nil
}

// RegisterLLMProviderKey stores an organization-level, client-side encrypted
// BYOK provider key. The service never receives or stores a plaintext key.
func (s *MembershipService) RegisterLLMProviderKey(ctx context.Context, req *membershipv1.RegisterLLMProviderKeyRequest) (*membershipv1.LLMKey, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if _, _, err := s.authorize(ctx, organizationID, userID, permission.LLMKeysManage); err != nil {
		return nil, err
	}

	name, err := normalizeRequiredName("name", req.GetName(), 100)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	provider, err := normalizeLLMProvider(req.GetProvider())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	model := ""
	if req.Model != nil {
		model, err = normalizeLLMModel(req.GetModel())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
	}
	keyHash, err := normalizeKeyHash(req.GetKeyHash())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := validateEncryptedBlob("encrypted_key", req.GetEncryptedKey(), maxEncryptedKeyBytes); err != nil {
		return nil, err
	}
	if err := validateEncryptedBlob("org_wrapped_dek", req.GetOrgWrappedDek(), maxEncryptedKeyBytes); err != nil {
		return nil, err
	}

	key, err := s.store.CreateLLMKey(ctx, store.CreateLLMKeyInput{
		ID:             newServiceID(),
		OrganizationID: organizationID,
		CreatedBy:      userID,
		Name:           name,
		Provider:       provider,
		Model:          model,
		EncryptedKey:   req.GetEncryptedKey(),
		OrgWrappedDEK:  req.GetOrgWrappedDek(),
		KeyHash:        keyHash,
	})
	if err != nil {
		return nil, s.mapStoreError("CreateLLMKey", err)
	}
	return llmKeyToProto(key), nil
}

// ListLLMProviderKeys returns only metadata for the organization's keys.
func (s *MembershipService) ListLLMProviderKeys(ctx context.Context, req *membershipv1.ListLLMProviderKeysRequest) (*membershipv1.ListLLMProviderKeysResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if _, _, err := s.authorize(ctx, organizationID, userID, permission.LLMKeysRead); err != nil {
		return nil, err
	}

	keys, err := s.store.ListLLMKeys(ctx, organizationID, req.GetIncludeInactive())
	if err != nil {
		return nil, s.mapStoreError("ListLLMKeys", err)
	}
	resp := &membershipv1.ListLLMProviderKeysResponse{
		Keys: make([]*membershipv1.LLMKey, 0, len(keys)),
	}
	for _, key := range keys {
		resp.Keys = append(resp.Keys, llmKeyToProto(key))
	}
	return resp, nil
}

// DeleteLLMProviderKey removes a key and cascades its member wrappers.
func (s *MembershipService) DeleteLLMProviderKey(ctx context.Context, req *membershipv1.DeleteLLMProviderKeyRequest) (*emptypb.Empty, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	keyID, err := parseUUIDField("key_id", req.GetKeyId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if _, _, err := s.authorize(ctx, organizationID, userID, permission.LLMKeysManage); err != nil {
		return nil, err
	}

	if err := s.store.DeleteLLMKey(ctx, keyID, organizationID); err != nil {
		return nil, s.mapStoreError("DeleteLLMKey", err)
	}
	return &emptypb.Empty{}, nil
}

// GetMemberLLMKeyWrapper returns the caller's own wrapped DEK for an active key.
func (s *MembershipService) GetMemberLLMKeyWrapper(ctx context.Context, req *membershipv1.GetMemberLLMKeyWrapperRequest) (*membershipv1.LLMKeyMemberWrapper, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, keyID, err := parseLLMKeyScope(req.GetOrganizationId(), req.GetKeyId())
	if err != nil {
		return nil, err
	}
	if _, _, err := s.authorize(ctx, organizationID, userID, permission.AgentsExecute); err != nil {
		return nil, err
	}
	if err := s.requireActiveLLMKey(ctx, keyID, organizationID); err != nil {
		return nil, err
	}

	wrapper, err := s.store.GetMemberWrapper(ctx, keyID, userID)
	if err != nil {
		return nil, s.mapStoreError("GetMemberWrapper", err)
	}
	return llmKeyMemberWrapperToProto(wrapper), nil
}

// CreateMemberLLMKeyWrapper lazily creates the caller's own wrapped DEK for an
// active key. A member can never create or overwrite another member's wrapper.
func (s *MembershipService) CreateMemberLLMKeyWrapper(ctx context.Context, req *membershipv1.CreateMemberLLMKeyWrapperRequest) (*membershipv1.LLMKeyMemberWrapper, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, keyID, err := parseLLMKeyScope(req.GetOrganizationId(), req.GetKeyId())
	if err != nil {
		return nil, err
	}
	if _, _, err := s.authorize(ctx, organizationID, userID, permission.AgentsExecute); err != nil {
		return nil, err
	}
	if err := s.requireActiveLLMKey(ctx, keyID, organizationID); err != nil {
		return nil, err
	}
	if err := validateEncryptedBlob("wrapped_dek", req.GetWrappedDek(), maxEncryptedKeyBytes); err != nil {
		return nil, err
	}
	if err := validateKEKDerivation(req.GetKekDerivation()); err != nil {
		return nil, err
	}

	wrapper, err := s.store.CreateMemberWrapper(ctx, keyID, userID, req.GetWrappedDek(), req.GetKekDerivation())
	if err != nil {
		return nil, s.mapStoreError("CreateMemberWrapper", err)
	}
	return llmKeyMemberWrapperToProto(wrapper), nil
}

func parseLLMKeyScope(rawOrgID, rawKeyID string) (uuid.UUID, uuid.UUID, error) {
	organizationID, err := parseUUIDField("organization_id", rawOrgID)
	if err != nil {
		return uuid.Nil, uuid.Nil, status.Error(codes.InvalidArgument, err.Error())
	}
	keyID, err := parseUUIDField("key_id", rawKeyID)
	if err != nil {
		return uuid.Nil, uuid.Nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return organizationID, keyID, nil
}

func (s *MembershipService) requireActiveLLMKey(ctx context.Context, keyID, organizationID uuid.UUID) error {
	key, err := s.store.GetLLMKey(ctx, keyID, organizationID)
	if err != nil {
		return s.mapStoreError("GetLLMKey", err)
	}
	if !key.Active {
		return status.Error(codes.FailedPrecondition, "LLM provider key is inactive")
	}
	return nil
}
