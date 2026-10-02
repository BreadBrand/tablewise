package judge

import (
	"net/http"

	"tablewise/backend/internal/auth"
)

type Handler struct {
	tracker *StatusTracker
}

func NewHandler(tracker *StatusTracker) *Handler {
	return &Handler{tracker: tracker}
}

func (h *Handler) Status(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, http.StatusOK, h.tracker.Status())
}
