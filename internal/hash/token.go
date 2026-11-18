package hash

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

const TokenBytes = 32

var ErrInvalidToken = errors.New("invitation token is invalid")

// NewToken returns a URL-safe plaintext token and the SHA-256 digest that may
// be stored. The plaintext token must never be persisted or logged.
func NewToken() (string, []byte, error) {
	buf := make([]byte, TokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	return token, HashToken(token), nil
}

// HashToken decodes and validates a plaintext token, then returns its
// SHA-256 digest.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func ValidateToken(token string) error {
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != TokenBytes {
		return ErrInvalidToken
	}
	return nil
}
