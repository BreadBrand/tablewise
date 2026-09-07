package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestParseAccessToken_ValidTokenReturnsUserID(t *testing.T) {
	secret := []byte("test-secret")
	userID := uuid.New()

	token, err := GenerateAccessToken(secret, userID, 15*time.Minute)
	if err != nil {
		t.Fatalf("GenerateAccessToken returned error: %v", err)
	}

	got, err := ParseAccessToken(secret, token)
	if err != nil {
		t.Fatalf("ParseAccessToken returned error: %v", err)
	}
	if got != userID {
		t.Errorf("ParseAccessToken() = %v, want %v", got, userID)
	}
}

func TestParseAccessToken_ExpiredTokenReturnsError(t *testing.T) {
	secret := []byte("test-secret")
	token, err := GenerateAccessToken(secret, uuid.New(), -time.Minute)
	if err != nil {
		t.Fatalf("GenerateAccessToken returned error: %v", err)
	}

	if _, err := ParseAccessToken(secret, token); err == nil {
		t.Error("ParseAccessToken() error = nil, want error for expired token")
	}
}

func TestParseAccessToken_WrongSecretReturnsError(t *testing.T) {
	token, err := GenerateAccessToken([]byte("secret-a"), uuid.New(), 15*time.Minute)
	if err != nil {
		t.Fatalf("GenerateAccessToken returned error: %v", err)
	}

	if _, err := ParseAccessToken([]byte("secret-b"), token); err == nil {
		t.Error("ParseAccessToken() error = nil, want error for wrong secret")
	}
}

func TestParseAccessToken_GarbageStringReturnsError(t *testing.T) {
	if _, err := ParseAccessToken([]byte("test-secret"), "not-a-jwt"); err == nil {
		t.Error("ParseAccessToken() error = nil, want error for malformed token")
	}
}
