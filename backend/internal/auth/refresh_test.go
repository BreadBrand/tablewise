package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestRefreshAccessToken_ValidTokenReturnsNewAccessTokenForSameUser(t *testing.T) {
	svc := newTestService(t)
	_, _, signupResult := signupTestUser(t, svc)

	accessToken, err := svc.RefreshAccessToken(context.Background(), signupResult.RefreshToken)
	if err != nil {
		t.Fatalf("RefreshAccessToken returned error: %v", err)
	}

	claims := &jwt.RegisteredClaims{}
	_, err = jwt.ParseWithClaims(accessToken, claims, func(token *jwt.Token) (interface{}, error) {
		return []byte("test-secret"), nil
	})
	if err != nil {
		t.Fatalf("new access token did not parse: %v", err)
	}
	if claims.Subject != signupResult.User.ID.String() {
		t.Errorf("Subject = %q, want %q", claims.Subject, signupResult.User.ID.String())
	}
}

func TestRefreshAccessToken_UnknownTokenReturnsErrRefreshTokenInvalid(t *testing.T) {
	svc := newTestService(t)

	_, err := svc.RefreshAccessToken(context.Background(), "this-token-does-not-exist")
	if !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Errorf("RefreshAccessToken error = %v, want ErrRefreshTokenInvalid", err)
	}
}

func TestRefreshAccessToken_RevokedTokenReturnsErrRefreshTokenInvalid(t *testing.T) {
	svc := newTestService(t)
	_, _, signupResult := signupTestUser(t, svc)

	_, err := svc.pool.Exec(context.Background(),
		`UPDATE refresh_tokens SET revoked_at = now() WHERE token_hash = $1`,
		HashRefreshToken(signupResult.RefreshToken),
	)
	if err != nil {
		t.Fatalf("revoking token: %v", err)
	}

	_, err = svc.RefreshAccessToken(context.Background(), signupResult.RefreshToken)
	if !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Errorf("RefreshAccessToken error = %v, want ErrRefreshTokenInvalid", err)
	}
}

func TestRefreshAccessToken_ExpiredTokenReturnsErrRefreshTokenInvalid(t *testing.T) {
	svc := newTestService(t)
	_, _, signupResult := signupTestUser(t, svc)

	_, err := svc.pool.Exec(context.Background(),
		`UPDATE refresh_tokens SET expires_at = $1 WHERE token_hash = $2`,
		time.Now().Add(-time.Hour), HashRefreshToken(signupResult.RefreshToken),
	)
	if err != nil {
		t.Fatalf("expiring token: %v", err)
	}

	_, err = svc.RefreshAccessToken(context.Background(), signupResult.RefreshToken)
	if !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Errorf("RefreshAccessToken error = %v, want ErrRefreshTokenInvalid", err)
	}
}
