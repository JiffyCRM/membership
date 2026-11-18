package hash

import (
	"bytes"
	"testing"
)

func TestNewToken(t *testing.T) {
	token, digest, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken() error = %v", err)
	}
	if err := ValidateToken(token); err != nil {
		t.Fatalf("ValidateToken() error = %v", err)
	}
	if !bytes.Equal(digest, HashToken(token)) {
		t.Fatal("NewToken() digest does not match HashToken()")
	}

	other, _, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken() second error = %v", err)
	}
	if token == other {
		t.Fatal("NewToken() returned the same token twice")
	}
}

func TestValidateTokenRejectsInvalidValues(t *testing.T) {
	tests := []string{
		"",
		"short",
		"not-base64-!!!",
		"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	}
	for _, token := range tests {
		if err := ValidateToken(token); err == nil {
			t.Fatalf("ValidateToken(%q) accepted an invalid token", token)
		}
	}
}
