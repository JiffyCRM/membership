package mcp

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	dm "github.com/JiffyCRM/membership/internal/domain"
	mcpv1 "github.com/JiffyCRM/membership/api/mcp/v1"
	"github.com/JiffyCRM/membership/internal/store"
)

// MCPDescribe returns tool definitions for the membership service
func MCPDescribe(ctx context.Context, s store.Store, organizationID, userID uuid.UUID) (*mcpv1.MCPDescribeResponse, error) {
	// Validate organization membership if orgID provided
	if organizationID != uuid.Nil {
		member, err := s.GetMember(ctx, organizationID, userID)
		if err != nil {
			return nil, err
		}
		if member.Status != "active" {
			return nil, dm.NewDomainError(dm.ErrNotActive, codes.PermissionDenied)
		}
	}

	tools := []*mcpv1.ToolDefinition{
		{
			Name:                 "CreateOrganization",
			Description:          "Create a new organization.",
			Schema:               `{"type":"object","properties":{"name":{"type":"string"},"slug":{"type":"string"}},"required":["name"]}`,
			RequiresPermission:   true,
			PermissionCode:       "org.organization.update",
		},
		{
			Name:                 "GetOrganization",
			Description:          "Get organization details by ID.",
			Schema:               `{"type":"object","properties":{"organization_id":{"type":"string"}},"required":["organization_id"]}`,
			RequiresPermission:   true,
			PermissionCode:       "org.organization.read",
		},
		{
			Name:                 "ListMembers",
			Description:          "List organization members.",
			Schema:               `{"type":"object","properties":{"organization_id":{"type":"string"}},"required":["organization_id"]}`,
			RequiresPermission:   true,
			PermissionCode:       "org.members.read",
		},
		{
			Name:                 "SubmitAgentTask",
			Description:          "Submit an agent task.",
			Schema:               `{"type":"object","properties":{"organization_id":{"type":"string"},"task":{"type":"string"}},"required":["organization_id","task"]}`,
			RequiresPermission:   true,
			PermissionCode:       "org.agents.execute",
		},
		{
			Name:                 "RegisterLLMProviderKey",
			Description:          "Register an LLM provider key.",
			Schema:               `{"type":"object","properties":{"organization_id":{"type":"string"},"name":{"type":"string"},"provider":{"type":"string"}},"required":["organization_id","name","provider"]}`,
			RequiresPermission:   true,
			PermissionCode:       "org.llm_keys.manage",
		},
		{
			Name:                 "ListLLMProviderKeys",
			Description:          "List organization LLM provider keys.",
			Schema:               `{"type":"object","properties":{"organization_id":{"type":"string"}},"required":["organization_id"]}`,
			RequiresPermission:   true,
			PermissionCode:       "org.llm_keys.read",
		},
	}

	return &mcpv1.MCPDescribeResponse{
		Tools:         tools,
		ServerVersion: "0.1.0",
		GeneratedAt:   timestamppb.Now().Seconds,
	}, nil
}