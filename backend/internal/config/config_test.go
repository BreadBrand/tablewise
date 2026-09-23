package config

import "testing"

func TestLoad_JudgeDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SIGNING_SECRET", "secret")
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("JUDGE_ENABLED", "")
	t.Setenv("JUDGE_MODEL", "")
	t.Setenv("JUDGE_DAILY_CALL_LIMIT", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.JudgeEnabled != true {
		t.Errorf("JudgeEnabled = %v, want true (default)", cfg.JudgeEnabled)
	}
	if cfg.JudgeModel != "claude-sonnet-5" {
		t.Errorf("JudgeModel = %q, want default model id", cfg.JudgeModel)
	}
	if cfg.JudgeDailyCallLimit != 200 {
		t.Errorf("JudgeDailyCallLimit = %d, want 200", cfg.JudgeDailyCallLimit)
	}
}

func TestLoad_JudgeEnabledFalseWinsOverAKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SIGNING_SECRET", "secret")
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-test")
	t.Setenv("JUDGE_ENABLED", "false")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.JudgeEnabled {
		t.Error("JudgeEnabled = true, want false: JUDGE_ENABLED=false must win over a present key")
	}
	if cfg.AnthropicAPIKey != "sk-ant-test" {
		t.Errorf("AnthropicAPIKey = %q, want it loaded regardless of JUDGE_ENABLED", cfg.AnthropicAPIKey)
	}
}

func TestLoad_InvalidJudgeDailyCallLimit(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SIGNING_SECRET", "secret")
	t.Setenv("JUDGE_DAILY_CALL_LIMIT", "not-a-number")

	if _, err := Load(); err == nil {
		t.Error("Load: want an error for a non-numeric JUDGE_DAILY_CALL_LIMIT")
	}
}
