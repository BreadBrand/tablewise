// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port             string
	DatabaseURL      string
	JWTSigningSecret []byte
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration
	FrontendOrigin   string
	// Environment is "development" or "production". Controls whether
	// cookies are marked Secure — a Secure cookie is dropped by browsers
	// over plain http://localhost in local dev.
	Environment string
	// AnthropicAPIKey turns the judge on; JudgeEnabled=false is a kill switch
	// that wins over a present key. See docs/superpowers/specs/2026-09-21-ingredient-identity-judge-design.md.
	AnthropicAPIKey     string
	JudgeEnabled        bool
	JudgeModel          string
	JudgeDailyCallLimit int
}

func (c Config) IsProduction() bool {
	return c.Environment == "production"
}

func Load() (Config, error) {
	cfg := Config{
		Port:           getEnv("PORT", "8080"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		FrontendOrigin: getEnv("FRONTEND_ORIGIN", "http://localhost:5173"),
		Environment:    getEnv("ENVIRONMENT", "development"),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	secret := os.Getenv("JWT_SIGNING_SECRET")
	if secret == "" {
		return Config{}, fmt.Errorf("JWT_SIGNING_SECRET is required")
	}
	cfg.JWTSigningSecret = []byte(secret)

	accessTTL, err := time.ParseDuration(getEnv("ACCESS_TOKEN_TTL", "15m"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid ACCESS_TOKEN_TTL: %w", err)
	}
	cfg.AccessTokenTTL = accessTTL

	refreshTTL, err := time.ParseDuration(getEnv("REFRESH_TOKEN_TTL", "720h"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid REFRESH_TOKEN_TTL: %w", err)
	}
	cfg.RefreshTokenTTL = refreshTTL

	cfg.AnthropicAPIKey = os.Getenv("ANTHROPIC_API_KEY")
	cfg.JudgeEnabled = getEnv("JUDGE_ENABLED", "true") == "true"
	cfg.JudgeModel = getEnv("JUDGE_MODEL", "claude-sonnet-5")

	limitStr := getEnv("JUDGE_DAILY_CALL_LIMIT", "200")
	limit, err := strconv.Atoi(limitStr)
	if err != nil {
		return Config{}, fmt.Errorf("invalid JUDGE_DAILY_CALL_LIMIT: %w", err)
	}
	cfg.JudgeDailyCallLimit = limit

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
