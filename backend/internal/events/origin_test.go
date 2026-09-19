package events

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func originSeenBy(t *testing.T, header string, set bool) string {
	t.Helper()
	var got string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = OriginFromContext(r.Context())
	})
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	if set {
		req.Header.Set(OriginHeader, header)
	}
	OriginMiddleware(next).ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestOriginMiddleware_CopiesClientIdIntoContext(t *testing.T) {
	if got := originSeenBy(t, "tab-abc", true); got != "tab-abc" {
		t.Errorf("origin = %q, want tab-abc", got)
	}
}

func TestOriginMiddleware_MissingHeaderMeansEmptyOrigin(t *testing.T) {
	if got := originSeenBy(t, "", false); got != "" {
		t.Errorf("origin = %q, want empty", got)
	}
}

func TestOriginMiddleware_DropsOverlongValues(t *testing.T) {
	if got := originSeenBy(t, strings.Repeat("a", 65), true); got != "" {
		t.Errorf("origin = %q, want empty for a value over 64 bytes", got)
	}
}
