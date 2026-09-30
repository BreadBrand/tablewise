package auth

import (
	"bytes"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteInternalError_LogsTheCauseAndHidesItFromTheClient(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/recipes", nil)
	WriteInternalError(rec, req, errors.New("connection refused by db"))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "connection refused") {
		t.Errorf("response body leaked the internal error: %s", rec.Body.String())
	}
	logged := buf.String()
	for _, want := range []string{"GET", "/api/v1/recipes", "connection refused by db"} {
		if !strings.Contains(logged, want) {
			t.Errorf("log %q is missing %q", logged, want)
		}
	}
}
