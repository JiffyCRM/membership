package member

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/JiffyCRM/membership/internal/store"
)

type fakeStoreMember struct {
	store.Store

	getMemberFn      func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error)
	listMembersFn    func(context.Context, uuid.UUID, string) ([]store.Member, error)
	effectiveFn      func(context.Context, uuid.UUID, uuid.UUID) ([]string, error)
	updateMemberFn   func(context.Context, uuid.UUID, uuid.UUID, string) (store.Member, error)
	removeMemberFn   func(context.Context, uuid.UUID, uuid.UUID) error
	callCount        int
}

func (f *fakeStoreMember) GetMember(ctx context.Context, organizationID, internalID uuid.UUID) (store.Member, error) {
	if f.getMemberFn != nil {
		return f.getMemberFn(ctx, organizationID, internalID)
	}
	return store.Member{}, store.ErrNotFound
}

func (f *fakeStoreMember) ListMembers(ctx context.Context, organizationID uuid.UUID, statusFilter string) ([]store.Member, error) {
	if f.listMembersFn != nil {
		return f.listMembersFn(ctx, organizationID, statusFilter)
	}
	return nil, store.ErrNotFound
}

func (f *fakeStoreMember) EffectivePermissions(ctx context.Context, organizationID, internalID uuid.UUID) ([]string, error) {
	if f.effectiveFn != nil {
		return f.effectiveFn(ctx, organizationID, internalID)
	}
	return nil, store.ErrNotFound
}

func (f *fakeStoreMember) UpdateMemberStatus(ctx context.Context, organizationID, internalID uuid.UUID, status string) (store.Member, error) {
	if f.updateMemberFn != nil {
		return f.updateMemberFn(ctx, organizationID, internalID, status)
	}
	return store.Member{}, store.ErrNotFound
}

func (f *fakeStoreMember) RemoveMember(ctx context.Context, organizationID, internalID uuid.UUID) error {
	if f.removeMemberFn != nil {
		return f.removeMemberFn(ctx, organizationID, internalID)
	}
	return store.ErrNotFound
}

func TestListMembers(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()

	setup := &fakeStoreMember{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{Status: "active"}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.members.read"}, nil
		},
		listMembersFn: func(context.Context, uuid.UUID, string) ([]store.Member, error) {
			return []store.Member{
				{InternalID: uuid.New(), Status: "active"},
				{InternalID: uuid.New(), Status: "active"},
			}, nil
		},
	}

	members, err := ListMembers(ctx, setup, orgID, userID, "active")
	if err != nil {
		t.Fatalf("ListMembers() error = %v", err)
	}
	if len(members) != 2 {
		t.Errorf("ListMembers() = %d members, want 2", len(members))
	}
}

func TestGetMember(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()
	targetID := uuid.New()

	setup := &fakeStoreMember{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{Status: "active"}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.members.read"}, nil
		},
	}

	member, err := GetMember(ctx, setup, orgID, userID, targetID)
	if err != nil {
		t.Fatalf("GetMember() error = %v", err)
	}
	if member.Status != "active" {
		t.Errorf("GetMember() status = %q, want %q", member.Status, "active")
	}
}

func TestRemoveMember(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	actorID := uuid.New()
	targetID := uuid.New()

	callCount := 0
	setup := &fakeStoreMember{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			callCount++
			if callCount == 1 {
				return store.Member{Status: "active", HighestPosition: 50}, nil
			}
			return store.Member{Status: "active", HighestPosition: 1}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.members.manage"}, nil
		},
		removeMemberFn: func(context.Context, uuid.UUID, uuid.UUID) error {
			return nil
		},
	}

	err := RemoveMember(ctx, setup, orgID, actorID, targetID)
	if err != nil {
		t.Fatalf("RemoveMember() error = %v", err)
	}
}

func TestRemoveMemberSameLevel(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	actorID := uuid.New()
	targetID := uuid.New()

	setup := &fakeStoreMember{
	getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
		return store.Member{Status: "active", HighestPosition: 50}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.members.manage"}, nil
		},
	}

	err := RemoveMember(ctx, setup, orgID, actorID, targetID)
	if err == nil {
		t.Fatal("RemoveMember() expected error, got nil")
	}
	if err.Error() != "permission denied" {
		t.Errorf("RemoveMember() error = %q, want %q", err.Error(), "permission denied")
	}
}

func TestUpdateMemberStatus(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	actorID := uuid.New()
	targetID := uuid.New()

	callCount := 0
	setup := &fakeStoreMember{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			callCount++
			if callCount == 1 {
				return store.Member{Status: "active", HighestPosition: 50}, nil
			}
			return store.Member{Status: "active", HighestPosition: 1}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.members.manage"}, nil
		},
		updateMemberFn: func(context.Context, uuid.UUID, uuid.UUID, string) (store.Member, error) {
			return store.Member{Status: "suspended"}, nil
		},
	}

	member, err := UpdateMemberStatus(ctx, setup, orgID, actorID, targetID, "suspended")
	if err != nil {
		t.Fatalf("UpdateMemberStatus() error = %v", err)
	}
	if member.Status != "suspended" {
		t.Errorf("UpdateMemberStatus() status = %q, want %q", member.Status, "suspended")
	}
}

func TestUpdateMemberStatusInvalidStatus(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	actorID := uuid.New()
	targetID := uuid.New()

	callCount := 0
	setup := &fakeStoreMember{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			callCount++
			if callCount == 1 {
				return store.Member{Status: "active", HighestPosition: 50}, nil
			}
			return store.Member{Status: "active", HighestPosition: 1}, nil
		},
		effectiveFn: func(context.Context, uuid.UUID, uuid.UUID) ([]string, error) {
			return []string{"org.members.manage"}, nil
		},
	}

	_, err := UpdateMemberStatus(ctx, setup, orgID, actorID, targetID, "invalid")
	if err == nil {
		t.Fatal("UpdateMemberStatus() expected error, got nil")
	}
	if err.Error() != "invalid argument" {
		t.Errorf("UpdateMemberStatus() error = %q, want %q", err.Error(), "invalid argument")
	}
}