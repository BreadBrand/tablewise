package auth

import (
	"context"
	"errors"
	"testing"
)

func signupTestUser(t *testing.T, svc *Service) (email, password string, result AuthResult) {
	t.Helper()
	email = uniqueEmail(t)
	password = "correct-horse-battery-staple"
	cleanupUser(t, svc, email)

	result, err := svc.Signup(context.Background(), email, password, "test-agent")
	if err != nil {
		t.Fatalf("Signup returned error: %v", err)
	}
	return email, password, result
}

func TestLogin_ValidCredentialsReturnsTokensAndCreatesNewRefreshRow(t *testing.T) {
	svc := newTestService(t)
	email, password, signupResult := signupTestUser(t, svc)

	result, err := svc.Login(context.Background(), email, password, "test-agent")
	if err != nil {
		t.Fatalf("Login returned error: %v", err)
	}

	if result.User.ID != signupResult.User.ID {
		t.Errorf("User.ID = %v, want %v", result.User.ID, signupResult.User.ID)
	}
	if result.AccessToken == "" {
		t.Error("AccessToken is empty")
	}
	if result.RefreshToken == "" {
		t.Error("RefreshToken is empty")
	}
	if result.RefreshToken == signupResult.RefreshToken {
		t.Error("Login should issue a fresh refresh token, not reuse the signup one")
	}

	var refreshCount int
	err = svc.pool.QueryRow(context.Background(), `SELECT count(*) FROM refresh_tokens WHERE user_id = $1`, result.User.ID).Scan(&refreshCount)
	if err != nil {
		t.Fatalf("querying refresh_tokens: %v", err)
	}
	if refreshCount != 2 {
		t.Errorf("refresh_tokens rows for user = %d, want 2 (one from signup, one from login)", refreshCount)
	}
}

func TestLogin_WrongPasswordReturnsErrInvalidCredentials(t *testing.T) {
	svc := newTestService(t)
	email, _, _ := signupTestUser(t, svc)

	_, err := svc.Login(context.Background(), email, "wrong-password", "")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("Login error = %v, want ErrInvalidCredentials", err)
	}
}

func TestLogin_UnknownEmailReturnsErrInvalidCredentials(t *testing.T) {
	svc := newTestService(t)

	_, err := svc.Login(context.Background(), uniqueEmail(t), "correct-horse-battery-staple", "")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("Login error = %v, want ErrInvalidCredentials", err)
	}
}
