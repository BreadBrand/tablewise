package auth

import "testing"

func TestHashPassword_ThenCheckSucceeds(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}

	if err := CheckPassword(hash, "correct-horse-battery-staple"); err != nil {
		t.Errorf("CheckPassword() error = %v, want nil", err)
	}
}

func TestCheckPassword_WrongPasswordFails(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}

	if err := CheckPassword(hash, "wrong-password"); err == nil {
		t.Error("CheckPassword() error = nil, want error for wrong password")
	}
}
