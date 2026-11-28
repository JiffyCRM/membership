package mcp

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/JiffyCRM/membership/internal/store"
)

type fakeStoreMCP struct {
	store.Store

	getMemberFn func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error)
}

func (f *fakeStoreMCP) GetMember(ctx context.Context, organizationID, internalID uuid.UUID) (store.Member, error) {
	if f.getMemberFn != nil {
		return f.getMemberFn(ctx, organizationID, internalID)
	}
	return store.Member{}, store.ErrNotFound
}

func TestMCPDescribe(t *testing.T) {
	ctx := context.Background()

	resp, err := MCPDescribe(ctx, &fakeStoreMCP{}, uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatalf("MCPDescribe() error = %v", err)
	}

	if len(resp.Tools) == 0 {
		t.Fatal("MCPDescribe() returned no tools")
	}
	if resp.ServerVersion == "" {
		t.Error("MCPDescribe() ServerVersion is empty")
	}
}

func TestMCPDescribeContainsAgentTools(t *testing.T) {
	ctx := context.Background()

	resp, err := MCPDescribe(ctx, &fakeStoreMCP{}, uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatalf("MCPDescribe() error = %v", err)
	}

	toolNames := make(map[string]bool)
	for _, tool := range resp.Tools {
		toolNames[tool.Name] = true
	}

	requiredTools := []string{
		"CreateOrganization",
		"GetOrganization",
		"ListMembers",
		"SubmitAgentTask",
		"RegisterLLMProviderKey",
		"ListLLMProviderKeys",
	}

	for _, name := range requiredTools {
		if !toolNames[name] {
			t.Errorf("MCPDescribe() missing tool: %s", name)
		}
	}
}

func TestMCPDescribeToolDefinitionsHaveRequiredFields(t *testing.T) {
	ctx := context.Background()

	resp, err := MCPDescribe(ctx, &fakeStoreMCP{}, uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatalf("MCPDescribe() error = %v", err)
	}

	for _, tool := range resp.Tools {
		if tool.Name == "" {
			t.Error("ToolDefinition Name is empty")
		}
		if tool.Description == "" {
			t.Errorf("ToolDefinition %q Description is empty", tool.Name)
		}
		if tool.Schema == "" {
			t.Errorf("ToolDefinition %q Schema is empty", tool.Name)
		}
	}
}

func TestMCPDescribeOrgValidation(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()

	tests := []struct {
		name       string
		setup      *fakeStoreMCP
		orgID      uuid.UUID
		userID     uuid.UUID
		wantErrMsg string
	}{
		{
			name:   "returns tools without org validation",
			setup:  &fakeStoreMCP{},
		},
		{
			name:   "inactive member returns error",
			setup: &fakeStoreMCP{
				getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
					return store.Member{Status: "suspended"}, nil
				},
			},
			orgID:      orgID,
			userID:     userID,
			wantErrMsg: "membership is not active",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := MCPDescribe(ctx, tt.setup, tt.orgID, tt.userID)
			if tt.wantErrMsg != "" {
				if err == nil {
					t.Fatalf("MCPDescribe() expected error, got nil")
				}
				if err.Error() != tt.wantErrMsg {
					t.Errorf("MCPDescribe() error = %q, want %q", err.Error(), tt.wantErrMsg)
				}
				return
			}
			if err != nil {
				t.Fatalf("MCPDescribe() error = %v", err)
			}
		})
	}
}