package main

import (
	"context"
	"log"
	"net/http"

	"github.com/joho/godotenv"

	"tablewise/backend/internal/auth"
	"tablewise/backend/internal/config"
	"tablewise/backend/internal/db"
	"tablewise/backend/internal/grocery"
	"tablewise/backend/internal/household"
	"tablewise/backend/internal/httpapi"
	"tablewise/backend/internal/plans"
	"tablewise/backend/internal/recipes"
)

func main() {
	_ = godotenv.Load("../.env", ".env")

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("loading config: %v", err)
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connecting to database: %v", err)
	}
	defer pool.Close()

	authService := auth.NewService(pool, cfg.JWTSigningSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	authHandler := auth.NewHandler(authService, auth.WithSecureCookies(cfg.IsProduction()))

	recipesService := recipes.NewService(pool)
	recipesHandler := recipes.NewHandler(recipesService)

	plansService := plans.NewService(pool)
	plansHandler := plans.NewHandler(plansService)

	groceryService := grocery.NewService(pool)
	groceryHandler := grocery.NewHandler(groceryService)

	householdService := household.NewService(pool)
	householdHandler := household.NewHandler(householdService)

	router := httpapi.NewRouter(cfg.JWTSigningSecret, cfg.FrontendOrigin, authHandler, recipesHandler, plansHandler, groceryHandler, householdHandler)

	addr := ":" + cfg.Port
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, router); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}
