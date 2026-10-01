package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

const RefreshCookieName = "refresh_token"

type Handler struct {
	svc           *Service
	secureCookies bool
}

type HandlerOption func(*Handler)

// WithSecureCookies controls the refresh cookie's Secure flag. Defaults to
// true (production-safe); pass false only for local dev over plain
// http://localhost, where a Secure cookie is silently dropped by some
// browsers.
func WithSecureCookies(secure bool) HandlerOption {
	return func(h *Handler) { h.secureCookies = secure }
}

func NewHandler(svc *Service, opts ...HandlerOption) *Handler {
	h := &Handler{svc: svc, secureCookies: true}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type authResponse struct {
	AccessToken string       `json:"accessToken"`
	User        userResponse `json:"user"`
}

type accessTokenResponse struct {
	AccessToken string `json:"accessToken"`
}

func (h *Handler) Signup(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	result, err := h.svc.Signup(r.Context(), req.Email, req.Password, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidEmail):
			WriteError(w, http.StatusBadRequest, "invalid_email", err.Error())
		case errors.Is(err, ErrPasswordTooShort):
			WriteError(w, http.StatusBadRequest, "password_too_short", err.Error())
		case errors.Is(err, ErrPasswordTooLong):
			WriteError(w, http.StatusBadRequest, "password_too_long", err.Error())
		case errors.Is(err, ErrEmailTaken):
			WriteError(w, http.StatusConflict, "email_taken", err.Error())
		default:
			WriteInternalError(w, r, err)
		}
		return
	}

	h.setRefreshCookie(w, result.RefreshToken, result.RefreshTokenExpiresAt)
	WriteJSON(w, http.StatusCreated, authResponse{
		AccessToken: result.AccessToken,
		User: userResponse{
			ID:    result.User.ID.String(),
			Email: result.User.Email,
		},
	})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	result, err := h.svc.Login(r.Context(), req.Email, req.Password, r.UserAgent())
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			WriteError(w, http.StatusUnauthorized, "invalid_credentials", err.Error())
			return
		}
		WriteInternalError(w, r, err)
		return
	}

	h.setRefreshCookie(w, result.RefreshToken, result.RefreshTokenExpiresAt)
	WriteJSON(w, http.StatusOK, authResponse{
		AccessToken: result.AccessToken,
		User: userResponse{
			ID:    result.User.ID.String(),
			Email: result.User.Email,
		},
	})
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(RefreshCookieName)
	if err != nil {
		WriteError(w, http.StatusUnauthorized, "missing_refresh_token", "no refresh token cookie present")
		return
	}

	accessToken, err := h.svc.RefreshAccessToken(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, ErrRefreshTokenInvalid) {
			WriteError(w, http.StatusUnauthorized, "invalid_refresh_token", err.Error())
			return
		}
		WriteInternalError(w, r, err)
		return
	}

	WriteJSON(w, http.StatusOK, accessTokenResponse{AccessToken: accessToken})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(RefreshCookieName); err == nil {
		if err := h.svc.Logout(r.Context(), cookie.Value); err != nil {
			WriteInternalError(w, r, err)
			return
		}
	}

	h.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(RefreshCookieName)
	if err != nil {
		WriteError(w, http.StatusUnauthorized, "missing_refresh_token", "no refresh token cookie present")
		return
	}

	if err := h.svc.LogoutAll(r.Context(), cookie.Value); err != nil {
		if errors.Is(err, ErrRefreshTokenInvalid) {
			WriteError(w, http.StatusUnauthorized, "invalid_refresh_token", err.Error())
			return
		}
		WriteInternalError(w, r, err)
		return
	}

	h.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setRefreshCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

type deleteAccountBody struct {
	Password string `json:"password"`
}

// DeleteAccount permanently deletes the caller's account. A wrong password is
// 403, not 401: the frontend treats every 401 as an expired session and would
// refresh and retry instead of showing the error.
func (h *Handler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := RequireUserID(w, r)
	if !ok {
		return
	}

	var req deleteAccountBody
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	if err := h.svc.DeleteAccount(r.Context(), userID, req.Password); err != nil {
		switch {
		case errors.Is(err, ErrInvalidPassword):
			WriteError(w, http.StatusForbidden, "invalid_password", err.Error())
		case errors.Is(err, ErrUserNotFound):
			h.clearRefreshCookie(w)
			WriteError(w, http.StatusNotFound, "not_found", err.Error())
		default:
			WriteInternalError(w, r, err)
		}
		return
	}

	h.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}
