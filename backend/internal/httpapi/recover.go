package httpapi

import (
	"log"
	"net/http"
	"runtime/debug"

	"tablewise/backend/internal/auth"
)

// withRecover turns a handler panic into a logged 500 JSON response. Without
// it net/http drops the connection with no body, which the client sees as a
// network failure. It deliberately does not wrap the ResponseWriter, so SSE
// streaming keeps its http.Flusher.
func withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
			log.Printf("panic: %s %s: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack())
			auth.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		}()
		next.ServeHTTP(w, r)
	})
}
