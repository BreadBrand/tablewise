package events

import (
	"context"
	"net/http"
)

const OriginHeader = "X-Client-Id"

const maxOriginLen = 64

type originKey struct{}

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
