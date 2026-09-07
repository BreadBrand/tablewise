package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLoginHandler_ValidCredentialsReturns200WithAccessTokenAndCookie(t *testing.T) {
	svc := newTestService(t)
	email, password, _ := signupTestUser(t, svc)
	handler := NewHandler(svc)

	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handler.Login(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var resp struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.AccessToken == "" {
		t.Error("accessToken is empty")
	}

	if cookie := findCookie(rec, RefreshCookieName); cookie == nil {
		t.Error("refresh token cookie was not set")
	}
}

func TestLoginHandler_WrongPasswordReturns401(t *testing.T) {
	svc := newTestService(t)
	email, _, _ := signupTestUser(t, svc)
	handler := NewHandler(svc)

	body, _ := json.Marshal(map[string]string{"email": email, "password": "wrong-password"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handler.Login(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
}

func TestRefreshHandler_ValidCookieReturns200WithNewAccessToken(t *testing.T) {
	svc := newTestService(t)
	_, _, signupResult := signupTestUser(t, svc)
	handler := NewHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: signupResult.RefreshToken})
	rec := httptest.NewRecorder()

	handler.Refresh(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var resp struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.AccessToken == "" {
		t.Error("accessToken is empty")
	}
}

func TestRefreshHandler_MissingCookieReturns401(t *testing.T) {
	svc := newTestService(t)
	handler := NewHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	rec := httptest.NewRecorder()

	handler.Refresh(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
}

func TestLogoutHandler_ValidCookieReturns204AndClearsCookie(t *testing.T) {
	svc := newTestService(t)
	_, _, signupResult := signupTestUser(t, svc)
	handler := NewHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: signupResult.RefreshToken})
	rec := httptest.NewRecorder()

	handler.Logout(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusNoContent, rec.Body.String())
	}

	cookie := findCookie(rec, RefreshCookieName)
	if cookie == nil {
		t.Fatal("logout should still set the refresh cookie (cleared)")
	}
	if cookie.MaxAge >= 0 {
		t.Errorf("cleared cookie MaxAge = %d, want negative (delete immediately)", cookie.MaxAge)
	}
	if cookie.Value != "" {
		t.Errorf("cleared cookie value = %q, want empty", cookie.Value)
	}

	if _, err := svc.RefreshAccessToken(context.Background(), signupResult.RefreshToken); err == nil {
		t.Error("refresh token should be revoked after logout")
	}
}

func TestLogoutHandler_NoCookieStillReturns204(t *testing.T) {
	svc := newTestService(t)
	handler := NewHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	rec := httptest.NewRecorder()

	handler.Logout(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
}

func TestLogoutAllHandler_ValidCookieReturns204AndRevokesAllSessions(t *testing.T) {
	svc := newTestService(t)
	email, password, signupResult := signupTestUser(t, svc)
	loginResult, err := svc.Login(context.Background(), email, password, "")
	if err != nil {
		t.Fatalf("Login returned error: %v", err)
	}
	handler := NewHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout-all", nil)
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: signupResult.RefreshToken})
	rec := httptest.NewRecorder()

	handler.LogoutAll(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusNoContent, rec.Body.String())
	}

	if _, err := svc.RefreshAccessToken(context.Background(), signupResult.RefreshToken); err == nil {
		t.Error("signup refresh token should be revoked after logout-all")
	}
	if _, err := svc.RefreshAccessToken(context.Background(), loginResult.RefreshToken); err == nil {
		t.Error("login refresh token should be revoked after logout-all")
	}
}

func TestLogoutAllHandler_NoCookieReturns401(t *testing.T) {
	svc := newTestService(t)
	handler := NewHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout-all", nil)
	rec := httptest.NewRecorder()

	handler.LogoutAll(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
}

func findCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}
