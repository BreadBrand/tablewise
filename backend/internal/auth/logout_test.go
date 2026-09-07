package auth

import (
	"context"
	"errors"
	"testing"
)

func TestLogout_RevokesMatchingTokenSoItCanNoLongerRefresh(t *testing.T) {
	svc := newTestService(t)
	_, _, signupResult := signupTestUser(t, svc)

	if err := svc.Logout(context.Background(), signupResult.RefreshToken); err != nil {
		t.Fatalf("Logout returned error: %v", err)
	}

	_, err := svc.RefreshAccessToken(context.Background(), signupResult.RefreshToken)
	if !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Errorf("RefreshAccessToken after logout error = %v, want ErrRefreshTokenInvalid", err)
	}
}

func TestLogout_UnknownTokenIsANoop(t *testing.T) {
	svc := newTestService(t)

	if err := svc.Logout(context.Background(), "this-token-does-not-exist"); err != nil {
		t.Errorf("Logout on unknown token returned error: %v, want nil", err)
	}
}

func TestLogout_DoesNotRevokeOtherUsersTokens(t *testing.T) {
	svc := newTestService(t)
	_, _, resultA := signupTestUser(t, svc)
	_, _, resultB := signupTestUser(t, svc)

	if err := svc.Logout(context.Background(), resultA.RefreshToken); err != nil {
		t.Fatalf("Logout returned error: %v", err)
	}

	if _, err := svc.RefreshAccessToken(context.Background(), resultB.RefreshToken); err != nil {
		t.Errorf("RefreshAccessToken for the other user's token failed after unrelated logout: %v", err)
	}
}

func TestLogoutAll_RevokesEveryTokenForTheUser(t *testing.T) {
	svc := newTestService(t)
	email, password, signupResult := signupTestUser(t, svc)

	loginResult, err := svc.Login(context.Background(), email, password, "")
	if err != nil {
		t.Fatalf("Login returned error: %v", err)
	}

	if err := svc.LogoutAll(context.Background(), signupResult.RefreshToken); err != nil {
		t.Fatalf("LogoutAll returned error: %v", err)
	}

	if _, err := svc.RefreshAccessToken(context.Background(), signupResult.RefreshToken); !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Errorf("signup token after LogoutAll: err = %v, want ErrRefreshTokenInvalid", err)
	}
	if _, err := svc.RefreshAccessToken(context.Background(), loginResult.RefreshToken); !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Errorf("login token after LogoutAll: err = %v, want ErrRefreshTokenInvalid", err)
	}
}

func TestLogoutAll_UnknownTokenReturnsErrRefreshTokenInvalid(t *testing.T) {
	svc := newTestService(t)

	err := svc.LogoutAll(context.Background(), "this-token-does-not-exist")
	if !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Errorf("LogoutAll error = %v, want ErrRefreshTokenInvalid", err)
	}
}

func TestLogoutAll_DoesNotRevokeOtherUsersTokens(t *testing.T) {
	svc := newTestService(t)
	_, _, resultA := signupTestUser(t, svc)
	_, _, resultB := signupTestUser(t, svc)

	if err := svc.LogoutAll(context.Background(), resultA.RefreshToken); err != nil {
		t.Fatalf("LogoutAll returned error: %v", err)
	}

	if _, err := svc.RefreshAccessToken(context.Background(), resultB.RefreshToken); err != nil {
		t.Errorf("RefreshAccessToken for the other user's token failed after unrelated LogoutAll: %v", err)
	}
}
