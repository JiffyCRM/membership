package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/JiffyCRM/membership/internal/audit"
)

// AuditLogger abstracts the append-only audit sink used after mutations succeed.
type AuditLogger interface {
	// Append records one entry. Output: error when the sink is unavailable;
	// callers treat appends as best-effort and ignore failures.
	Append(ctx context.Context, entry audit.Entry) error
}

// auditAppend fires a best-effort asynchronous audit append in the background.
// It never blocks or fails the already-completed user action.
// Input: request context (detached so cancellation cannot drop the write,
// bounded by a 5s timeout) and the fully-built entry.
func (s *MembershipService) auditAppend(ctx context.Context, entry audit.Entry) {
	if s.audit == nil {
		return
	}
	go func() {
		callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.audit.Append(callCtx, entry); err != nil {
			s.logger.Warn("append audit log failed", "event_type", entry.EventType, "error", err)
		}
	}()
}

// auditCreateOrganization records a newly created organization.
// Input: actor, new organization ID, and the request's is_agentic flag.
func (s *MembershipService) auditCreateOrganization(ctx context.Context, actorID, organizationID uuid.UUID, isAgentic bool) {
	s.auditAppend(ctx, audit.Entry{
		OrganizationID: organizationID,
		ActorID:        actorID,
		EventType:      audit.EventCreateOrganization,
		IsAgentic:      isAgentic,
	})
}

// auditRemoveMember records a member being kicked from an organization.
// Input: actor, org, removed member's user ID, and the request's is_agentic flag.
func (s *MembershipService) auditRemoveMember(ctx context.Context, actorID, organizationID, targetUserID uuid.UUID, isAgentic bool) {
	s.auditAppend(ctx, audit.Entry{
		OrganizationID: organizationID,
		ActorID:        actorID,
		EventType:      audit.EventRemoveMember,
		TargetUserIDs:  []uuid.UUID{targetUserID},
		IsAgentic:      isAgentic,
	})
}

// auditRoleEvent records a single-role mutation.
// Input: actor, org, event type, role ID, and the request's is_agentic flag.
func (s *MembershipService) auditRoleEvent(ctx context.Context, actorID, organizationID uuid.UUID, eventType string, roleID uuid.UUID, isAgentic bool) {
	s.auditAppend(ctx, audit.Entry{
		OrganizationID: organizationID,
		ActorID:        actorID,
		EventType:      eventType,
		RoleIDs:        []uuid.UUID{roleID},
		IsAgentic:      isAgentic,
	})
}

// auditReorderRoles records a role reorder (deliberately subject-free).
// Input: actor, org, and the request's is_agentic flag.
func (s *MembershipService) auditReorderRoles(ctx context.Context, actorID, organizationID uuid.UUID, isAgentic bool) {
	s.auditAppend(ctx, audit.Entry{
		OrganizationID: organizationID,
		ActorID:        actorID,
		EventType:      audit.EventReorderRoles,
		IsAgentic:      isAgentic,
	})
}

// auditRoleAssignment records a role assign/remove for one member.
// Input: actor, org, event type, affected role IDs, target user ID,
// and the request's is_agentic flag.
func (s *MembershipService) auditRoleAssignment(ctx context.Context, actorID, organizationID uuid.UUID, eventType string, roleIDs []uuid.UUID, targetUserID uuid.UUID, isAgentic bool) {
	s.auditAppend(ctx, audit.Entry{
		OrganizationID: organizationID,
		ActorID:        actorID,
		EventType:      eventType,
		RoleIDs:        roleIDs,
		TargetUserIDs:  []uuid.UUID{targetUserID},
		IsAgentic:      isAgentic,
	})
}
