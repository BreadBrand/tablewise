// Package httpapi wires feature handlers into the top-level HTTP mux.
package httpapi

import (
	"net/http"

	"tablewise/backend/internal/auth"
	"tablewise/backend/internal/recipes"
)

func NewRouter(jwtSecret []byte, authHandler *auth.Handler, recipesHandler *recipes.Handler) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/v1/auth/signup", authHandler.Signup)
	mux.HandleFunc("POST /api/v1/auth/login", authHandler.Login)
	mux.HandleFunc("POST /api/v1/auth/refresh", authHandler.Refresh)
	mux.HandleFunc("POST /api/v1/auth/logout", authHandler.Logout)
	mux.HandleFunc("POST /api/v1/auth/logout-all", authHandler.LogoutAll)

	requireAuth := auth.RequireAuth(jwtSecret)
	mux.Handle("POST /api/v1/recipes", requireAuth(http.HandlerFunc(recipesHandler.Create)))
	mux.Handle("GET /api/v1/recipes", requireAuth(http.HandlerFunc(recipesHandler.List)))
	mux.Handle("GET /api/v1/recipes/{id}", requireAuth(http.HandlerFunc(recipesHandler.Get)))
	mux.Handle("PUT /api/v1/recipes/{id}", requireAuth(http.HandlerFunc(recipesHandler.Update)))
	mux.Handle("DELETE /api/v1/recipes/{id}", requireAuth(http.HandlerFunc(recipesHandler.Delete)))

	return mux
}
