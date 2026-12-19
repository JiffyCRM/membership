package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
	"github.com/JiffyCRM/membership/internal/audit"
	"github.com/JiffyCRM/membership/internal/store"
)

// fakeAudit is a thread-safe stub AuditLogger capturing appended entries.
type fakeAudit struct {
	mu       sync.Mutex
	entries  []audit.Entry
	attempts int
	err      error
}

// Append records the entry or returns the programmed error.
func (f *fakeAudit) Append(_ context.Context, entry audit.Entry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	if f.err != nil {
		return f.err
	}
	f.entries = append(f.entries, entry)
	return nil
}

// snapshot returns captured entries and the attempt count.
func (f *fakeAudit) snapshot() ([]audit.Entry, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]audit.Entry, len(f.entries))
	copy(out, f.entries)
	return out, f.attempts
}

// waitForEntries polls until want entries were appended or the deadline hits.
func waitForEntries(t *testing.T, fake *fakeAudit, want int) []audit.Entry {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		entries, _ := fake.snapshot()
		if len(entries) >= want {
			return entries
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d audit entries, got %d", want, len(entries))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func newAuditTestService(t *testing.T, fake *fakeStore, auditFake *fakeAudit) *MembershipService {
	return New(fake, testHasher(t), &fakeIdentities{}, auditFake, testLogger())
}

// activeMemberFn returns a getMemberFn serving the actor (highest position
// 10) and a lower-ranked target (position 5), keyed by user ID.
func activeMemberFn(actorID, targetID uuid.UUID) func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
	return func(_ context.Context, _ uuid.UUID, internalID uuid.UUID) (store.Member, error) {
		member := store.Member{Status: "active", HighestPosition: 10}
		if internalID == targetID {
			member.HighestPosition = 5
		}
		return member, nil
	}
}

func TestAuditCreateOrganizationAgentic(t *testing.T) {
	// The agent service sets is_agentic on the RPC request; the UI omits it.
	fake := &fakeStore{
		createOrganizationFn: func(_ context.Context, input store.CreateOrganizationInput) (store.Organization, error) {
			return store.Organization{ID: input.ID, Slug: input.Slug, Status: "active"}, nil
		},
	}
	auditFake := &fakeAudit{}
	svc := newAuditTestService(t, fake, auditFake)

	if _, err := svc.CreateOrganization(contextForUser(t, uuid.New()), &membershipv1.CreateOrganizationRequest{Slug: "acme", IsAgentic: true}); err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	entries := waitForEntries(t, auditFake, 1)
	if !entries[0].IsAgentic {
		t.Fatal("is_agentic = false, want true for agent-originated call")
	}
}

func TestAuditCreateOrganization(t *testing.T) {
	userID := uuid.New()
	fake := &fakeStore{
		createOrganizationFn: func(_ context.Context, input store.CreateOrganizationInput) (store.Organization, error) {
			return store.Organization{ID: input.ID, Name: input.Name, Slug: input.Slug, Status: "active"}, nil
		},
	}
	auditFake := &fakeAudit{}
	svc := newAuditTestService(t, fake, auditFake)

	resp, err := svc.CreateOrganization(contextForUser(t, userID), &membershipv1.CreateOrganizationRequest{Slug: "acme"})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	entries := waitForEntries(t, auditFake, 1)
	entry := entries[0]
	if entry.EventType != audit.EventCreateOrganization || entry.ActorID != userID {
		t.Fatalf("entry = %+v", entry)
	}
	if entry.OrganizationID.String() != resp.GetOrganizationId() {
		t.Fatalf("entry org = %s, want created org %s", entry.OrganizationID, resp.GetOrganizationId())
	}
	if len(entry.EntityIDs)+len(entry.RecordIDs)+len(entry.FieldIDs)+len(entry.RoleIDs)+len(entry.TargetUserIDs) != 0 {
		t.Fatalf("entry = %+v, want no subjects", entry)
	}
	if entry.IsAgentic {
		t.Fatal("is_agentic = true, want false until agent propagation")
	}
}

func TestAuditCreateOrganizationSkippedOnStoreError(t *testing.T) {
	fake := &fakeStore{
		createOrganizationFn: func(context.Context, store.CreateOrganizationInput) (store.Organization, error) {
			return store.Organization{}, store.ErrAlreadyExists
		},
	}
	auditFake := &fakeAudit{}
	svc := newAuditTestService(t, fake, auditFake)

	if _, err := svc.CreateOrganization(contextForUser(t, uuid.New()), &membershipv1.CreateOrganizationRequest{Slug: "acme"}); err == nil {
		t.Fatal("expected AlreadyExists error")
	}
	if entries, attempts := auditFake.snapshot(); len(entries) != 0 || attempts != 0 {
		t.Fatalf("audit entries=%d attempts=%d, want none on store error", len(entries), attempts)
	}
}

func TestAuditCreateRole(t *testing.T) {
	orgID, userID := uuid.New(), uuid.New()
	fake := &fakeStore{
		getMemberFn: func(_ context.Context, _ uuid.UUID, _ uuid.UUID) (store.Member, error) {
			return store.Member{Status: "active", HighestPosition: 0}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"*"}, nil
		},
		createRoleFn: func(_ context.Context, input store.CreateRoleInput) (store.Role, error) {
			return store.Role{ID: input.ID, OrganizationID: orgID, Name: input.Name}, nil
		},
	}
	auditFake := &fakeAudit{}
	svc := newAuditTestService(t, fake, auditFake)

	resp, err := svc.CreateRole(contextForUser(t, userID), &membershipv1.CreateRoleRequest{
		OrganizationId: orgID.String(),
		Name:           "Ops",
	})
	if err != nil {
		t.Fatalf("CreateRole() error = %v", err)
	}
	entries := waitForEntries(t, auditFake, 1)
	if entries[0].EventType != audit.EventCreateRole || len(entries[0].RoleIDs) != 1 || entries[0].RoleIDs[0].String() != resp.GetRoleId() {
		t.Fatalf("entry = %+v, resp role = %s", entries[0], resp.GetRoleId())
	}
}

func TestAuditAssignAndRemoveRoles(t *testing.T) {
	orgID, userID, targetID := uuid.New(), uuid.New(), uuid.New()
	roleA, roleB := uuid.New(), uuid.New()

	fake := &fakeStore{
		getMemberFn: activeMemberFn(userID, targetID),
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"*", "org.roles.assign"}, nil
		},
		getRolesFn: func(_ context.Context, _ uuid.UUID, roleIDs []uuid.UUID) ([]store.Role, error) {
			roles := make([]store.Role, 0, len(roleIDs))
			for _, id := range roleIDs {
				roles = append(roles, store.Role{ID: id, OrganizationID: orgID})
			}
			return roles, nil
		},
		assignRolesFn: func(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ []uuid.UUID, _ uuid.UUID) (store.Member, error) {
			return store.Member{OrganizationID: orgID, InternalID: targetID, Status: "active"}, nil
		},
		removeRolesFn: func(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ []uuid.UUID) (store.Member, error) {
			return store.Member{OrganizationID: orgID, InternalID: targetID, Status: "active"}, nil
		},
	}
	auditFake := &fakeAudit{}
	svc := newAuditTestService(t, fake, auditFake)
	ctx := contextForUser(t, userID)
	req := &membershipv1.AssignRolesRequest{
		OrganizationId: orgID.String(),
		InternalId:     targetID.String(),
		RoleIds:        []string{roleA.String(), roleB.String()},
	}

	if _, err := svc.AssignRoles(ctx, req); err != nil {
		t.Fatalf("AssignRoles() error = %v", err)
	}
	entries := waitForEntries(t, auditFake, 1)
	if entries[0].EventType != audit.EventAssignRoles {
		t.Fatalf("event_type = %q, want %q", entries[0].EventType, audit.EventAssignRoles)
	}
	if len(entries[0].RoleIDs) != 2 || len(entries[0].TargetUserIDs) != 1 || entries[0].TargetUserIDs[0] != targetID {
		t.Fatalf("entry = %+v, want both roles + target %s in one entry", entries[0], targetID)
	}

	if _, err := svc.RemoveRoles(ctx, &membershipv1.RemoveRolesRequest{
		OrganizationId: orgID.String(),
		InternalId:     targetID.String(),
		RoleIds:        []string{roleA.String()},
	}); err != nil {
		t.Fatalf("RemoveRoles() error = %v", err)
	}
	entries = waitForEntries(t, auditFake, 2)
	if entries[1].EventType != audit.EventRemoveRoles || len(entries[1].RoleIDs) != 1 {
		t.Fatalf("second entry = %+v, want remove-roles with one role", entries[1])
	}
}

func TestAuditReorderRolesSubjectFree(t *testing.T) {
	orgID, userID, roleID := uuid.New(), uuid.New(), uuid.New()
	role := store.Role{ID: roleID, OrganizationID: orgID, Position: 5}

	fake := &fakeStore{
		getMemberFn: func(_ context.Context, _ uuid.UUID, _ uuid.UUID) (store.Member, error) {
			return store.Member{Status: "active", HighestPosition: 0}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.roles.manage"}, nil
		},
		listRolesFn: func(_ context.Context, _ uuid.UUID) ([]store.Role, error) {
			return []store.Role{role}, nil
		},
		reorderRolesFn: func(_ context.Context, _ uuid.UUID, _ []uuid.UUID, _ int32) ([]store.Role, error) {
			return []store.Role{role}, nil
		},
	}
	auditFake := &fakeAudit{}
	svc := newAuditTestService(t, fake, auditFake)

	if _, err := svc.ReorderRoles(contextForUser(t, userID), &membershipv1.ReorderRolesRequest{
		OrganizationId: orgID.String(),
		RoleIds:        []string{roleID.String()},
	}); err != nil {
		t.Fatalf("ReorderRoles() error = %v", err)
	}
	entries := waitForEntries(t, auditFake, 1)
	if entries[0].EventType != audit.EventReorderRoles {
		t.Fatalf("event_type = %q, want %q", entries[0].EventType, audit.EventReorderRoles)
	}
	if len(entries[0].RoleIDs) != 0 {
		t.Fatalf("role_ids = %v, want none (ambiguous reorder)", entries[0].RoleIDs)
	}
}

func TestAuditRemoveMemberAndStatusNotAudited(t *testing.T) {
	orgID, userID, targetID := uuid.New(), uuid.New(), uuid.New()
	fake := &fakeStore{
		getMemberFn: activeMemberFn(userID, targetID),
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.members.manage"}, nil
		},
		removeMemberFn: func(context.Context, uuid.UUID, uuid.UUID) error { return nil },
		updateMemberStatusFn: func(_ context.Context, _ uuid.UUID, _ uuid.UUID, status string) (store.Member, error) {
			return store.Member{OrganizationID: orgID, InternalID: targetID, Status: status}, nil
		},
	}
	auditFake := &fakeAudit{}
	svc := newAuditTestService(t, fake, auditFake)
	ctx := contextForUser(t, userID)

	if _, err := svc.RemoveMember(ctx, &membershipv1.RemoveMemberRequest{
		OrganizationId: orgID.String(),
		InternalId:     targetID.String(),
	}); err != nil {
		t.Fatalf("RemoveMember() error = %v", err)
	}
	entries := waitForEntries(t, auditFake, 1)
	if entries[0].EventType != audit.EventRemoveMember || len(entries[0].TargetUserIDs) != 1 || entries[0].TargetUserIDs[0] != targetID {
		t.Fatalf("entry = %+v, want remove-member with target %s", entries[0], targetID)
	}

	// Member-status changes are deliberately excluded from the catalogue.
	if _, err := svc.UpdateMemberStatus(ctx, &membershipv1.UpdateMemberStatusRequest{
		OrganizationId: orgID.String(),
		InternalId:     targetID.String(),
		Status:         "suspended",
	}); err != nil {
		t.Fatalf("UpdateMemberStatus() error = %v", err)
	}
	if entries, attempts := auditFake.snapshot(); len(entries) != 1 || attempts != 1 {
		t.Fatalf("audit entries=%d attempts=%d, want only the remove-member entry", len(entries), attempts)
	}
}

func TestAuditFailureDoesNotFailAction(t *testing.T) {
	fake := &fakeStore{
		createOrganizationFn: func(_ context.Context, input store.CreateOrganizationInput) (store.Organization, error) {
			return store.Organization{ID: input.ID, Slug: input.Slug, Status: "active"}, nil
		},
	}
	auditFake := &fakeAudit{err: errors.New("log unavailable")}
	svc := newAuditTestService(t, fake, auditFake)

	resp, err := svc.CreateOrganization(contextForUser(t, uuid.New()), &membershipv1.CreateOrganizationRequest{Slug: "acme"})
	if err != nil {
		t.Fatalf("CreateOrganization() with failing audit error = %v, want success", err)
	}
	if resp.GetOrganizationId() == "" {
		t.Fatal("response organization_id is empty")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, attempts := auditFake.snapshot(); attempts >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("audit append was never attempted")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAuditSkippedOnPermissionDenied(t *testing.T) {
	orgID, userID, targetID := uuid.New(), uuid.New(), uuid.New()
	fake := &fakeStore{
		getMemberFn: activeMemberFn(userID, targetID),
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return nil, nil
		},
		removeMemberFn: func(context.Context, uuid.UUID, uuid.UUID) error { return nil },
	}
	auditFake := &fakeAudit{}
	svc := newAuditTestService(t, fake, auditFake)

	_, err := svc.RemoveMember(contextForUser(t, userID), &membershipv1.RemoveMemberRequest{
		OrganizationId: orgID.String(),
		InternalId:     targetID.String(),
	})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("code = %v (err=%v), want PermissionDenied", status.Code(err), err)
	}
	if entries, attempts := auditFake.snapshot(); len(entries) != 0 || attempts != 0 {
		t.Fatalf("audit entries=%d attempts=%d, want none on denial", len(entries), attempts)
	}
}
