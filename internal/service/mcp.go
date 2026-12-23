package service

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	mcpv1 "github.com/JiffyCRM/membership/api/mcp/v1"
	dmmcp "github.com/JiffyCRM/membership/internal/domain/mcp"
	"github.com/JiffyCRM/membership/internal/version"
)

// Describe advertises only the membership tools permitted for the authenticated
// caller. Permissions always come from x-user-id metadata; req.UserId can never
// be used to impersonate another user.
func (s *MembershipService) Describe(ctx context.Context, req *mcpv1.MCPDescribeRequest) (*mcpv1.MCPDescribeResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if req.GetUserId() != "" && req.GetUserId() != userID.String() {
		return nil, status.Error(codes.PermissionDenied, "user_id must match the authenticated caller")
	}

	resp, err := dmmcp.MCPDescribe(ctx, s.store, organizationID, userID)
	if err != nil {
		return nil, s.mapStoreError("MCPDescribe", err)
	}

	held, err := s.effectivePermissionSet(ctx, organizationID, userID)
	if err != nil {
		return nil, err
	}

	tools := make([]*mcpv1.ToolDefinition, 0, len(resp.GetTools()))
	for _, tool := range resp.GetTools() {
		if !tool.GetRequiresPermission() {
			tools = append(tools, tool)
			continue
		}
		if _, ok := held["*"]; ok {
			tools = append(tools, tool)
			continue
		}
		if _, ok := held[tool.GetPermissionCode()]; ok {
			tools = append(tools, tool)
		}
	}

	resp.Tools = tools
	resp.ServerVersion = "v" + version.Version
	resp.GeneratedAt = time.Now().UnixMilli()
	return resp, nil
}

var _ mcpv1.MCPServiceServer = (*MembershipService)(nil)
