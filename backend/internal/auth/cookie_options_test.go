package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSignupHandler_DefaultsToSecureCookies(t *testing.T) {
	svc := newTestService(t)
	email := uniqueEmail(t)
	cleanupUser(t, svc, email)
	handler := NewHandler(svc)

	body, _ := json.Marshal(map[string]string{"email": email, "password": "correct-horse-battery-staple"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.Signup(rec, req)

	cookie := findCookie(rec, RefreshCookieName)
	if cookie == nil {
		t.Fatal("refresh cookie was not set")
	}
	if !cookie.Secure {
		t.Error("cookie.Secure = false, want true (default)")
	}
}

func TestSignupHandler_WithSecureCookiesFalseOmitsSecureFlag(t *testing.T) {
	svc := newTestService(t)
	email := uniqueEmail(t)
	cleanupUser(t, svc, email)
	handler := NewHandler(svc, WithSecureCookies(false))

	body, _ := json.Marshal(map[string]string{"email": email, "password": "correct-horse-battery-staple"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.Signup(rec, req)

	cookie := findCookie(rec, RefreshCookieName)
	if cookie == nil {
		t.Fatal("refresh cookie was not set")
	}
	if cookie.Secure {
		t.Error("cookie.Secure = true, want false (dev mode)")
	}
}
