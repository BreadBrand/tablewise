package household

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"tablewise/backend/internal/auth"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type memberResponse struct {
	UserID string `json:"userId"`
	Email  string `json:"email"`
}

type inviteResponse struct {
	ID            string `json:"id"`
	InvitingEmail string `json:"invitingEmail"`
	InvitedEmail  string `json:"invitedEmail"`
	Status        string `json:"status"`
}

func toInviteResponse(inv Invite) inviteResponse {
	return inviteResponse{
		ID:            inv.ID.String(),
		InvitingEmail: inv.InvitingEmail,
		InvitedEmail:  inv.InvitedEmail,
		Status:        inv.Status,
	}
}

func (h *Handler) Members(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	members, err := h.svc.Members(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}

	responses := make([]memberResponse, len(members))
	for i, m := range members {
		responses[i] = memberResponse{UserID: m.UserID.String(), Email: m.Email}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"members": responses})
}

type sendInviteRequest struct {
	Email string `json:"email"`
}

func (h *Handler) SendInvite(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	var req sendInviteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	invite, err := h.svc.Invite(r.Context(), userID, req.Email)
	if err != nil {
		writeHouseholdError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toInviteResponse(invite))
}

func (h *Handler) ListInvites(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	sent, received, err := h.svc.ListInvites(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}

	sentResponses := make([]inviteResponse, len(sent))
	for i, inv := range sent {
		sentResponses[i] = toInviteResponse(inv)
	}
	receivedResponses := make([]inviteResponse, len(received))
	for i, inv := range received {
		receivedResponses[i] = toInviteResponse(inv)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"sent": sentResponses, "received": receivedResponses})
}

func (h *Handler) Accept(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	inviteID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "invite not found")
		return
	}

	invite, err := h.svc.Accept(r.Context(), userID, inviteID)
	if err != nil {
		writeHouseholdError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toInviteResponse(invite))
}

func (h *Handler) Decline(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	inviteID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "invite not found")
		return
	}

	if err := h.svc.Decline(r.Context(), userID, inviteID); err != nil {
		writeHouseholdError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	inviteID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "invite not found")
		return
	}

	if err := h.svc.Cancel(r.Context(), userID, inviteID); err != nil {
		writeHouseholdError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Leave(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	if err := h.svc.Leave(r.Context(), userID); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeHouseholdError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
	}
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	resp := errorResponse{}
	resp.Error.Code = code
	resp.Error.Message = message
	writeJSON(w, status, resp)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
