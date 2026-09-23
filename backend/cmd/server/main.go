package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/joho/godotenv"

	"tablewise/backend/internal/auth"
	"tablewise/backend/internal/config"
	"tablewise/backend/internal/db"
	"tablewise/backend/internal/events"
	"tablewise/backend/internal/grocery"
	"tablewise/backend/internal/household"
	"tablewise/backend/internal/httpapi"
	"tablewise/backend/internal/identity"
	"tablewise/backend/internal/judge"
	"tablewise/backend/internal/plans"
	"tablewise/backend/internal/recipes"
)

func main() {
	backfillIdentity := flag.Bool("backfill-identity", false, "write rules verdicts for the existing ingredient catalogue, then exit")
	flag.Parse()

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

	if *backfillIdentity {
		result, err := identity.BackfillRules(ctx, pool)
		if err != nil {
			log.Fatalf("identity backfill: %v", err)
		}
		log.Printf("identity backfill: looked at %d ingredients; %d groups share a name once prep is removed; wrote %d verdict rows",
			result.Ingredients, result.Groups, result.Verdicts)

		if cfg.JudgeEnabled && cfg.AnthropicAPIKey != "" {
			j := judge.NewAnthropicJudge(cfg.AnthropicAPIKey, cfg.JudgeModel)
			tracker := judge.NewStatusTracker(true, cfg.JudgeDailyCallLimit)
			jResult, err := judge.BackfillJudge(ctx, pool, j, tracker, cfg.JudgeModel)
			if err != nil {
				log.Fatalf("judge backfill: %v", err)
			}
			log.Printf("judge backfill: considered %d similar pair(s); wrote %d verdict row(s)",
				jResult.PairsConsidered, jResult.VerdictsWritten)
		} else {
			log.Printf("judge backfill: skipped (no ANTHROPIC_API_KEY or JUDGE_ENABLED=false)")
		}
		return
	}

	eventsHub := events.NewHub()
	streamTickets := events.NewTicketStore(30 * time.Second)

	authService := auth.NewService(pool, cfg.JWTSigningSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	authHandler := auth.NewHandler(authService, auth.WithSecureCookies(cfg.IsProduction()))

	recipesService := recipes.NewService(pool)
	recipesHandler := recipes.NewHandler(recipesService)

	plansService := plans.NewService(pool)
	plansHandler := plans.NewHandler(plansService)

	groceryService := grocery.NewService(pool).WithNotifier(eventsHub)
	groceryHandler := grocery.NewHandler(groceryService)

	householdService := household.NewService(pool).WithDisconnector(eventsHub)
	householdHandler := household.NewHandler(householdService)

	eventsHandler := events.NewHandler(eventsHub, streamTickets, householdService, events.DefaultConfig())

	judgeTracker := judge.NewStatusTracker(cfg.JudgeEnabled && cfg.AnthropicAPIKey != "", cfg.JudgeDailyCallLimit)
	judgeHandler := judge.NewHandler(judgeTracker)
	if cfg.JudgeEnabled && cfg.AnthropicAPIKey != "" {
		anthropicJudge := judge.NewAnthropicJudge(cfg.AnthropicAPIKey, cfg.JudgeModel)
		pipeline := judge.NewPipeline(pool, anthropicJudge, judgeTracker, cfg.JudgeModel, groceryService)
		pipeline.Start(ctx)
		recipesService.WithIdentityQueue(pipeline)
	}

	router := httpapi.NewRouter(cfg.JWTSigningSecret, cfg.FrontendOrigin, authHandler, recipesHandler, plansHandler, groceryHandler, householdHandler, eventsHandler, judgeHandler)

	addr := ":" + cfg.Port
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, router); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}
