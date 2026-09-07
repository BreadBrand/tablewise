package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestGenerateAccessToken_EncodesUserIDAndExpiry(t *testing.T) {
	secret := []byte("test-secret")
	userID := uuid.New()
	ttl := 15 * time.Minute

	tokenString, err := GenerateAccessToken(secret, userID, ttl)
	if err != nil {
		t.Fatalf("GenerateAccessToken returned error: %v", err)
	}

	claims := &jwt.RegisteredClaims{}
	parsed, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		return secret, nil
	})
	if err != nil || !parsed.Valid {
		t.Fatalf("token did not parse as valid: err=%v valid=%v", err, parsed.Valid)
	}

	if claims.Subject != userID.String() {
		t.Errorf("Subject = %q, want %q", claims.Subject, userID.String())
	}

	wantExpiry := time.Now().Add(ttl)
	if claims.ExpiresAt == nil || claims.ExpiresAt.Time.Before(time.Now()) || claims.ExpiresAt.Time.After(wantExpiry.Add(time.Minute)) {
		t.Errorf("ExpiresAt = %v, want close to %v", claims.ExpiresAt, wantExpiry)
	}
}

func TestGenerateRefreshToken_ProducesDistinctTokenAndHash(t *testing.T) {
	token, hash, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken returned error: %v", err)
	}

	if token == "" {
		t.Error("token is empty")
	}
	if hash == "" {
		t.Error("hash is empty")
	}
	if token == hash {
		t.Error("hash should not equal the raw token")
	}

	if HashRefreshToken(token) != hash {
		t.Error("HashRefreshToken(token) should reproduce the same hash returned by GenerateRefreshToken")
	}
}
