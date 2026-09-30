package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSignupHandler_ValidRequestReturns201WithAccessTokenAndSetsRefreshCookie(t *testing.T) {
	svc := newTestService(t)
	email := uniqueEmail(t)
	cleanupUser(t, svc, email)

	handler := NewHandler(svc)
	body, _ := json.Marshal(map[string]string{"email": email, "password": "correct-horse-battery-staple"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.Signup(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var resp struct {
		AccessToken string `json:"accessToken"`
		User        struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v; body = %s", err, rec.Body.String())
	}
	if resp.AccessToken == "" {
		t.Error("accessToken is empty")
	}
	if resp.User.Email != email {
		t.Errorf("user.email = %q, want %q", resp.User.Email, email)
	}

	cookies := rec.Result().Cookies()
	var refreshCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == RefreshCookieName {
			refreshCookie = c
		}
	}
	if refreshCookie == nil {
		t.Fatal("refresh token cookie was not set")
	}
	if !refreshCookie.HttpOnly {
		t.Error("refresh cookie is not HttpOnly")
	}
	if refreshCookie.Value == "" {
		t.Error("refresh cookie value is empty")
	}
}

func TestSignupHandler_DuplicateEmailReturns409(t *testing.T) {
	svc := newTestService(t)
	email := uniqueEmail(t)
	cleanupUser(t, svc, email)

	handler := NewHandler(svc)
	body, _ := json.Marshal(map[string]string{"email": email, "password": "correct-horse-battery-staple"})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.Signup(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("first signup status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", bytes.NewReader(body))
	rec2 := httptest.NewRecorder()
	handler.Signup(rec2, req2)

	if rec2.Code != http.StatusConflict {
		t.Fatalf("second signup status = %d, want %d; body = %s", rec2.Code, http.StatusConflict, rec2.Body.String())
	}

	var errResp struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("decoding error response: %v", err)
	}
	if errResp.Error.Code == "" || errResp.Error.Message == "" {
		t.Errorf("error response missing code/message: %+v", errResp)
	}
}

func TestSignupHandler_InvalidBodyReturns400(t *testing.T) {
	svc := newTestService(t)
	handler := NewHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", bytes.NewReader([]byte("not json")))
	rec := httptest.NewRecorder()
	handler.Signup(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestSignupHandler_ShortPasswordReturns400(t *testing.T) {
	svc := newTestService(t)
	handler := NewHandler(svc)

	body, _ := json.Marshal(map[string]string{"email": uniqueEmail(t), "password": "short"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.Signup(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestSignupHandler_TooLongPasswordReturns400WithItsOwnCode(t *testing.T) {
	handler := NewHandler(newTestService(t))

	body, _ := json.Marshal(map[string]string{"email": uniqueEmail(t), "password": strings.Repeat("a", maxPasswordBytes+1)})
	rec := httptest.NewRecorder()
	handler.Signup(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/signup", bytes.NewReader(body)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"password_too_long"`) {
		t.Errorf("body = %s, want code password_too_long", rec.Body.String())
	}
}
