package events

import (
	"context"
	"net/http"
)

// OriginHeader identifies the browser tab that made a request, so the stream
// can tell "someone else changed the list" from the echo of your own edit.
const OriginHeader = "X-Client-Id"

const maxOriginLen = 64

type originKey struct{}

// OriginMiddleware copies the client id header into the request context. It
// deliberately passes the ResponseWriter through untouched so streaming
// handlers further down can still flush.
func OriginMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := r.Header.Get(OriginHeader); id != "" && len(id) <= maxOriginLen {
			r = r.WithContext(ContextWithOrigin(r.Context(), id))
		}
		next.ServeHTTP(w, r)
	})
}

func ContextWithOrigin(ctx context.Context, origin string) context.Context {
	return context.WithValue(ctx, originKey{}, origin)
}

func OriginFromContext(ctx context.Context) string {
	origin, _ := ctx.Value(originKey{}).(string)
	return origin
}
