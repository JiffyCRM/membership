package service

import (
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/JiffyCRM/membership/internal/store"
)

func TestParseUUIDField(t *testing.T) {
	valid := uuid.NewString()
	if got, err := parseUUIDField("id", " "+valid+" "); err != nil || got.String() != valid {
		t.Fatalf("parseUUIDField() = %v, %v", got, err)
	}
	for _, raw := range []string{"", "not-a-uuid", uuid.Nil.String()} {
		if _, err := parseUUIDField("id", raw); err == nil {
			t.Fatalf("parseUUIDField(%q) accepted an invalid UUID", raw)
		}
	}
}

func TestNormalizeSlug(t *testing.T) {
	tests := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{raw: "  Acme-CRM  ", want: "acme-crm"},
		{raw: "", want: ""},
		{raw: "acme--crm", wantErr: true},
		{raw: "acme_crm", wantErr: true},
		{raw: "-acme", wantErr: true},
		{raw: "acme-", wantErr: true},
	}
	for _, tt := range tests {
		got, err := normalizeSlug(tt.raw)
		if (err != nil) != tt.wantErr {
			t.Fatalf("normalizeSlug(%q) error = %v, wantErr %v", tt.raw, err, tt.wantErr)
		}
		if !tt.wantErr && got != tt.want {
			t.Fatalf("normalizeSlug(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestNormalizeColor(t *testing.T) {
	if got, err := normalizeColor(" #AABBCC "); err != nil || got != "#aabbcc" {
		t.Fatalf("normalizeColor() = %q, %v", got, err)
	}
	if got, err := normalizeColor(""); err != nil || got != "" {
		t.Fatalf("normalizeColor(empty) = %q, %v", got, err)
	}
	for _, raw := range []string{"#abc", "red", "#gggggg"} {
		if _, err := normalizeColor(raw); err == nil {
			t.Fatalf("normalizeColor(%q) accepted an invalid color", raw)
		}
	}
}

func TestNormalizePermissionCodes(t *testing.T) {
	got, err := normalizePermissionCodes([]string{"org.members.read", " org.members.read ", "org.roles.read"})
	if err != nil {
		t.Fatalf("normalizePermissionCodes() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("normalizePermissionCodes() length = %d, want 2", len(got))
	}

	for _, raw := range [][]string{{"*"}, {""}, {"invalid"}, {"org..read"}} {
		if _, err := normalizePermissionCodes(raw); err == nil {
			t.Fatalf("normalizePermissionCodes(%v) accepted invalid input", raw)
		}
	}
}

func TestRequireStrictlyBelow(t *testing.T) {
	for _, target := range []int32{4, 5} {
		if err := requireStrictlyBelow(5, target, "member"); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("requireStrictlyBelow() target %d error = %v, want PermissionDenied", target, err)
		}
	}
	if err := requireStrictlyBelow(5, 6, "member"); err != nil {
		t.Fatalf("requireStrictlyBelow() lower target error = %v", err)
	}
}

func TestRolesBelowActor(t *testing.T) {
	roles := []store.Role{
		{ID: uuid.New(), Position: 10},
		{ID: uuid.New(), Position: 20},
		{ID: uuid.New(), Position: 30},
		{ID: uuid.New(), Position: 40},
	}
	manageable := rolesBelowActor(roles, 20)
	if len(manageable) != 2 {
		t.Fatalf("rolesBelowActor() length = %d, want 2", len(manageable))
	}
	for _, role := range manageable {
		if role.Position != 30 && role.Position != 40 {
			t.Fatalf("rolesBelowActor() included position %d", role.Position)
		}
	}
}
