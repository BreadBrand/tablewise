package judge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandler_Status_ReturnsTheTrackerState(t *testing.T) {
	tracker := NewStatusTracker(true, 10)
	h := NewHandler(tracker)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/judge/status", nil)
	w := httptest.NewRecorder()
	h.Status(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var got Status
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !got.Enabled || !got.Healthy {
		t.Errorf("got %+v, want enabled and healthy", got)
	}
}
