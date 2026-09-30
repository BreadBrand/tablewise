package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newTestService(t *testing.T) *Service {
	pool := testPool(t)
	return NewService(pool, []byte("test-secret"), 15*time.Minute, 720*time.Hour)
}

func uniqueEmail(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("signup-test-%s@example.com", uuid.New())
}

func cleanupUser(t *testing.T, svc *Service, email string) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = svc.pool.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, email)
	})
}

func TestSignup_CreatesUserRowAndReturnsTokens(t *testing.T) {
	svc := newTestService(t)
	email := uniqueEmail(t)
	cleanupUser(t, svc, email)

	result, err := svc.Signup(context.Background(), email, "correct-horse-battery-staple", "test-agent")
	if err != nil {
		t.Fatalf("Signup returned error: %v", err)
	}

	if result.User.Email != email {
		t.Errorf("User.Email = %q, want %q", result.User.Email, email)
	}
	if result.AccessToken == "" {
		t.Error("AccessToken is empty")
	}
	if result.RefreshToken == "" {
		t.Error("RefreshToken is empty")
	}

	var storedHash string
	err = svc.pool.QueryRow(context.Background(), `SELECT password_hash FROM users WHERE id = $1`, result.User.ID).Scan(&storedHash)
	if err != nil {
		t.Fatalf("querying stored user: %v", err)
	}
	if err := CheckPassword(storedHash, "correct-horse-battery-staple"); err != nil {
		t.Error("stored password_hash does not match the submitted password")
	}
	if storedHash == "correct-horse-battery-staple" {
		t.Error("password stored in plaintext")
	}

	var refreshCount int
	err = svc.pool.QueryRow(context.Background(), `SELECT count(*) FROM refresh_tokens WHERE user_id = $1`, result.User.ID).Scan(&refreshCount)
	if err != nil {
		t.Fatalf("querying refresh_tokens: %v", err)
	}
	if refreshCount != 1 {
		t.Errorf("refresh_tokens rows for user = %d, want 1", refreshCount)
	}
}

func TestSignup_DuplicateEmailReturnsErrEmailTaken(t *testing.T) {
	svc := newTestService(t)
	email := uniqueEmail(t)
	cleanupUser(t, svc, email)

	if _, err := svc.Signup(context.Background(), email, "correct-horse-battery-staple", ""); err != nil {
		t.Fatalf("first Signup returned error: %v", err)
	}

	_, err := svc.Signup(context.Background(), email, "another-password", "")
	if !errors.Is(err, ErrEmailTaken) {
		t.Errorf("second Signup error = %v, want ErrEmailTaken", err)
	}
}

func TestSignup_InvalidEmailReturnsErrInvalidEmail(t *testing.T) {
	svc := newTestService(t)

	_, err := svc.Signup(context.Background(), "not-an-email", "correct-horse-battery-staple", "")
	if !errors.Is(err, ErrInvalidEmail) {
		t.Errorf("Signup error = %v, want ErrInvalidEmail", err)
	}
}

func TestSignup_ShortPasswordReturnsErrPasswordTooShort(t *testing.T) {
	svc := newTestService(t)
	email := uniqueEmail(t)
	cleanupUser(t, svc, email)

	_, err := svc.Signup(context.Background(), email, "short", "")
	if !errors.Is(err, ErrPasswordTooShort) {
		t.Errorf("Signup error = %v, want ErrPasswordTooShort", err)
	}
}

func TestSignup_PasswordOverBcryptLimitIsRejectedAsTooLong(t *testing.T) {
	svc := newTestService(t)
	email := uniqueEmail(t)
	cleanupUser(t, svc, email)

	_, err := svc.Signup(context.Background(), email, strings.Repeat("a", maxPasswordBytes+1), "test-agent")
	if !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("Signup error = %v, want ErrPasswordTooLong", err)
	}
}

func TestSignup_PasswordAtTheBcryptLimitIsAccepted(t *testing.T) {
	svc := newTestService(t)
	email := uniqueEmail(t)
	cleanupUser(t, svc, email)

	if _, err := svc.Signup(context.Background(), email, strings.Repeat("a", maxPasswordBytes), "test-agent"); err != nil {
		t.Fatalf("Signup with a %d-byte password: %v", maxPasswordBytes, err)
	}
}

func TestSignup_StoresTheEmailLowercased(t *testing.T) {
	svc := newTestService(t)
	lower := uniqueEmail(t)
	cleanupUser(t, svc, lower)

	result, err := svc.Signup(context.Background(), "  "+strings.ToUpper(lower)+" ", "correct-horse-battery-staple", "test-agent")
	if err != nil {
		t.Fatalf("Signup: %v", err)
	}
	if result.User.Email != lower {
		t.Errorf("email = %q, want %q", result.User.Email, lower)
	}
}

func TestSignup_SameEmailInADifferentCaseIsTaken(t *testing.T) {
	svc := newTestService(t)
	email, _, _ := signupTestUser(t, svc)

	_, err := svc.Signup(context.Background(), strings.ToUpper(email), "correct-horse-battery-staple", "test-agent")
	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("Signup error = %v, want ErrEmailTaken", err)
	}
}

func TestLogin_IgnoresEmailCase(t *testing.T) {
	svc := newTestService(t)
	email, password, _ := signupTestUser(t, svc)

	if _, err := svc.Login(context.Background(), strings.ToUpper(email), password, "test-agent"); err != nil {
		t.Fatalf("Login with an upper-cased email: %v", err)
	}
}
