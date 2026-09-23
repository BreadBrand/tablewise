package auth

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
)

// WriteJSON writes v as the response body with the given status code.
func WriteJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// WriteError writes a {"error": {"code", "message"}} JSON body with the
// given status code.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	resp := errorResponse{}
	resp.Error.Code = code
	resp.Error.Message = message
	WriteJSON(w, status, resp)
}

// RequireUserID extracts the authenticated caller's id from the request
// context, writing a 401 response and returning false if it's missing.
// Every route this is called from is already wrapped by RequireAuth
// middleware, which sets the id before the handler ever runs and returns
// its own 401 otherwise -- this is a defensive second check, not the
// primary enforcement, kept so a handler never proceeds without one.
func RequireUserID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		WriteError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return uuid.UUID{}, false
	}
	return userID, true
}
