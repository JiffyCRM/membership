package service

import (
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/JiffyCRM/membership/internal/store"
)

func TestMapStoreErrors(t *testing.T) {
	svc := New(&fakeStore{}, testHasher(t), &fakeIdentities{}, &fakeAudit{}, testLogger())
	tests := []struct {
		err  error
		code codes.Code
	}{
		{store.ErrNotFound, codes.NotFound},
		{store.ErrAlreadyExists, codes.AlreadyExists},
		{store.ErrAlreadyMember, codes.AlreadyExists},
		{store.ErrInvitationExists, codes.AlreadyExists},
		{store.ErrInvitationNotPending, codes.FailedPrecondition},
		{store.ErrInvitationExpired, codes.FailedPrecondition},
		{store.ErrNoRolePosition, codes.FailedPrecondition},
		{store.ErrUnknownPermission, codes.InvalidArgument},
		{store.ErrConflict, codes.Aborted},
		{errors.New("boom"), codes.Internal},
	}
	for _, tt := range tests {
		if got := status.Code(svc.mapStoreError("test", tt.err)); got != tt.code {
			t.Fatalf("mapStoreError(%v) = %s, want %s", tt.err, got, tt.code)
		}
	}
}
