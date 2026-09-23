package judge

import (
	"encoding/json"
	"net/http"
)

type Handler struct {
	tracker *StatusTracker
}

func NewHandler(tracker *StatusTracker) *Handler {
	return &Handler{tracker: tracker}
}

// Status reports whether automatic merging is currently able to make judge
// calls, for the Settings page's status line.
func (h *Handler) Status(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("content-type", "application/json")
	json.NewEncoder(w).Encode(h.tracker.Status())
}
