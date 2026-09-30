package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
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

func signedClaims(t *testing.T, secret []byte, method jwt.SigningMethod, claims jwt.RegisteredClaims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, claims).SignedString(secret)
	if err != nil {
		t.Fatalf("signing test token: %v", err)
	}
	return token
}

func TestParseAccessToken_RejectsTokensThatWouldOtherwiseBeValid(t *testing.T) {
	secret := []byte("test-secret")
	userID := uuid.New()

	noneToken, err := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.RegisteredClaims{
		Subject:   userID.String(),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("building alg=none token: %v", err)
	}

	cases := []struct {
		name  string
		token string
	}{
		{"signed but no expiry", signedClaims(t, secret, jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: userID.String()})},
		{"signed but subject is not a uuid", signedClaims(t, secret, jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "not-a-uuid", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))})},
		{"signed but no subject", signedClaims(t, secret, jwt.SigningMethodHS256, jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))})},
		{"alg none", noneToken},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := ParseAccessToken(secret, c.token); !errors.Is(err, ErrAccessTokenInvalid) {
				t.Errorf("ParseAccessToken error = %v, want ErrAccessTokenInvalid", err)
			}
		})
	}
}
