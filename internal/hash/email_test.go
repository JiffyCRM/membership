package hash

import (
	"bytes"
	"testing"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestNormalize(t *testing.T) {
	if got := Normalize("  User@Example.COM "); got != "user@example.com" {
		t.Fatalf("Normalize() = %q, want %q", got, "user@example.com")
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		email   string
		wantErr bool
	}{
		{name: "valid", email: "user@example.com"},
		{name: "valid with subdomain", email: "User@Mail.Example.com"},
		{name: "empty", email: "", wantErr: true},
		{name: "no at", email: "userexample.com", wantErr: true},
		{name: "two at", email: "user@@example.com", wantErr: true},
		{name: "no local", email: "@example.com", wantErr: true},
		{name: "no domain", email: "user@", wantErr: true},
		{name: "whitespace", email: "user name@example.com", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(tt.email)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate(%q) error = %v, wantErr %v", tt.email, err, tt.wantErr)
			}
		})
	}
}

func TestHashIsDeterministicAndSecretBound(t *testing.T) {
	hasher, err := New([]byte(testSecret))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	other, err := New([]byte("abcdef0123456789abcdef0123456789"))
	if err != nil {
		t.Fatalf("New() second error = %v", err)
	}

	first := hasher.Hash(" User@Example.com ")
	second := hasher.Hash("user@example.com")
	if !bytes.Equal(first, second) {
		t.Fatal("hashes differ for the same normalized email")
	}
	if bytes.Equal(first, other.Hash("user@example.com")) {
		t.Fatal("different secrets produced the same hash")
	}
	if len(first) != 32 {
		t.Fatalf("hash length = %d, want 32", len(first))
	}
}

func TestNewRejectsShortSecret(t *testing.T) {
	if _, err := New([]byte("short")); err == nil {
		t.Fatal("New() accepted a short secret")
	}
}
