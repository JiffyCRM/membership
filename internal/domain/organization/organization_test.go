package organization

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	dm "github.com/JiffyCRM/membership/internal/domain"
	"github.com/JiffyCRM/membership/internal/store"
)

type fakeStoreOrg struct {
	store.Store

	createFn         func(context.Context, store.CreateOrganizationInput) (store.Organization, error)
	getFn            func(context.Context, uuid.UUID) (store.Organization, error)
	getMemberFn      func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error)
	effectivePermsFn func(context.Context, uuid.UUID, uuid.UUID) ([]string, error)
}

func (f *fakeStoreOrg) CreateOrganization(ctx context.Context, input store.CreateOrganizationInput) (store.Organization, error) {
	if f.createFn != nil {
		return f.createFn(ctx, input)
	}
	return store.Organization{}, store.ErrNotFound
}

func (f *fakeStoreOrg) GetOrganization(ctx context.Context, organizationID uuid.UUID) (store.Organization, error) {
	if f.getFn != nil {
		return f.getFn(ctx, organizationID)
	}
	return store.Organization{}, store.ErrNotFound
}

func (f *fakeStoreOrg) GetMember(ctx context.Context, organizationID, internalID uuid.UUID) (store.Member, error) {
	if f.getMemberFn != nil {
		return f.getMemberFn(ctx, organizationID, internalID)
	}
	return store.Member{}, store.ErrNotFound
}

func (f *fakeStoreOrg) EffectivePermissions(ctx context.Context, organizationID, internalID uuid.UUID) ([]string, error) {
	if f.effectivePermsFn != nil {
		return f.effectivePermsFn(ctx, organizationID, internalID)
	}
	return nil, store.ErrNotFound
}

func TestCreateOrganization(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()

	setup := &fakeStoreOrg{
		createFn: func(context.Context, store.CreateOrganizationInput) (store.Organization, error) {
			return store.Organization{ID: uuid.New()}, nil
		},
	}

	_, err := CreateOrganization(ctx, setup, orgID, "Acme Corp", "acme-corp")
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
}

func TestCreateOrganizationEmptyNameDefaultsToSlug(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()

	var gotInput store.CreateOrganizationInput
	setup := &fakeStoreOrg{
		createFn: func(_ context.Context, input store.CreateOrganizationInput) (store.Organization, error) {
			gotInput = input
			return store.Organization{ID: uuid.New(), Name: input.Name, Slug: input.Slug}, nil
		},
	}

	org, err := CreateOrganization(ctx, setup, orgID, "", "acme-corp")
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v, want nil (name defaults to slug)", err)
	}
	if gotInput.Name != "acme-corp" {
		t.Errorf("store input name = %q, want slug default %q", gotInput.Name, "acme-corp")
	}
	if org.Name != "acme-corp" {
		t.Errorf("org name = %q, want %q", org.Name, "acme-corp")
	}
}

func TestCreateOrganizationEmptySlug(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()

	setup := &fakeStoreOrg{}

	_, err := CreateOrganization(ctx, setup, orgID, "Acme Corp", "")
	if err == nil {
		t.Fatal("CreateOrganization() expected error, got nil")
	}
	derr, ok := err.(dm.DomainError)
	if !ok {
		t.Fatalf("error type = %T, want dm.DomainError", err)
	}
	if derr.Code != codes.InvalidArgument {
		t.Errorf("error code = %v, want %v", derr.Code, codes.InvalidArgument)
	}
	if derr.Error() != "slug is required" {
		t.Errorf("error = %q, want %q", derr.Error(), "slug is required")
	}
}

func TestCreateOrganizationDuplicateSlug(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()

	setup := &fakeStoreOrg{
		createFn: func(context.Context, store.CreateOrganizationInput) (store.Organization, error) {
			return store.Organization{}, store.ErrAlreadyExists
		},
	}

	_, err := CreateOrganization(ctx, setup, orgID, "Acme Corp", "acme-corp")
	if err == nil {
		t.Fatal("CreateOrganization() expected error, got nil")
	}
	derr, ok := err.(dm.DomainError)
	if !ok {
		t.Fatalf("error type = %T, want dm.DomainError", err)
	}
	if derr.Code != codes.AlreadyExists {
		t.Errorf("error code = %v, want %v", derr.Code, codes.AlreadyExists)
	}
	if derr.Error() != "slug is already taken" {
		t.Errorf("error = %q, want %q", derr.Error(), "slug is already taken")
	}
}

func TestGetOrganizationNotMember(t *testing.T) {
	ctx := context.Background()
	orgID := uuid.New()
	userID := uuid.New()

	setup := &fakeStoreOrg{
		getMemberFn: func(context.Context, uuid.UUID, uuid.UUID) (store.Member, error) {
			return store.Member{}, store.ErrNotFound
		},
	}

	_, err := GetOrganization(ctx, setup, orgID, userID)
	if err == nil {
		t.Fatal("GetOrganization() expected error, got nil")
	}
	if err.Error() != "not a member of this organization" {
		t.Errorf("GetOrganization() error = %q, want %q", err.Error(), "not a member of this organization")
	}
}

func TestDomainError(t *testing.T) {
	err := dm.NewDomainError(errors.New("boom"), codes.InvalidArgument)
	if err.Error() != "boom" {
		t.Errorf("DomainError.Error() = %q, want %q", err.Error(), "boom")
	}
	if err.Code != codes.InvalidArgument {
		t.Errorf("DomainError.Code = %v, want %v", err.Code, codes.InvalidArgument)
	}
}
