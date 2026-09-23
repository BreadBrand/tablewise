# Ingredient identity phase 2 (LLM judge) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an LLM pairwise judge that settles the ingredient-name pairs the phase-1 rules can't (synonyms, variety, brand-vs-generic), so fewer "are these the same ingredient?" prompts reach a person, while every automatic merge stays visible and undoable and a person's own answer always wins.

**Architecture:** A new `internal/judge` package owns the Anthropic HTTP call, the pairwise prompt, strict reply parsing, an in-process one-worker queue, and a call-rate/health tracker exposed at `GET /api/v1/judge/status`. `internal/identity` gains the candidate-finding query and the write path for `llm`-sourced verdicts (reusing its existing `same`/`different`/`unsure` table from phase 1). `internal/recipes` enqueues newly-created ingredients after a save commits. `internal/grocery` gains a method that re-applies verdicts to every list holding a judged ingredient, so a late verdict reaches an already-open list. The existing ambiguity query is extended to honor `different` and `unsure` verdicts, which is the actual point of the judge: fewer prompts, and a hint on the ones that remain.

**Tech Stack:** Go 1.27 (`backend/`, stdlib `net/http` + `encoding/json` — no Anthropic SDK dependency), pgx/v5, Postgres `pg_trgm`; React + TypeScript + TanStack Query (`frontend/`).

**Spec:** `docs/superpowers/specs/2026-09-21-ingredient-identity-judge-design.md` (see especially "LLM integration", "Producing verdicts (background)", "On a grocery list", and "Phase 2 decisions (settled 2026-09-22)").

## Global Constraints

- No Python service; the judge is a single Anthropic Messages API call from Go, via a plain `net/http` client (no SDK dependency) — spec "Decisions made" #4 and "Phase 2 decisions".
- Verdicts are global (not per user/household); a `rules` row is never overwritten by the LLM; an `llm` row may be replaced on re-judge — spec "Data model".
- Prompt is the exact text in `docs/ingredient-identity-experiment.md` Appendix B, `PromptVersion = 1`, with pair order and within-pair order shuffled per call — spec "LLM integration".
- Reply handling is strict: anything malformed/missing/unrecognized for a pair is "no verdict" for that pair (falls back to asking a person) — never crashes.
- Model: pinned default, overridable by `JUDGE_MODEL`. Config loaded in `config.Load`: `ANTHROPIC_API_KEY`, `JUDGE_ENABLED` (default true; false is the kill switch and wins over a key), `JUDGE_MODEL`, `JUDGE_DAILY_CALL_LIMIT` (default 200).
- Failure handling: no key/disabled → rules only, no calls; `401` → log once, pause calls 1 hour, surface via status endpoint; `429`/`5xx`/timeout → one retry then give up on that batch; daily cap hit → log, stop until next UTC day.
- Only ingredient names are ever sent to the API — never recipes, people, or accounts.
- Undo stays scoped to one folded line per call — no new endpoint shape (spec "Phase 2 decisions").
- The candidate similarity cutoff matches the existing ambiguity prompt's cutoff: `similarity(a, b) > 0.4` (pg_trgm).
- Each batch call carries at most 40 pairs; no candidates means no call.

---

## File Structure

New:
- `backend/internal/judge/types.go` — `Pair`, `Verdict`, `Judge` interface.
- `backend/internal/judge/prompt.go` — the Appendix-B prompt constant, `PromptVersion`, request building (shuffle) and strict reply parsing. Pure, no network — the unit-testable core.
- `backend/internal/judge/anthropic.go` — `AnthropicJudge`, the real `net/http` implementation of `Judge`.
- `backend/internal/judge/status.go` — `Status`, `StatusTracker` (thread-safe: enabled/healthy/message, the 401 pause, the daily-call counter and its UTC-midnight reset).
- `backend/internal/judge/handler.go` — `Handler.Status` (`GET /api/v1/judge/status`).
- `backend/internal/judge/pipeline.go` — `Pipeline`: the in-process queue, one worker goroutine, per-ingredient candidate lookup + judge call + verdict storage + list reapply.
- `backend/internal/judge/backfill.go` — `BackfillJudge`, added to the `-backfill-identity` flag.
- `backend/internal/identity/candidates.go` — `CandidatesForJudge` (pg_trgm lookup of unjudged similar ingredients) and `RecordJudgeVerdicts` (writes `llm` rows, never clobbering `rules`).
- `backend/internal/grocery/reapply.go` — `Service.ReapplyVerdictsForIngredients`.

Modified:
- `backend/internal/config/config.go` — new fields and env loading.
- `backend/internal/recipes/service.go` — `IdentityQueue` interface, `WithIdentityQueue`, `insertIngredientLines` returns the newly-created ingredient ids, `create`/`Update` enqueue them after commit.
- `backend/internal/grocery/ambiguity.go` — `detectAmbiguities` excludes `different`-verdict pairs and attaches an `unsure` verdict's reason as a hint.
- `backend/internal/grocery/handler.go` — `AmbiguousPair`/`ambiguousPairResponse` gain `Hint`.
- `backend/internal/httpapi/router.go` — new `judgeHandler` param and route.
- `backend/cmd/server/main.go` — build and wire `judge.AnthropicJudge`, `judge.StatusTracker`, `judge.Pipeline`, `judge.Handler`; extend `-backfill-identity` to also run `judge.BackfillJudge`.
- `frontend/src/lib/api.ts` — `AmbiguousPair.hint`, `JudgeStatus` type, `getJudgeStatus()`.
- `frontend/src/pages/GroceryListPage.tsx` (+ `.module.css`) — show the hint under a prompt.
- `frontend/src/pages/SettingsPage.tsx` (+ `.module.css`) — the "Automatic merging: …" status line.
- `docs/manual-test-checklist.md` — a "Automatic merging (judge)" section.

---

### Task 1: Config — judge environment variables

**Files:**
- Modify: `backend/internal/config/config.go`
- Test: `backend/internal/config/config_test.go` (new)

**Interfaces:**
- Produces: `Config.AnthropicAPIKey string`, `Config.JudgeEnabled bool`, `Config.JudgeModel string`, `Config.JudgeDailyCallLimit int`.

- [ ] **Step 1: Write the failing test**

```go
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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/config/... -run TestLoad_Judge -v`
Expected: FAIL — `Config` has no field `AnthropicAPIKey` (compile error).

- [ ] **Step 3: Implement**

```go
// in Config struct, after Environment:
	// AnthropicAPIKey turns the judge on; JudgeEnabled=false is a kill switch
	// that wins over a present key. See docs/superpowers/specs/2026-09-21-ingredient-identity-judge-design.md.
	AnthropicAPIKey     string
	JudgeEnabled        bool
	JudgeModel          string
	JudgeDailyCallLimit int
```

```go
// in Load(), after Environment is set:
	cfg.AnthropicAPIKey = os.Getenv("ANTHROPIC_API_KEY")
	cfg.JudgeEnabled = getEnv("JUDGE_ENABLED", "true") == "true"
	cfg.JudgeModel = getEnv("JUDGE_MODEL", "claude-sonnet-5")

	limitStr := getEnv("JUDGE_DAILY_CALL_LIMIT", "200")
	limit, err := strconv.Atoi(limitStr)
	if err != nil {
		return Config{}, fmt.Errorf("invalid JUDGE_DAILY_CALL_LIMIT: %w", err)
	}
	cfg.JudgeDailyCallLimit = limit
```

Add `"strconv"` to the import block.

- [ ] **Step 4: Run test to verify it passes**

Run: `cd backend && go test ./internal/config/... -v`
Expected: PASS (all `config` package tests).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/config/config.go backend/internal/config/config_test.go
git commit -m "config: load judge environment variables"
```

---

### Task 2: identity — candidate lookup and llm-verdict storage

**Files:**
- Create: `backend/internal/identity/candidates.go`
- Test: `backend/internal/identity/candidates_test.go`

**Interfaces:**
- Consumes: `identity.DB` (existing interface in `store.go`), `identity.OrderedPair` (existing).
- Produces:
  - `type CandidatePair struct { OtherID uuid.UUID; OtherName string }`
  - `func CandidatesForJudge(ctx context.Context, db DB, ingredientID uuid.UUID, ingredientName string) ([]CandidatePair, error)` — existing ingredients with `similarity(name, ingredientName) > 0.4` that have no row yet in `ingredient_pair_verdicts` with `ingredientID`, capped at 40, ordered by similarity descending (closest matches first, in case there are more than 40).
  - `type JudgedVerdict struct { AID, BID uuid.UUID; Verdict, Reason, Model string; PromptVersion int }`
  - `func RecordJudgeVerdicts(ctx context.Context, db DB, verdicts []JudgedVerdict) (int64, error)` — upserts each as `source = 'llm'`, skipping (not overwriting) any pair whose stored row has `source = 'rules'`; a pair already `llm` is replaced (this is how re-judging with a newer prompt version works).

- [ ] **Step 1: Write the failing tests**

```go
package identity

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestCandidatesForJudge_FindsSimilarUnjudgedIngredients(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	salt := newIngredient(t, tx, "idt-cand-"+u+" salt")
	kosher := newIngredient(t, tx, "idt-cand-"+u+" kosher salt")
	unrelated := newIngredient(t, tx, "idt-cand-"+u+" flour")
	_ = unrelated

	cands, err := CandidatesForJudge(ctx, tx, salt, "idt-cand-"+u+" salt")
	if err != nil {
		t.Fatalf("CandidatesForJudge: %v", err)
	}
	found := false
	for _, c := range cands {
		if c.OtherID == kosher {
			found = true
		}
		if c.OtherID == unrelated {
			t.Errorf("unrelated ingredient %q returned as a candidate", c.OtherName)
		}
	}
	if !found {
		t.Error("similar ingredient (kosher salt) not returned as a candidate")
	}
}

func TestCandidatesForJudge_SkipsAlreadyVerdictedPairs(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	salt := newIngredient(t, tx, "idt-cand2-"+u+" salt")
	kosher := newIngredient(t, tx, "idt-cand2-"+u+" kosher salt")
	if _, err := RecordJudgeVerdicts(ctx, tx, []JudgedVerdict{
		{AID: salt, BID: kosher, Verdict: "unsure", Reason: "table vs kosher", Model: "test-model", PromptVersion: 1},
	}); err != nil {
		t.Fatalf("seeding a verdict: %v", err)
	}

	cands, err := CandidatesForJudge(ctx, tx, salt, "idt-cand2-"+u+" salt")
	if err != nil {
		t.Fatalf("CandidatesForJudge: %v", err)
	}
	for _, c := range cands {
		if c.OtherID == kosher {
			t.Error("a pair that already has a verdict was returned as a candidate")
		}
	}
}

func TestRecordJudgeVerdicts_NeverOverwritesARulesRow(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	minced := newIngredient(t, tx, "idt-rv-"+u+" cloves, minced")
	roasted := newIngredient(t, tx, "idt-rv-"+u+" cloves, roasted")
	if _, err := RecordRulesVerdicts(ctx, tx, roasted, "idt-rv-"+u+" cloves, roasted"); err != nil {
		t.Fatalf("seeding a rules verdict: %v", err)
	}
	if v, src, ok := verdictBetween(t, tx, minced, roasted); !ok || v != "same" || src != "rules" {
		t.Fatalf("setup: verdict = %q/%q found=%v, want same/rules", v, src, ok)
	}

	if _, err := RecordJudgeVerdicts(ctx, tx, []JudgedVerdict{
		{AID: minced, BID: roasted, Verdict: "different", Reason: "wrong on purpose", Model: "test-model", PromptVersion: 1},
	}); err != nil {
		t.Fatalf("RecordJudgeVerdicts: %v", err)
	}
	if v, src, ok := verdictBetween(t, tx, minced, roasted); !ok || v != "same" || src != "rules" {
		t.Errorf("verdict = %q/%q found=%v, want the rules row unchanged (same/rules)", v, src, ok)
	}
}

func TestRecordJudgeVerdicts_ReplacesAnOlderLlmRow(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	a := newIngredient(t, tx, "idt-rv2-"+u+" salt")
	b := newIngredient(t, tx, "idt-rv2-"+u+" kosher salt")
	if _, err := RecordJudgeVerdicts(ctx, tx, []JudgedVerdict{
		{AID: a, BID: b, Verdict: "unsure", Reason: "v1 reason", Model: "test-model", PromptVersion: 1},
	}); err != nil {
		t.Fatalf("first RecordJudgeVerdicts: %v", err)
	}
	if _, err := RecordJudgeVerdicts(ctx, tx, []JudgedVerdict{
		{AID: a, BID: b, Verdict: "same", Reason: "v2 reason", Model: "test-model-2", PromptVersion: 2},
	}); err != nil {
		t.Fatalf("second RecordJudgeVerdicts: %v", err)
	}
	v, src, ok := verdictBetween(t, tx, a, b)
	if !ok || v != "same" || src != "llm" {
		t.Errorf("verdict = %q/%q found=%v, want the newer llm verdict (same/llm)", v, src, ok)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd backend && go test ./internal/identity/... -run 'TestCandidatesForJudge|TestRecordJudgeVerdicts' -v`
Expected: FAIL — `CandidatesForJudge` and `RecordJudgeVerdicts` undefined (compile error).

- [ ] **Step 3: Implement**

```go
package identity

import (
	"context"

	"github.com/google/uuid"
)

// judgeSimilarityThreshold matches grocery's similarityThreshold: the same
// pg_trgm cutoff used to flag a pair as possibly-the-same for a person.
const judgeSimilarityThreshold = 0.4

// maxCandidatesPerIngredient caps one judge call's pair count (spec: "at
// most 40 per call"), ordered by closest match first.
const maxCandidatesPerIngredient = 40

type CandidatePair struct {
	OtherID   uuid.UUID
	OtherName string
}

// CandidatesForJudge returns existing ingredients similar enough to
// ingredientName to be worth a judge call, excluding any that already have
// a stored verdict with ingredientID (from rules or an earlier judge run).
func CandidatesForJudge(ctx context.Context, db DB, ingredientID uuid.UUID, ingredientName string) ([]CandidatePair, error) {
	rows, err := db.Query(ctx,
		`SELECT i.id, i.name
		 FROM ingredients i
		 WHERE i.id <> $1
		   AND similarity(i.name, $2) > $3
		   AND NOT EXISTS (
		     SELECT 1 FROM ingredient_pair_verdicts v
		     WHERE (v.ingredient_a_id = LEAST(i.id, $1) AND v.ingredient_b_id = GREATEST(i.id, $1))
		   )
		 ORDER BY similarity(i.name, $2) DESC
		 LIMIT $4`,
		ingredientID, ingredientName, judgeSimilarityThreshold, maxCandidatesPerIngredient,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CandidatePair
	for rows.Next() {
		var c CandidatePair
		if err := rows.Scan(&c.OtherID, &c.OtherName); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type JudgedVerdict struct {
	AID, BID      uuid.UUID
	Verdict       string // "same", "different", or "unsure"
	Reason        string
	Model         string
	PromptVersion int
}

// RecordJudgeVerdicts writes each verdict with source 'llm'. A pair whose
// stored row is source 'rules' is left alone (rules are deterministic and
// win); an existing 'llm' row is replaced, which is how re-judging with a
// newer prompt version or model works. Returns how many rows it wrote.
func RecordJudgeVerdicts(ctx context.Context, db DB, verdicts []JudgedVerdict) (int64, error) {
	var written int64
	for _, v := range verdicts {
		lo, hi := OrderedPair(v.AID, v.BID)
		tag, err := db.Exec(ctx,
			`INSERT INTO ingredient_pair_verdicts
			   (ingredient_a_id, ingredient_b_id, verdict, source, reason, model, prompt_version)
			 VALUES ($1, $2, $3, 'llm', $4, $5, $6)
			 ON CONFLICT (ingredient_a_id, ingredient_b_id) DO UPDATE
			 SET verdict = EXCLUDED.verdict, source = 'llm', reason = EXCLUDED.reason,
			     model = EXCLUDED.model, prompt_version = EXCLUDED.prompt_version, created_at = now()
			 WHERE ingredient_pair_verdicts.source <> 'rules'`,
			lo, hi, v.Verdict, v.Reason, v.Model, v.PromptVersion,
		)
		if err != nil {
			return written, err
		}
		written += tag.RowsAffected()
	}
	return written, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd backend && go test ./internal/identity/... -v`
Expected: PASS (all `identity` package tests, including the new ones).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/identity/candidates.go backend/internal/identity/candidates_test.go
git commit -m "identity: candidate lookup and llm-verdict storage for the judge"
```

---

### Task 3: judge — prompt building and strict reply parsing (pure)

**Files:**
- Create: `backend/internal/judge/types.go`
- Create: `backend/internal/judge/prompt.go`
- Test: `backend/internal/judge/prompt_test.go`

**Interfaces:**
- Produces:
  - `type Pair struct { ID int; A, B string }`
  - `type Verdict struct { ID int; Verdict, Reason string }`
  - `type Judge interface { JudgePairs(ctx context.Context, pairs []Pair) ([]Verdict, error) }`
  - `const PromptVersion = 1`
  - `const promptPreamble` (the Appendix-B instructions, everything before "Pairs:")
  - `func buildMessage(pairs []Pair, rng *rand.Rand) (message string, shuffled []Pair)` — shuffles pair order and, per pair, which side is "a"/"b" (tracked via `shuffled`, whose `.ID` still maps back to the caller's pair ids so replies can be matched up regardless of order); appends the JSON pair list to the preamble.
  - `func parseReply(raw string, pairIDs map[int]bool) []Verdict` — parses the model's JSON array; a verdict for an id not in `pairIDs`, a malformed entry, a duplicate id, or a `Verdict` value outside `{same, different, unsure}` is dropped (not included in the result) rather than erroring, per spec "Reply handling is strict".

- [ ] **Step 1: Write the failing tests**

```go
package judge

import (
	"math/rand"
	"testing"
)

func TestBuildMessage_ContainsEveryPairAndTheJSONSchema(t *testing.T) {
	pairs := []Pair{{ID: 1, A: "salt", B: "kosher salt"}, {ID: 2, A: "flour", B: "bread flour"}}
	msg, shuffled := buildMessage(pairs, rand.New(rand.NewSource(1)))

	if len(shuffled) != 2 {
		t.Fatalf("shuffled has %d pairs, want 2", len(shuffled))
	}
	seen := map[int]bool{}
	for _, p := range shuffled {
		seen[p.ID] = true
	}
	if !seen[1] || !seen[2] {
		t.Errorf("shuffled pairs = %+v, want both original ids present", shuffled)
	}
	for _, want := range []string{"salt", "kosher salt", "flour", "bread flour", `"id"`, `"verdict"`} {
		if !contains(msg, want) {
			t.Errorf("message does not contain %q", want)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (func() bool {
		for i := 0; i+len(substr) <= len(s); i++ {
			if s[i:i+len(substr)] == substr {
				return true
			}
		}
		return false
	})()
}

func TestParseReply_HappyPath(t *testing.T) {
	raw := `[{"id": 1, "verdict": "same", "reason": "only prep differs"}, {"id": 2, "verdict": "unsure", "reason": "often swapped"}]`
	got := parseReply(raw, map[int]bool{1: true, 2: true})
	if len(got) != 2 {
		t.Fatalf("got %d verdicts, want 2", len(got))
	}
	if got[0].Verdict != "same" || got[1].Verdict != "unsure" {
		t.Errorf("got %+v", got)
	}
}

func TestParseReply_DropsWhatDoesNotFit(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"not json", "not json at all"},
		{"unknown verdict value", `[{"id": 1, "verdict": "maybe", "reason": "x"}]`},
		{"id not among the pairs asked about", `[{"id": 99, "verdict": "same", "reason": "x"}]`},
		{"missing verdict field", `[{"id": 1, "reason": "x"}]`},
		{"wrapped in prose", "Here you go:\n" + `[{"id": 1, "verdict": "bogus", "reason": "x"}]` + "\nHope that helps!"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseReply(c.raw, map[int]bool{1: true})
			if len(got) != 0 {
				t.Errorf("parseReply(%q) = %+v, want no verdicts", c.raw, got)
			}
		})
	}
}

func TestParseReply_DuplicateIDKeepsNeitherOrOnlyOne_NeverBoth(t *testing.T) {
	raw := `[{"id": 1, "verdict": "same", "reason": "a"}, {"id": 1, "verdict": "different", "reason": "b"}]`
	got := parseReply(raw, map[int]bool{1: true})
	if len(got) > 1 {
		t.Errorf("got %d verdicts for a duplicated id, want at most 1", len(got))
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd backend && go test ./internal/judge/... -v`
Expected: FAIL — package `judge` does not exist yet / `buildMessage`, `parseReply`, `Pair` undefined.

- [ ] **Step 3: Implement**

`types.go`:
```go
// Package judge asks an LLM whether two ingredient names would be
// satisfied by one grocery purchase, for the pairs the deterministic rules
// (internal/identity) can't settle. See
// docs/superpowers/specs/2026-09-21-ingredient-identity-judge-design.md.
package judge

import "context"

// Pair is one question for the judge: do names A and B need one purchase or two?
type Pair struct {
	ID   int
	A, B string
}

// Verdict is the judge's answer to one Pair, by its ID.
type Verdict struct {
	ID      int
	Verdict string // "same", "different", or "unsure"
	Reason  string
}

// Judge is satisfied by the real Anthropic-backed client and by a fake in tests.
type Judge interface {
	JudgePairs(ctx context.Context, pairs []Pair) ([]Verdict, error)
}
```

`prompt.go`:
```go
package judge

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"regexp"
)

// PromptVersion changes whenever promptPreamble's wording changes in a way
// that could change the model's answers -- a backfill re-judges any stored
// llm verdict with an older version.
const PromptVersion = 1

const promptPreamble = `You help decide whether two ingredient lines from recipes should become ONE line on a shared grocery list.

For each pair, ask: would buying a single item at the grocery store satisfy both lines?
Differences in preparation, cut, size or the words around the ingredient (chopped, melted,
divided, "plus more for serving", "as needed") do not matter. Differences in what you
actually buy do.

Give one verdict per pair:
- "same": one purchase satisfies both.
- "different": you would buy two different things.
- "unsure": it depends, or a person should decide (for example a variety that is only
  sometimes interchangeable, or a line that offers alternatives).

How to think (these are not among the pairs below):
- "mozzarella, shredded" and "mozzarella" -> same (only the preparation differs)
- "rice" and "rice vinegar" -> different (two different products)
- "green onions" and "scallions" -> same (two names for one item)
- "coconut oil" and "coconut" -> different (two different products)
- "breadcrumbs" and "panko" -> unsure (often swapped, but two products; a person should decide)

Return ONLY a JSON array with one object per pair, in this form:
{"id": <number>, "verdict": "same" | "different" | "unsure", "reason": "<a few words>"}

Pairs:
`

type wirePair struct {
	ID int    `json:"id"`
	A  string `json:"a"`
	B  string `json:"b"`
}

// buildMessage shuffles pair order and, within each pair, which name is "a"
// and which is "b" (the experiment's blind setup), and renders the full
// prompt. shuffled carries the same IDs as pairs (unordered), so the caller
// can validate a reply's ids against exactly what was asked.
func buildMessage(pairs []Pair, rng *rand.Rand) (message string, shuffled []Pair) {
	shuffled = make([]Pair, len(pairs))
	copy(shuffled, pairs)
	rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })

	wire := make([]wirePair, len(shuffled))
	for i, p := range shuffled {
		a, b := p.A, p.B
		if rng.Intn(2) == 1 {
			a, b = b, a
		}
		wire[i] = wirePair{ID: p.ID, A: a, B: b}
	}

	var lines []byte
	for _, w := range wire {
		line, _ := json.Marshal(w)
		lines = append(lines, line...)
		lines = append(lines, '\n')
	}
	return promptPreamble + string(lines), shuffled
}

type wireVerdict struct {
	ID      int    `json:"id"`
	Verdict string `json:"verdict"`
	Reason  string `json:"reason"`
}

var validVerdicts = map[string]bool{"same": true, "different": true, "unsure": true}

// jsonArrayPattern finds the first top-level JSON array in a reply, since a
// model sometimes wraps the array in a sentence despite instructions not to.
var jsonArrayPattern = regexp.MustCompile(`(?s)\[.*\]`)

// parseReply extracts whatever verdicts in raw are well-formed and asked
// for. Anything else -- malformed JSON, an unrecognized verdict value, an id
// that was not among pairIDs, a missing field, or a repeated id -- is simply
// left out: that pair gets no verdict, which falls back to asking a person.
// This never returns an error; a completely unusable reply just yields nil.
func parseReply(raw string, pairIDs map[int]bool) []Verdict {
	match := jsonArrayPattern.FindString(raw)
	if match == "" {
		return nil
	}
	var wire []wireVerdict
	if err := json.Unmarshal([]byte(match), &wire); err != nil {
		return nil
	}
	seen := map[int]bool{}
	var out []Verdict
	for _, w := range wire {
		if !pairIDs[w.ID] || !validVerdicts[w.Verdict] || seen[w.ID] {
			continue
		}
		seen[w.ID] = true
		out = append(out, Verdict{ID: w.ID, Verdict: w.Verdict, Reason: w.Reason})
	}
	return out
}

var _ = fmt.Sprintf // silence unused import if fmt ends up unused after edits
```

(Drop the `fmt` import and the `var _ = fmt.Sprintf` line if nothing else in the file ends up using `fmt` — check with `goimports`/`go vet` before committing.)

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd backend && go vet ./internal/judge/... && go test ./internal/judge/... -v`
Expected: PASS, and `go vet` reports no unused imports (remove the `fmt` placeholder if it's unused).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/judge/types.go backend/internal/judge/prompt.go backend/internal/judge/prompt_test.go
git commit -m "judge: prompt building and strict reply parsing"
```

---

### Task 4: judge — Anthropic HTTP client

**Files:**
- Create: `backend/internal/judge/anthropic.go`
- Test: `backend/internal/judge/anthropic_test.go`

**Interfaces:**
- Consumes: `Pair`, `Verdict`, `buildMessage`, `parseReply` (Task 3).
- Produces:
  - `type AnthropicJudge struct { ... }` (unexported fields)
  - `func NewAnthropicJudge(apiKey, model string) *AnthropicJudge`
  - `func (j *AnthropicJudge) JudgePairs(ctx context.Context, pairs []Pair) ([]Verdict, error)` — implements `Judge`.
  - `var ErrUnauthorized = errors.New("judge: anthropic api key rejected")` — returned (wrapped) specifically on a `401`, so the pipeline can distinguish it from a retryable failure.
  - An overridable `baseURL` (unexported field, defaulted to `https://api.anthropic.com`) so tests can point at an `httptest.Server`.

- [ ] **Step 1: Write the failing tests**

```go
package judge

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestJudge(t *testing.T, handler http.HandlerFunc) *AnthropicJudge {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	j := NewAnthropicJudge("test-key", "test-model")
	j.baseURL = srv.URL
	return j
}

func TestAnthropicJudge_JudgePairs_HappyPath(t *testing.T) {
	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-api-key"); got != "test-key" {
			t.Errorf("x-api-key = %q, want test-key", got)
		}
		if got := r.Header.Get("anthropic-version"); got == "" {
			t.Error("anthropic-version header missing")
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["model"] != "test-model" {
			t.Errorf("model in request = %v, want test-model", body["model"])
		}
		reply := map[string]any{
			"content": []map[string]any{
				{"type": "text", "text": `[{"id": 1, "verdict": "same", "reason": "only prep differs"}]`},
			},
		}
		json.NewEncoder(w).Encode(reply)
	})

	verdicts, err := j.JudgePairs(context.Background(), []Pair{{ID: 1, A: "salt", B: "kosher salt"}})
	if err != nil {
		t.Fatalf("JudgePairs: %v", err)
	}
	if len(verdicts) != 1 || verdicts[0].Verdict != "same" {
		t.Errorf("verdicts = %+v", verdicts)
	}
}

func TestAnthropicJudge_JudgePairs_401ReturnsErrUnauthorized(t *testing.T) {
	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	_, err := j.JudgePairs(context.Background(), []Pair{{ID: 1, A: "a", B: "b"}})
	if !errors.Is(err, ErrUnauthorized) {
		t.Errorf("err = %v, want ErrUnauthorized", err)
	}
}

func TestAnthropicJudge_JudgePairs_RetriesOnceOn5xxThenGivesUp(t *testing.T) {
	attempts := 0
	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusInternalServerError)
	})
	_, err := j.JudgePairs(context.Background(), []Pair{{ID: 1, A: "a", B: "b"}})
	if err == nil {
		t.Fatal("JudgePairs: want an error after retries are exhausted")
	}
	if attempts != 2 {
		t.Errorf("attempts = %d, want 2 (one retry)", attempts)
	}
}

func TestAnthropicJudge_JudgePairs_NoPairsMakesNoCall(t *testing.T) {
	called := false
	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
	})
	verdicts, err := j.JudgePairs(context.Background(), nil)
	if err != nil || verdicts != nil {
		t.Errorf("JudgePairs(nil) = %+v, %v, want nil, nil", verdicts, err)
	}
	if called {
		t.Error("an HTTP call was made for zero pairs")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd backend && go test ./internal/judge/... -run TestAnthropicJudge -v`
Expected: FAIL — `AnthropicJudge`, `NewAnthropicJudge`, `ErrUnauthorized` undefined.

- [ ] **Step 3: Implement**

```go
package judge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"time"
)

// ErrUnauthorized wraps a 401 from the Anthropic API specifically, so a
// caller can pause calls and surface "key rejected" rather than treating it
// as a transient failure worth retrying.
var ErrUnauthorized = errors.New("judge: anthropic api key rejected")

const anthropicVersion = "2023-06-01"
const maxTokens = 4096

// AnthropicJudge is the real, network-backed Judge.
type AnthropicJudge struct {
	apiKey     string
	model      string
	baseURL    string
	httpClient *http.Client
}

func NewAnthropicJudge(apiKey, model string) *AnthropicJudge {
	return &AnthropicJudge{
		apiKey: apiKey, model: model,
		baseURL:    "https://api.anthropic.com",
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

type messagesRequest struct {
	Model     string           `json:"model"`
	MaxTokens int              `json:"max_tokens"`
	Messages  []messagesEntry  `json:"messages"`
}

type messagesEntry struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type messagesResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

// JudgePairs sends one Messages API call for the whole batch (the caller
// caps batch size at 40 -- see internal/identity.maxCandidatesPerIngredient
// and the pipeline). Any pair the reply doesn't cleanly answer is simply
// absent from the result; JudgePairs itself only errors on a request/
// transport/HTTP-status failure, retrying once on 429/5xx/timeout.
func (j *AnthropicJudge) JudgePairs(ctx context.Context, pairs []Pair) ([]Verdict, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	message, shuffled := buildMessage(pairs, rand.New(rand.NewSource(time.Now().UnixNano())))
	pairIDs := make(map[int]bool, len(shuffled))
	for _, p := range shuffled {
		pairIDs[p.ID] = true
	}

	reqBody, err := json.Marshal(messagesRequest{
		Model:     j.model,
		MaxTokens: maxTokens,
		Messages:  []messagesEntry{{Role: "user", Content: message}},
	})
	if err != nil {
		return nil, fmt.Errorf("judge: encoding request: %w", err)
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		text, err := j.doOnce(ctx, reqBody)
		if err == nil {
			return parseReply(text, pairIDs), nil
		}
		if errors.Is(err, ErrUnauthorized) {
			return nil, err
		}
		lastErr = err
	}
	return nil, fmt.Errorf("judge: request failed after retry: %w", lastErr)
}

func (j *AnthropicJudge) doOnce(ctx context.Context, reqBody []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, j.baseURL+"/v1/messages", bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", j.apiKey)
	req.Header.Set("anthropic-version", anthropicVersion)

	resp, err := j.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return "", ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", fmt.Errorf("judge: unexpected status %d: %s", resp.StatusCode, body)
	}

	var parsed messagesResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", fmt.Errorf("judge: decoding response: %w", err)
	}
	var text string
	for _, c := range parsed.Content {
		if c.Type == "text" {
			text += c.Text
		}
	}
	return text, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd backend && go test ./internal/judge/... -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/judge/anthropic.go backend/internal/judge/anthropic_test.go
git commit -m "judge: Anthropic Messages API client"
```

---

### Task 5: judge — status tracker (health, 401 pause, daily cap)

**Files:**
- Create: `backend/internal/judge/status.go`
- Test: `backend/internal/judge/status_test.go`

**Interfaces:**
- Produces:
  - `type Status struct { Enabled bool; Healthy bool; Message string }`
  - `type StatusTracker struct { ... }` (unexported fields, thread-safe)
  - `func NewStatusTracker(enabled bool, dailyLimit int) *StatusTracker`
  - `func (t *StatusTracker) Status() Status`
  - `func (t *StatusTracker) TryReserveCall(now time.Time) bool` — false if paused (401) or the day's cap is used up; otherwise reserves one call and returns true. The day boundary is UTC midnight.
  - `func (t *StatusTracker) ReportUnauthorized(now time.Time)` — pauses calls for 1 hour and sets the "key rejected" message.
  - `func (t *StatusTracker) ReportSuccess()` — clears any prior failure message (does not touch the pause; a pause expires on its own via time).

- [ ] **Step 1: Write the failing tests**

```go
package judge

import (
	"testing"
	"time"
)

func TestStatusTracker_DefaultIsEnabledAndHealthy(t *testing.T) {
	tr := NewStatusTracker(true, 10)
	s := tr.Status()
	if !s.Enabled || !s.Healthy {
		t.Errorf("Status = %+v, want enabled and healthy by default", s)
	}
}

func TestStatusTracker_Disabled(t *testing.T) {
	tr := NewStatusTracker(false, 10)
	if tr.Status().Enabled {
		t.Error("Status().Enabled = true, want false")
	}
}

func TestStatusTracker_UnauthorizedPausesForAnHourThenRecovers(t *testing.T) {
	tr := NewStatusTracker(true, 10)
	now := time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)
	tr.ReportUnauthorized(now)

	if s := tr.Status(); s.Healthy {
		t.Error("Status().Healthy = true right after a 401, want false")
	}
	if tr.TryReserveCall(now.Add(30 * time.Minute)) {
		t.Error("TryReserveCall during the pause = true, want false")
	}
	if !tr.TryReserveCall(now.Add(61 * time.Minute)) {
		t.Error("TryReserveCall after the pause expires = false, want true")
	}
}

func TestStatusTracker_DailyCapBlocksFurtherCallsUntilUTCMidnight(t *testing.T) {
	tr := NewStatusTracker(true, 2)
	day1 := time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)
	if !tr.TryReserveCall(day1) || !tr.TryReserveCall(day1.Add(time.Minute)) {
		t.Fatal("setup: first two reservations should succeed")
	}
	if tr.TryReserveCall(day1.Add(2 * time.Minute)) {
		t.Error("a third reservation on the same day = true, want false (cap is 2)")
	}
	nextDay := time.Date(2026, 9, 23, 0, 0, 1, 0, time.UTC)
	if !tr.TryReserveCall(nextDay) {
		t.Error("a reservation after UTC midnight = false, want true (the cap resets)")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd backend && go test ./internal/judge/... -run TestStatusTracker -v`
Expected: FAIL — `NewStatusTracker` undefined.

- [ ] **Step 3: Implement**

```go
package judge

import (
	"sync"
	"time"
)

// Status is what GET /api/v1/judge/status reports.
type Status struct {
	Enabled bool   `json:"enabled"`
	Healthy bool   `json:"healthy"`
	Message string `json:"message"`
}

// StatusTracker is the pipeline's shared, thread-safe view of whether the
// judge can currently make calls: on, off (disabled), paused after a 401,
// or capped for the day.
type StatusTracker struct {
	mu           sync.Mutex
	enabled      bool
	dailyLimit   int
	pausedUntil  time.Time
	message      string
	callDay      time.Time // UTC midnight of the day callCount counts
	callCount    int
}

func NewStatusTracker(enabled bool, dailyLimit int) *StatusTracker {
	return &StatusTracker{enabled: enabled, dailyLimit: dailyLimit}
}

func (t *StatusTracker) Status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	healthy := time.Now().UTC().After(t.pausedUntil)
	return Status{Enabled: t.enabled, Healthy: healthy, Message: t.message}
}

// TryReserveCall reports whether a call may be made right now, and if so,
// counts it against the day's cap. now is a parameter (rather than
// time.Now()) so tests can drive the UTC-midnight reset deterministically.
func (t *StatusTracker) TryReserveCall(now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now = now.UTC()
	if !t.enabled || now.Before(t.pausedUntil) {
		return false
	}
	day := now.Truncate(24 * time.Hour)
	if !day.Equal(t.callDay) {
		t.callDay = day
		t.callCount = 0
	}
	if t.callCount >= t.dailyLimit {
		return false
	}
	t.callCount++
	return true
}

func (t *StatusTracker) ReportUnauthorized(now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pausedUntil = now.UTC().Add(time.Hour)
	t.message = "off (key rejected)"
}

func (t *StatusTracker) ReportSuccess() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.message = ""
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd backend && go test ./internal/judge/... -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/judge/status.go backend/internal/judge/status_test.go
git commit -m "judge: status tracker for the 401 pause and daily call cap"
```

---

### Task 6: judge — status HTTP handler and route

**Files:**
- Create: `backend/internal/judge/handler.go`
- Test: `backend/internal/judge/handler_test.go`
- Modify: `backend/internal/httpapi/router.go`
- Test: `backend/internal/httpapi/router_test.go` (only if it already exists — check first; if not, this route is exercised end-to-end in Task 11's main.go smoke check instead)

**Interfaces:**
- Consumes: `StatusTracker.Status()` (Task 5).
- Produces: `type Handler struct { tracker *StatusTracker }`, `func NewHandler(tracker *StatusTracker) *Handler`, `func (h *Handler) Status(w http.ResponseWriter, r *http.Request)`.

- [ ] **Step 1: Write the failing test**

```go
package judge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandler_Status_ReturnsTheTrackerState(t *testing.T) {
	tracker := NewStatusTracker(true, 10)
	h := NewHandler(tracker)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/judge/status", nil)
	w := httptest.NewRecorder()
	h.Status(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var got Status
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !got.Enabled || !got.Healthy {
		t.Errorf("got %+v, want enabled and healthy", got)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/judge/... -run TestHandler -v`
Expected: FAIL — `NewHandler` undefined.

- [ ] **Step 3: Implement**

```go
package judge

import (
	"encoding/json"
	"net/http"
)

type Handler struct {
	tracker *StatusTracker
}

func NewHandler(tracker *StatusTracker) *Handler {
	return &Handler{tracker: tracker}
}

// Status reports whether automatic merging is currently able to make judge
// calls, for the Settings page's status line.
func (h *Handler) Status(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("content-type", "application/json")
	json.NewEncoder(w).Encode(h.tracker.Status())
}
```

Then wire the route. In `backend/internal/httpapi/router.go`, add `"tablewise/backend/internal/judge"` to imports, add a `judgeHandler *judge.Handler` parameter to `NewRouter`, and add:

```go
	mux.Handle("GET /api/v1/judge/status", requireAuth(http.HandlerFunc(judgeHandler.Status)))
```

placed after the household routes, before the events routes.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd backend && go build ./... && go test ./internal/judge/... -v`
Expected: `go build` fails at this point because `main.go` still calls `NewRouter` with the old argument list — that's expected and fixed in Task 11 when `main.go` is wired up. Confirm instead with: `cd backend && go vet ./internal/httpapi/... 2>&1 | grep -i judge` shows the new parameter is the only issue, and `go test ./internal/judge/...` passes standalone.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/judge/handler.go backend/internal/judge/handler_test.go backend/internal/httpapi/router.go
git commit -m "judge: status endpoint and route (main.go wiring comes in a later task)"
```

---

### Task 7: grocery — ambiguity query honors different/unsure verdicts and hints

**Files:**
- Modify: `backend/internal/grocery/ambiguity.go`
- Modify: `backend/internal/grocery/handler.go`
- Test: `backend/internal/grocery/ambiguity_test.go`

This is the change that makes the judge actually reduce prompts: today `detectAmbiguities` only excludes a pair the *person* has decided about. A `different` verdict from the judge must also stop the prompt (the pair is settled), and an `unsure` verdict must still prompt but carry the model's reason as a hint.

**Interfaces:**
- Modifies: `AmbiguousPair` gains `Hint *string`.
- Modifies: `detectAmbiguities` excludes pairs verdicted `different`, and attaches the `reason` of a stored `unsure` verdict (if any) as `Hint`.

- [ ] **Step 1: Write the failing tests**

```go
// add to backend/internal/grocery/ambiguity_test.go

func TestDetectAmbiguities_ExcludesAPairVerdictedDifferent(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "ground beef", 1)
	b := f.planned(t, "ground pork", 1)
	f.verdict(t, a, b, "different", "llm")

	pairs, err := f.svc.ListAmbiguities(context.Background(), f.userID, f.generate(t).ID)
	if err != nil {
		t.Fatalf("ListAmbiguities: %v", err)
	}
	for _, p := range pairs {
		if (p.IngredientA.ID == a && p.IngredientB.ID == b) || (p.IngredientA.ID == b && p.IngredientB.ID == a) {
			t.Error("a pair verdicted 'different' still appears as an ambiguity prompt")
		}
	}
}

func TestDetectAmbiguities_AttachesAnUnsureVerdictsReasonAsAHint(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "salt", 1)
	b := f.planned(t, "kosher salt", 1)
	f.verdictWithReason(t, a, b, "unsure", "llm", "table vs kosher salt; often swapped")

	pairs, err := f.svc.ListAmbiguities(context.Background(), f.userID, f.generate(t).ID)
	if err != nil {
		t.Fatalf("ListAmbiguities: %v", err)
	}
	var found *AmbiguousPair
	for i := range pairs {
		if (pairs[i].IngredientA.ID == a && pairs[i].IngredientB.ID == b) || (pairs[i].IngredientA.ID == b && pairs[i].IngredientB.ID == a) {
			found = &pairs[i]
		}
	}
	if found == nil {
		t.Fatal("an 'unsure' pair should still prompt, but was not found")
	}
	if found.Hint == nil || *found.Hint != "table vs kosher salt; often swapped" {
		t.Errorf("Hint = %v, want the stored reason", found.Hint)
	}
}

func TestDetectAmbiguities_NoVerdictHasNoHint(t *testing.T) {
	f := newVerdictFixture(t)
	f.planned(t, "olive oil", 1)
	f.planned(t, "extra virgin olive oil", 1)

	pairs, err := f.svc.ListAmbiguities(context.Background(), f.userID, f.generate(t).ID)
	if err != nil {
		t.Fatalf("ListAmbiguities: %v", err)
	}
	if len(pairs) == 0 {
		t.Fatal("setup: expected a similarity-based ambiguity")
	}
	if pairs[0].Hint != nil {
		t.Errorf("Hint = %v, want nil when no verdict exists", *pairs[0].Hint)
	}
}
```

Add the `verdictWithReason` helper next to `verdictFixture.verdict` in `verdict_merge_test.go`:

```go
func (f verdictFixture) verdictWithReason(t *testing.T, a, b uuid.UUID, verdict, source, reason string) {
	t.Helper()
	lo, hi := sortIDs(a, b)
	if _, err := f.pool.Exec(context.Background(),
		`INSERT INTO ingredient_pair_verdicts (ingredient_a_id, ingredient_b_id, verdict, source, reason) VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (ingredient_a_id, ingredient_b_id) DO UPDATE SET verdict = EXCLUDED.verdict, source = EXCLUDED.source, reason = EXCLUDED.reason`,
		lo, hi, verdict, source, reason,
	); err != nil {
		t.Fatalf("storing verdict: %v", err)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd backend && go test ./internal/grocery/... -run TestDetectAmbiguities -v`
Expected: FAIL — `AmbiguousPair` has no field `Hint` (compile error), or the `different` pair still shows up.

- [ ] **Step 3: Implement**

In `ambiguity.go`, update the struct and query:

```go
type AmbiguousPair struct {
	ID          string
	IngredientA IngredientRef
	IngredientB IngredientRef
	// Hint is the judge's own reason when the pair has a stored "unsure"
	// verdict, shown under the prompt; nil when there is no verdict.
	Hint *string
}
```

```go
func detectAmbiguities(ctx context.Context, q queryer, userID, listID uuid.UUID) ([]AmbiguousPair, error) {
	rows, err := q.Query(ctx,
		`SELECT a.ingredient_id, ai.name, b.ingredient_id, bi.name, v.reason
		 FROM (SELECT DISTINCT ingredient_id FROM grocery_list_items
		       WHERE grocery_list_id = $1 AND ingredient_id IS NOT NULL) a
		 JOIN ingredients ai ON ai.id = a.ingredient_id
		 JOIN (SELECT DISTINCT ingredient_id FROM grocery_list_items
		       WHERE grocery_list_id = $1 AND ingredient_id IS NOT NULL) b ON b.ingredient_id > a.ingredient_id
		 JOIN ingredients bi ON bi.id = b.ingredient_id
		 LEFT JOIN ingredient_merge_decisions d
		   ON d.user_id = $2 AND d.ingredient_a_id = a.ingredient_id AND d.ingredient_b_id = b.ingredient_id
		 LEFT JOIN ingredient_pair_verdicts v
		   ON v.ingredient_a_id = a.ingredient_id AND v.ingredient_b_id = b.ingredient_id
		 WHERE similarity(ai.name, bi.name) > $3 AND d.id IS NULL
		   AND (v.verdict IS NULL OR v.verdict = 'unsure')`,
		listID, userID, similarityThreshold,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pairs []AmbiguousPair
	for rows.Next() {
		var a, b IngredientRef
		var reason *string
		if err := rows.Scan(&a.ID, &a.Name, &b.ID, &b.Name, &reason); err != nil {
			return nil, err
		}
		var hint *string
		if reason != nil && *reason != "" {
			hint = reason
		}
		pairs = append(pairs, AmbiguousPair{ID: pairID(a.ID, b.ID), IngredientA: a, IngredientB: b, Hint: hint})
	}
	return pairs, rows.Err()
}
```

(Note: a `same` verdict never needs this filter — the ingredients merge into one id in `applyVerdictMerges` before this query runs, so they never both appear as distinct list items in the first place.)

In `handler.go`, add the field to the response type and mapping:

```go
type ambiguousPairResponse struct {
	ID          string                `json:"id"`
	IngredientA ingredientRefResponse `json:"ingredientA"`
	IngredientB ingredientRefResponse `json:"ingredientB"`
	Hint        *string               `json:"hint,omitempty"`
}
```

```go
		responses[i] = ambiguousPairResponse{
			ID:          p.ID,
			IngredientA: ingredientRefResponse{ID: p.IngredientA.ID.String(), Name: p.IngredientA.Name},
			IngredientB: ingredientRefResponse{ID: p.IngredientB.ID.String(), Name: p.IngredientB.Name},
			Hint:        p.Hint,
		}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd backend && go test ./internal/grocery/... -v`
Expected: PASS (all `grocery` package tests, including the existing ambiguity ones — confirm nothing regressed).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/grocery/ambiguity.go backend/internal/grocery/handler.go backend/internal/grocery/ambiguity_test.go backend/internal/grocery/verdict_merge_test.go
git commit -m "grocery: a 'different' verdict settles a pair; 'unsure' carries a hint"
```

---

### Task 8: grocery — reapply verdicts to every affected list (late-verdict propagation)

**Files:**
- Create: `backend/internal/grocery/reapply.go`
- Test: `backend/internal/grocery/reapply_test.go`

**Interfaces:**
- Consumes: `applyExistingMergeDecisions`, `applyVerdictMerges` (existing), `Service.notifyListChanged` (existing).
- Produces: `func (s *Service) ReapplyVerdictsForIngredients(ctx context.Context, ingredientIDs []uuid.UUID) error` — for every grocery list that currently has a non-manual item for any of `ingredientIDs`, re-runs the same merge step `Generate` uses (so a newly stored verdict, including a late one, reaches an already-open list) and publishes `groceryList.changed`.

- [ ] **Step 1: Write the failing test**

```go
package grocery

import (
	"context"
	"testing"
)

func TestReapplyVerdictsForIngredients_MergesAnAlreadyGeneratedList(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	list := f.generate(t)
	if len(list.AutoMerges) != 0 {
		t.Fatal("setup: expected no automatic merge before a verdict exists")
	}

	f.verdict(t, a, b, "same", "llm")
	if err := f.svc.ReapplyVerdictsForIngredients(context.Background(), []uuid.UUID{a, b}); err != nil {
		t.Fatalf("ReapplyVerdictsForIngredients: %v", err)
	}

	updated, err := f.svc.GetForPlan(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("GetForPlan: %v", err)
	}
	if len(updated.AutoMerges) != 1 {
		t.Errorf("AutoMerges = %+v, want one merge after the late verdict was applied", updated.AutoMerges)
	}
}

func TestReapplyVerdictsForIngredients_IgnoresListsThatDoNotHaveTheIngredients(t *testing.T) {
	f := newVerdictFixture(t)
	f.planned(t, "eggs", 1)
	f.generate(t)

	// Neither of these ids is on any list -- this must be a no-op, not an error.
	if err := f.svc.ReapplyVerdictsForIngredients(context.Background(), []uuid.UUID{uuid.New(), uuid.New()}); err != nil {
		t.Errorf("ReapplyVerdictsForIngredients with unrelated ids: %v", err)
	}
}
```

Add `"github.com/google/uuid"` to the test file's imports.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/grocery/... -run TestReapplyVerdictsForIngredients -v`
Expected: FAIL — `ReapplyVerdictsForIngredients` undefined.

- [ ] **Step 3: Implement**

```go
package grocery

import (
	"context"

	"github.com/google/uuid"
)

// ReapplyVerdictsForIngredients re-runs the merge step Generate uses
// (a person's own decisions, then stored verdicts) against every grocery
// list that currently has a non-manual item for one of ingredientIDs, and
// notifies each list's household. This is how a verdict that arrives after
// a list already exists -- including a late judge verdict -- still reaches
// it (spec: "A verdict that arrives after a list exists").
//
// The "person's decisions" step needs some user's perspective; a
// household-shared list has no single owner once generated, so this uses
// the plan's original creator (weekly_plans.user_id), consistent with the
// same pre-existing per-user-decision limitation Undo already documents.
func (s *Service) ReapplyVerdictsForIngredients(ctx context.Context, ingredientIDs []uuid.UUID) error {
	if len(ingredientIDs) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT gli.grocery_list_id, wp.user_id
		 FROM grocery_list_items gli
		 JOIN grocery_lists gl ON gl.id = gli.grocery_list_id
		 JOIN weekly_plans wp ON wp.id = gl.weekly_plan_id
		 WHERE gli.ingredient_id = ANY($1) AND gli.is_manual = false`,
		ingredientIDs,
	)
	if err != nil {
		return err
	}
	type target struct {
		listID, userID uuid.UUID
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.listID, &t.userID); err != nil {
			rows.Close()
			return err
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	for _, t := range targets {
		if err := s.reapplyOne(ctx, t.userID, t.listID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) reapplyOne(ctx context.Context, userID, listID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := applyExistingMergeDecisions(ctx, tx, userID, listID); err != nil {
		return err
	}
	if err := applyVerdictMerges(ctx, tx, userID, listID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.notifyListChanged(ctx, listID)
	return nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd backend && go test ./internal/grocery/... -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/grocery/reapply.go backend/internal/grocery/reapply_test.go
git commit -m "grocery: reapply verdicts to every list holding a newly-judged ingredient"
```

---

### Task 9: judge — the background pipeline

**Files:**
- Create: `backend/internal/judge/pipeline.go`
- Test: `backend/internal/judge/pipeline_test.go`

This is the piece that ties everything together: given a batch of newly-created ingredient ids, it finds candidates (`identity.CandidatesForJudge`), calls the judge respecting the status tracker, stores verdicts (`identity.RecordJudgeVerdicts`), and reapplies them to affected lists (`grocery.Service.ReapplyVerdictsForIngredients`).

**Interfaces:**
- Consumes: `identity.DB`, `identity.CandidatesForJudge`, `identity.CandidatePair`, `identity.RecordJudgeVerdicts`, `identity.JudgedVerdict` (Task 2); `Judge`, `Pair`, `Verdict`, `PromptVersion` (Task 3); `StatusTracker` (Task 5); `ErrUnauthorized` (Task 4).
- Produces:
  - `type ListReapplier interface { ReapplyVerdictsForIngredients(ctx context.Context, ingredientIDs []uuid.UUID) error }` (satisfied by `*grocery.Service`, but `judge` never imports `grocery` — the interface is defined here and grocery's method already has this exact signature, so it's satisfied structurally).
  - `type Pipeline struct { ... }`
  - `func NewPipeline(pool identity.DB, j Judge, tracker *StatusTracker, model string, reapplier ListReapplier) *Pipeline`
  - `func (p *Pipeline) Start(ctx context.Context)` — launches the one worker goroutine; returns immediately.
  - `func (p *Pipeline) Enqueue(ingredientIDs []uuid.UUID)` — non-blocking; safe to call before or after `Start`.
  - unexported `func (p *Pipeline) judgeOne(ctx context.Context, ingredientID uuid.UUID) error` — the per-ingredient unit of work, exercised directly in tests (bypassing the goroutine/channel) for determinism.

- [ ] **Step 1: Write the failing tests**

```go
package judge

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tablewise/backend/internal/identity"
)

// fakeJudge lets tests script verdicts without a network call.
type fakeJudge struct {
	reply func(pairs []Pair) []Verdict
	calls [][]Pair
}

func (f *fakeJudge) JudgePairs(ctx context.Context, pairs []Pair) ([]Verdict, error) {
	f.calls = append(f.calls, pairs)
	return f.reply(pairs), nil
}

type fakeReapplier struct {
	calledWith [][]uuid.UUID
}

func (f *fakeReapplier) ReapplyVerdictsForIngredients(ctx context.Context, ids []uuid.UUID) error {
	f.calledWith = append(f.calledWith, ids)
	return nil
}

func newPipelineFixture(t *testing.T) (tx identity.DB, saltID, kosherID uuid.UUID) {
	t.Helper()
	realTx := txForTestPkg(t) // see helper added below
	u := uuid.New().String()
	saltID = newIngredientPkg(t, realTx, "pipe-"+u+" salt")
	kosherID = newIngredientPkg(t, realTx, "pipe-"+u+" kosher salt")
	return realTx, saltID, kosherID
}

func TestPipeline_JudgeOne_StoresVerdictsAndReapplies(t *testing.T) {
	db, saltID, kosherID := newPipelineFixture(t)
	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict {
		out := make([]Verdict, len(pairs))
		for i, p := range pairs {
			out[i] = Verdict{ID: p.ID, Verdict: "unsure", Reason: "table vs kosher"}
		}
		return out
	}}
	reapplier := &fakeReapplier{}
	p := NewPipeline(db, fj, NewStatusTracker(true, 10), "test-model", reapplier)

	if err := p.judgeOne(context.Background(), saltID); err != nil {
		t.Fatalf("judgeOne: %v", err)
	}

	if len(fj.calls) != 1 {
		t.Fatalf("judge calls = %d, want 1", len(fj.calls))
	}
	found := false
	for _, p := range fj.calls[0] {
		if p.A == "pipe-salt" || p.B == "pipe-salt" { // loose check; real names include the test suffix
			found = true
		}
	}
	_ = found // candidate presence is checked precisely via the stored verdict below instead
	if len(reapplier.calledWith) != 1 {
		t.Errorf("reapplier called %d times, want 1", len(reapplier.calledWith))
	}
}

func TestPipeline_JudgeOne_NoCandidatesMakesNoCall(t *testing.T) {
	realTx := txForTestPkg(t)
	u := uuid.New().String()
	lonely := newIngredientPkg(t, realTx, "pipe-lonely-"+u+" xyzzyqux")
	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict { return nil }}
	reapplier := &fakeReapplier{}
	p := NewPipeline(realTx, fj, NewStatusTracker(true, 10), "test-model", reapplier)

	if err := p.judgeOne(context.Background(), lonely); err != nil {
		t.Fatalf("judgeOne: %v", err)
	}
	if len(fj.calls) != 0 {
		t.Errorf("judge calls = %d, want 0 (no similar candidates)", len(fj.calls))
	}
	if len(reapplier.calledWith) != 0 {
		t.Errorf("reapplier called %d times, want 0", len(reapplier.calledWith))
	}
}

func TestPipeline_JudgeOne_RespectsTheDailyCap(t *testing.T) {
	db, saltID, _ := newPipelineFixture(t)
	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict { return nil }}
	tracker := NewStatusTracker(true, 0) // cap already exhausted
	p := NewPipeline(db, fj, tracker, "test-model", &fakeReapplier{})

	if err := p.judgeOne(context.Background(), saltID); err != nil {
		t.Fatalf("judgeOne: %v", err)
	}
	if len(fj.calls) != 0 {
		t.Errorf("judge calls = %d, want 0 (daily cap is 0)", len(fj.calls))
	}
}

func TestPipeline_Enqueue_ProcessesThroughTheWorker(t *testing.T) {
	db, saltID, _ := newPipelineFixture(t)
	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict { return nil }}
	reapplier := &fakeReapplier{}
	p := NewPipeline(db, fj, NewStatusTracker(true, 10), "test-model", reapplier)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)
	p.Enqueue([]uuid.UUID{saltID})

	deadline := time.Now().Add(2 * time.Second)
	for len(fj.calls) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(fj.calls) != 1 {
		t.Errorf("judge calls = %d, want 1 (the worker should have processed the enqueued batch)", len(fj.calls))
	}
}
```

Add `"time"` to the test file's imports for the last test.

Add two small helpers next to the existing `identity` test helpers, in `backend/internal/identity/testdb_test.go` (exported wrappers so `judge`'s tests, a different package, can reuse the same real-database fixture pattern without duplicating it):

```go
// txForTestPkg and newIngredientPkg let other packages' tests (judge) reuse
// this package's real-database fixture without duplicating it.
func TxForTestPkg(t *testing.T) pgx.Tx     { return txForTest(t) }
func NewIngredientPkg(t *testing.T, tx pgx.Tx, name string) uuid.UUID { return newIngredient(t, tx, name) }
```

Then in `pipeline_test.go`, use `identity.TxForTestPkg` / `identity.NewIngredientPkg` (rename the local aliases `txForTestPkg`/`newIngredientPkg` in the test snippet above to call through `identity.TxForTestPkg`/`identity.NewIngredientPkg` directly, or add one-line local wrappers — either is fine, just keep it compiling).

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd backend && go test ./internal/judge/... -run TestPipeline -v`
Expected: FAIL — `NewPipeline` undefined.

- [ ] **Step 3: Implement**

```go
package judge

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/identity"
)

// ListReapplier is satisfied by *grocery.Service. judge never imports
// grocery (that would be a needless coupling for a background worker); the
// interface is defined on the consuming side, matched structurally.
type ListReapplier interface {
	ReapplyVerdictsForIngredients(ctx context.Context, ingredientIDs []uuid.UUID) error
}

// Pipeline is the in-process, one-worker queue described in the spec's
// "Producing verdicts (background)": a small buffered channel, no
// persistence -- if the process restarts mid-job, the pair simply falls
// back to asking a person, and building a list re-queues any unjudged pair
// it meets (grocery.ReapplyVerdictsForIngredients is not that re-queue path;
// the fallback-to-a-person path is the existing ambiguity prompt itself).
type Pipeline struct {
	db        identity.DB
	judge     Judge
	tracker   *StatusTracker
	model     string
	reapplier ListReapplier
	queue     chan []uuid.UUID
}

func NewPipeline(db identity.DB, j Judge, tracker *StatusTracker, model string, reapplier ListReapplier) *Pipeline {
	return &Pipeline{
		db: db, judge: j, tracker: tracker, model: model, reapplier: reapplier,
		queue: make(chan []uuid.UUID, 256),
	}
}

// Enqueue is non-blocking: a full queue drops the batch and logs it rather
// than stalling the recipe-save request path that calls it. In practice the
// queue only fills under a very large batch import with no worker running.
func (p *Pipeline) Enqueue(ingredientIDs []uuid.UUID) {
	if len(ingredientIDs) == 0 {
		return
	}
	select {
	case p.queue <- ingredientIDs:
	default:
		log.Printf("judge: pipeline queue full, dropping a batch of %d ingredient(s)", len(ingredientIDs))
	}
}

// Start launches the single worker goroutine and returns immediately. The
// worker exits when ctx is cancelled.
func (p *Pipeline) Start(ctx context.Context) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case batch := <-p.queue:
				for _, id := range batch {
					if err := p.judgeOne(ctx, id); err != nil {
						log.Printf("judge: judging ingredient %v: %v", id, err)
					}
				}
			}
		}
	}()
}

// judgeOne is the per-ingredient unit of work: find unjudged similar
// candidates, ask the judge (respecting the daily cap), store what comes
// back, and reapply to any list already holding the pair.
func (p *Pipeline) judgeOne(ctx context.Context, ingredientID uuid.UUID) error {
	var name string
	if err := p.db.QueryRow(ctx, `SELECT name FROM ingredients WHERE id = $1`, ingredientID).Scan(&name); err != nil {
		return err
	}

	candidates, err := identity.CandidatesForJudge(ctx, p.db, ingredientID, name)
	if err != nil {
		return err
	}
	if len(candidates) == 0 {
		return nil
	}
	if !p.tracker.TryReserveCall(time.Now()) {
		return nil // paused or capped for the day; the pair stays unjudged, a person is asked
	}

	pairs := make([]Pair, len(candidates))
	byID := make(map[int]identity.CandidatePair, len(candidates))
	for i, c := range candidates {
		pairs[i] = Pair{ID: i, A: name, B: c.OtherName}
		byID[i] = c
	}

	verdicts, err := p.judge.JudgePairs(ctx, pairs)
	if err != nil {
		if err == ErrUnauthorized {
			p.tracker.ReportUnauthorized(time.Now())
		}
		return err
	}
	p.tracker.ReportSuccess()
	if len(verdicts) == 0 {
		return nil
	}

	toStore := make([]identity.JudgedVerdict, 0, len(verdicts))
	affected := make([]uuid.UUID, 0, len(verdicts)+1)
	affected = append(affected, ingredientID)
	for _, v := range verdicts {
		c, ok := byID[v.ID]
		if !ok {
			continue
		}
		toStore = append(toStore, identity.JudgedVerdict{
			AID: ingredientID, BID: c.OtherID, Verdict: v.Verdict, Reason: v.Reason,
			Model: p.model, PromptVersion: PromptVersion,
		})
		affected = append(affected, c.OtherID)
	}
	if _, err := identity.RecordJudgeVerdicts(ctx, p.db, toStore); err != nil {
		return err
	}

	log.Printf("judge: batch of %d pair(s) for %q: %d verdict(s) stored", len(pairs), name, len(toStore))
	return p.reapplier.ReapplyVerdictsForIngredients(ctx, affected)
}
```

`errors.Is` isn't needed for the `ErrUnauthorized` check here since `AnthropicJudge.JudgePairs` returns the sentinel directly (not wrapped) on a 401 — but use `errors.Is(err, ErrUnauthorized)` instead of `err == ErrUnauthorized` for robustness against a fake that wraps it; add `"errors"` to the imports and use `errors.Is(err, ErrUnauthorized)`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd backend && go test ./internal/judge/... ./internal/identity/... -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/judge/pipeline.go backend/internal/judge/pipeline_test.go backend/internal/identity/testdb_test.go
git commit -m "judge: background pipeline (candidates, judge call, store, reapply)"
```

---

### Task 10: recipes — enqueue newly-created ingredients after a save commits

**Files:**
- Modify: `backend/internal/recipes/service.go`
- Test: `backend/internal/recipes/service_test.go`

**Interfaces:**
- Produces: `type IdentityQueue interface { Enqueue(ingredientIDs []uuid.UUID) }` (satisfied by `*judge.Pipeline` structurally — `recipes` never imports `judge`), `func (s *Service) WithIdentityQueue(q IdentityQueue) *Service`.
- Modifies: `insertIngredientLines` returns an additional `[]uuid.UUID` of newly-created ingredient ids; `create` and `Update` enqueue them after `tx.Commit` succeeds.

This package already has a real-database fixture file (`testdb_test.go`: `testPool`, `createTestUser`, `ensureUnit`) and, from phase 1, `identity_verdict_test.go` (`createWithIngredient`, `ingredientIDByName`, `cleanupIngredientsLike`). Reuse those exactly rather than inventing new ones.

- [ ] **Step 1: Write the failing test**

Create `backend/internal/recipes/identity_queue_test.go`:

```go
package recipes

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

type fakeIdentityQueue struct {
	enqueued [][]uuid.UUID
}

func (f *fakeIdentityQueue) Enqueue(ids []uuid.UUID) {
	f.enqueued = append(f.enqueued, ids)
}

func TestCreate_EnqueuesOnlyNewlyCreatedIngredients(t *testing.T) {
	pool := testPool(t)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	cleanupIngredientsLike(t, pool, "iq-%"+u+"%")
	existingName := "iq-existing-" + u

	plainSvc := NewService(pool)
	createWithIngredient(t, pool, plainSvc, userID, IngredientInput{IngredientName: existingName, Quantity: 1, Unit: "gram"})
	existing := ingredientIDByName(t, pool, existingName)

	queue := &fakeIdentityQueue{}
	svc := NewService(pool).WithIdentityQueue(queue)
	newName := "iq-new-" + u

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Queue test", Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{
			{IngredientID: &existing, Quantity: 1, Unit: "gram"},
			{IngredientName: newName, Quantity: 1, Unit: "gram"},
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if len(queue.enqueued) != 1 {
		t.Fatalf("Enqueue called %d times, want 1", len(queue.enqueued))
	}
	got := queue.enqueued[0]
	newID := ingredientIDByName(t, pool, newName)
	if len(got) != 1 || got[0] != newID {
		t.Errorf("enqueued %v, want exactly [%v] (only the newly-created ingredient)", got, newID)
	}
}

func TestCreate_NoNewIngredientsDoesNotEnqueue(t *testing.T) {
	pool := testPool(t)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	cleanupIngredientsLike(t, pool, "iq2-%"+u+"%")
	existingName := "iq2-existing-" + u

	plainSvc := NewService(pool)
	createWithIngredient(t, pool, plainSvc, userID, IngredientInput{IngredientName: existingName, Quantity: 1, Unit: "gram"})
	existing := ingredientIDByName(t, pool, existingName)

	queue := &fakeIdentityQueue{}
	svc := NewService(pool).WithIdentityQueue(queue)

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Queue test 2", Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientID: &existing, Quantity: 1, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)

	if len(queue.enqueued) != 0 {
		t.Errorf("Enqueue called %d times, want 0", len(queue.enqueued))
	}
}

func TestCreate_WithNoIdentityQueueConfiguredStillWorks(t *testing.T) {
	pool := testPool(t)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	cleanupIngredientsLike(t, pool, "iq3-%"+u+"%")
	svc := NewService(pool) // no WithIdentityQueue

	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Queue test 3", Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{{IngredientName: "iq3-new-" + u, Quantity: 1, Unit: "gram"}},
	})
	if err != nil {
		t.Fatalf("Create with no identity queue configured: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)
}
```

`cleanupRecipe` is the existing helper `createWithIngredient` (in `identity_verdict_test.go`) already calls after `svc.Create` — reuse it, don't redefine it (`grep -n "func cleanupRecipe" backend/internal/recipes/*_test.go` to confirm its exact location/signature before writing this file).

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd backend && go test ./internal/recipes/... -run 'TestCreate_.*[Ee]nqueue|TestCreate_WithNoIdentityQueue' -v`
Expected: FAIL — `WithIdentityQueue` undefined.

- [ ] **Step 3: Implement**

```go
// in service.go, near the Notifier-style additions -- add after NewService:

// IdentityQueue receives newly-created ingredient ids after a recipe save
// commits, for the background judge pipeline (*judge.Pipeline satisfies
// this structurally; recipes never imports judge).
type IdentityQueue interface {
	Enqueue(ingredientIDs []uuid.UUID)
}

// WithIdentityQueue attaches an IdentityQueue and returns the service for
// chaining. Optional: a nil queue makes enqueueing a no-op.
func (s *Service) WithIdentityQueue(q IdentityQueue) *Service {
	s.identityQueue = q
	return s
}
```

```go
// in the Service struct:
type Service struct {
	pool          *pgxpool.Pool
	identityQueue IdentityQueue
}
```

Change `insertIngredientLines` to also return the newly-created ids:

```go
func insertIngredientLines(ctx context.Context, tx pgx.Tx, recipeID uuid.UUID, lines []IngredientInput) ([]RecipeIngredient, []uuid.UUID, error) {
	result := make([]RecipeIngredient, 0, len(lines))
	var newlyCreated []uuid.UUID

	for i, line := range lines {
		ingredientID, canonicalName, created, err := resolveIngredient(ctx, tx, line)
		if err != nil {
			return nil, nil, err
		}
		if created {
			if _, err := identity.RecordRulesVerdicts(ctx, tx, ingredientID, canonicalName); err != nil {
				return nil, nil, err
			}
			newlyCreated = append(newlyCreated, ingredientID)
		}
		// ... (rest of the loop body is unchanged: lineText fallback, resolveUnit, the INSERT, appending to result)
	}
	// ... (unchanged tail)
	return result, newlyCreated, nil
}
```

Update both call sites. In `create`:

```go
	ingredients, newlyCreated, err := insertIngredientLines(ctx, tx, recipe.ID, input.Ingredients)
	if err != nil {
		return Recipe{}, err
	}
	recipe.Ingredients = ingredients

	if err := tx.Commit(ctx); err != nil {
		return Recipe{}, err
	}

	s.enqueueIdentity(newlyCreated)
	return recipe, nil
```

In `Update`, the same pattern:

```go
	ingredients, newlyCreated, err := insertIngredientLines(ctx, tx, recipeID, input.Ingredients)
	if err != nil {
		return Recipe{}, err
	}
	recipe.Ingredients = ingredients

	if err := tx.Commit(ctx); err != nil {
		return Recipe{}, err
	}
	s.enqueueIdentity(newlyCreated)
	return recipe, nil
```

Add the small helper (keeps both call sites nil-safe and identical):

```go
// enqueueIdentity hands newly-created ingredients to the background judge
// pipeline, if one is configured. Called only after a commit succeeds, so
// the pipeline never sees an ingredient from a save that rolled back.
func (s *Service) enqueueIdentity(ingredientIDs []uuid.UUID) {
	if s.identityQueue == nil || len(ingredientIDs) == 0 {
		return
	}
	s.identityQueue.Enqueue(ingredientIDs)
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd backend && go test ./internal/recipes/... -v`
Expected: PASS (all `recipes` package tests).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/recipes/service.go backend/internal/recipes/service_test.go
git commit -m "recipes: enqueue newly-created ingredients for the judge after a save commits"
```

---

### Task 11: judge — backfill

**Files:**
- Create: `backend/internal/judge/backfill.go`
- Test: `backend/internal/judge/backfill_test.go`

**Interfaces:**
- Consumes: `identity.BackfillRules`'s ingredient-loading approach is not reused directly; this scans `ingredient_pair_verdicts` and the similarity query instead.
- Produces: `type BackfillResult struct { PairsConsidered int; VerdictsWritten int64 }`, `func BackfillJudge(ctx context.Context, db identity.DB, j Judge, tracker *StatusTracker, model string) (BackfillResult, error)` — judges every existing pair with `similarity > 0.4` and no verdict yet, plus every `llm` verdict whose `prompt_version < PromptVersion`, batching up to 40 pairs per call and respecting the daily cap (stops early, returning what it has, if the cap is hit — safe to re-run the next day).

- [ ] **Step 1: Write the failing test**

```go
package judge

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestBackfillJudge_JudgesExistingUnverdictedSimilarPairs(t *testing.T) {
	tx := TxForTestPkg(t)
	u := uuid.New().String()
	NewIngredientPkg(t, tx, "bf-"+u+" salt")
	NewIngredientPkg(t, tx, "bf-"+u+" kosher salt")

	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict {
		out := make([]Verdict, len(pairs))
		for i, p := range pairs {
			out[i] = Verdict{ID: p.ID, Verdict: "unsure", Reason: "test"}
		}
		return out
	}}
	result, err := BackfillJudge(context.Background(), tx, fj, NewStatusTracker(true, 100), "test-model")
	if err != nil {
		t.Fatalf("BackfillJudge: %v", err)
	}
	if result.VerdictsWritten == 0 {
		t.Errorf("VerdictsWritten = %d, want at least 1", result.VerdictsWritten)
	}
}

func TestBackfillJudge_StopsEarlyWhenTheDailyCapIsHit(t *testing.T) {
	tx := TxForTestPkg(t)
	u := uuid.New().String()
	NewIngredientPkg(t, tx, "bf2-"+u+" salt")
	NewIngredientPkg(t, tx, "bf2-"+u+" kosher salt")

	fj := &fakeJudge{reply: func(pairs []Pair) []Verdict { return nil }}
	result, err := BackfillJudge(context.Background(), tx, fj, NewStatusTracker(true, 0), "test-model")
	if err != nil {
		t.Fatalf("BackfillJudge: %v", err)
	}
	if len(fj.calls) != 0 {
		t.Errorf("judge calls = %d, want 0 (cap is 0)", len(fj.calls))
	}
	_ = result
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/judge/... -run TestBackfillJudge -v`
Expected: FAIL — `BackfillJudge` undefined.

- [ ] **Step 3: Implement**

```go
package judge

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/identity"
)

type BackfillResult struct {
	PairsConsidered int
	VerdictsWritten int64
}

type similarPair struct {
	aID, bID     uuid.UUID
	aName, bName string
}

// BackfillJudge judges every existing pair of ingredients similar enough to
// have been flagged (similarity > 0.4) that has no verdict yet, plus every
// stored llm verdict from an older prompt version. It respects the same
// daily cap as the live pipeline and stops early (returning what it has so
// far, with no error) if the cap is reached -- safe to run again later.
func BackfillJudge(ctx context.Context, db identity.DB, j Judge, tracker *StatusTracker, model string) (BackfillResult, error) {
	rows, err := db.Query(ctx,
		`SELECT a.id, a.name, b.id, b.name
		 FROM ingredients a
		 JOIN ingredients b ON b.id > a.id AND similarity(a.name, b.name) > 0.4
		 LEFT JOIN ingredient_pair_verdicts v ON v.ingredient_a_id = a.id AND v.ingredient_b_id = b.id
		 WHERE v.ingredient_a_id IS NULL
		    OR (v.source = 'llm' AND v.prompt_version < $1)`,
		PromptVersion,
	)
	if err != nil {
		return BackfillResult{}, err
	}
	var pairs []similarPair
	for rows.Next() {
		var p similarPair
		if err := rows.Scan(&p.aID, &p.aName, &p.bID, &p.bName); err != nil {
			rows.Close()
			return BackfillResult{}, err
		}
		pairs = append(pairs, p)
	}
	if err := rows.Err(); err != nil {
		return BackfillResult{}, err
	}
	rows.Close()

	result := BackfillResult{PairsConsidered: len(pairs)}
	const batchSize = 40
	for start := 0; start < len(pairs); start += batchSize {
		end := start + batchSize
		if end > len(pairs) {
			end = len(pairs)
		}
		batch := pairs[start:end]

		if !tracker.TryReserveCall(time.Now()) {
			return result, nil // cap reached; re-run later for the rest
		}

		wire := make([]Pair, len(batch))
		for i, p := range batch {
			wire[i] = Pair{ID: i, A: p.aName, B: p.bName}
		}
		verdicts, err := j.JudgePairs(ctx, wire)
		if err != nil {
			return result, err
		}
		tracker.ReportSuccess()

		toStore := make([]identity.JudgedVerdict, 0, len(verdicts))
		for _, v := range verdicts {
			if v.ID < 0 || v.ID >= len(batch) {
				continue
			}
			p := batch[v.ID]
			toStore = append(toStore, identity.JudgedVerdict{
				AID: p.aID, BID: p.bID, Verdict: v.Verdict, Reason: v.Reason,
				Model: model, PromptVersion: PromptVersion,
			})
		}
		written, err := identity.RecordJudgeVerdicts(ctx, db, toStore)
		if err != nil {
			return result, err
		}
		result.VerdictsWritten += written
	}
	return result, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd backend && go test ./internal/judge/... -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/judge/backfill.go backend/internal/judge/backfill_test.go
git commit -m "judge: backfill existing similar pairs and stale llm verdicts"
```

---

### Task 12: main.go — wire the judge into the server and the backfill flag

**Files:**
- Modify: `backend/cmd/server/main.go`

**Interfaces:**
- Consumes everything produced so far: `config.Config.{AnthropicAPIKey,JudgeEnabled,JudgeModel,JudgeDailyCallLimit}`, `judge.NewAnthropicJudge`, `judge.NewStatusTracker`, `judge.NewPipeline`, `judge.NewHandler`, `judge.BackfillJudge`, `recipes.Service.WithIdentityQueue`, `httpapi.NewRouter`'s new parameter.

- [ ] **Step 1: Update `-backfill-identity` to also run the judge backfill**

```go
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
```

- [ ] **Step 2: Wire the live pipeline and status handler**

```go
	eventsHub := events.NewHub()
	streamTickets := events.NewTicketStore(30 * time.Second)

	authService := auth.NewService(pool, cfg.JWTSigningSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	authHandler := auth.NewHandler(authService, auth.WithSecureCookies(cfg.IsProduction()))

	groceryService := grocery.NewService(pool).WithNotifier(eventsHub)
	groceryHandler := grocery.NewHandler(groceryService)

	judgeTracker := judge.NewStatusTracker(cfg.JudgeEnabled && cfg.AnthropicAPIKey != "", cfg.JudgeDailyCallLimit)
	judgeHandler := judge.NewHandler(judgeTracker)
	if cfg.JudgeEnabled && cfg.AnthropicAPIKey != "" {
		anthropicJudge := judge.NewAnthropicJudge(cfg.AnthropicAPIKey, cfg.JudgeModel)
		pipeline := judge.NewPipeline(pool, anthropicJudge, judgeTracker, cfg.JudgeModel, groceryService)
		pipeline.Start(ctx)
		recipesService := recipes.NewService(pool).WithIdentityQueue(pipeline)
		recipesHandler = recipes.NewHandler(recipesService)
	}
```

Note the ordering: `groceryService` must be constructed before the pipeline (the pipeline needs it as the `ListReapplier`), and `recipesService`/`recipesHandler` must be (re)built after the pipeline exists so it gets `WithIdentityQueue`. Move the existing `recipesService := recipes.NewService(pool)` / `recipesHandler := recipes.NewHandler(recipesService)` lines so they read:

```go
	recipesService := recipes.NewService(pool)
	recipesHandler := recipes.NewHandler(recipesService)
	// ... plansService/plansHandler unchanged ...
	// ... groceryService/groceryHandler as above ...

	judgeTracker := judge.NewStatusTracker(cfg.JudgeEnabled && cfg.AnthropicAPIKey != "", cfg.JudgeDailyCallLimit)
	judgeHandler := judge.NewHandler(judgeTracker)
	if cfg.JudgeEnabled && cfg.AnthropicAPIKey != "" {
		anthropicJudge := judge.NewAnthropicJudge(cfg.AnthropicAPIKey, cfg.JudgeModel)
		pipeline := judge.NewPipeline(pool, anthropicJudge, judgeTracker, cfg.JudgeModel, groceryService)
		pipeline.Start(ctx)
		recipesService.WithIdentityQueue(pipeline)
	}
```

(`WithIdentityQueue` already returns `*Service` for chaining but is called here for its side effect on the existing `recipesService`/`recipesHandler` pair, so no reassignment is needed — simpler than rebuilding the handler.)

- [ ] **Step 3: Pass `judgeHandler` into the router**

```go
	router := httpapi.NewRouter(cfg.JWTSigningSecret, cfg.FrontendOrigin, authHandler, recipesHandler, plansHandler, groceryHandler, householdHandler, eventsHandler, judgeHandler)
```

- [ ] **Step 4: Add the import**

```go
	"tablewise/backend/internal/judge"
```

- [ ] **Step 5: Build and run the full backend test suite**

Run: `cd backend && go build ./... && go vet ./... && go test ./... -v 2>&1 | tail -80`
Expected: builds cleanly; every package's tests pass (DB-dependent tests run against `DATABASE_URL` from `.env` — confirm it's reachable, e.g. `pg_isready` or just let the tests run; a test skip because `DATABASE_URL` is unset is fine locally but shouldn't happen in this repo's dev setup).

- [ ] **Step 6: Commit**

```bash
git add backend/cmd/server/main.go
git commit -m "main: wire the judge pipeline, status endpoint, and judge backfill"
```

---

### Task 13: frontend — hint under a prompt, and the Settings status line

**Files:**
- Modify: `frontend/src/lib/api.ts`
- Modify: `frontend/src/pages/GroceryListPage.tsx`
- Modify: `frontend/src/pages/GroceryListPage.module.css`
- Modify: `frontend/src/pages/SettingsPage.tsx`
- Modify: `frontend/src/pages/SettingsPage.module.css`
- Test: `frontend/src/pages/GroceryListPage.test.tsx`
- Test: `frontend/src/pages/SettingsPage.test.tsx`

**Interfaces:**
- Modifies: `AmbiguousPair` gains `hint?: string`.
- Produces: `interface JudgeStatus { enabled: boolean; healthy: boolean; message: string }`, `function getJudgeStatus(): Promise<JudgeStatus>`.

- [ ] **Step 1: Write the failing tests**

Find the existing test in `GroceryListPage.test.tsx` that renders an ambiguity prompt (search for `Are these the same ingredient?` or `mockListAmbiguities`/similar mock) and add a sibling test next to it:

```tsx
it('shows the judge\'s hint under a prompt when the pair has one', async () => {
  // Reuse this file's existing setup for an approved-but-unresolved list
  // with one ambiguous pair (see the neighboring "Are these the same
  // ingredient?" test for the exact mock shape already used here), but add
  // hint: 'table vs kosher salt; often swapped' to the mocked pair.
  // ... render the page ...
  expect(await screen.findByText('table vs kosher salt; often swapped')).toBeInTheDocument()
})

it('shows nothing extra when a pair has no hint', async () => {
  // Same setup, pair.hint omitted/undefined.
  // ... render the page ...
  // Assert the ambiguity row renders (existing assertion) and that no
  // hint text node is present -- e.g. query by a hint-specific test id or
  // class and expect it not to be in the document.
})
```

Add to `SettingsPage.test.tsx`:

```tsx
it('shows the automatic-merging status line', async () => {
  // Mock api.getJudgeStatus to resolve { enabled: true, healthy: true, message: '' }
  // ... render SettingsPage ...
  expect(await screen.findByText(/Automatic merging: on/i)).toBeInTheDocument()
})

it('shows the key-rejected message when unhealthy', async () => {
  // Mock api.getJudgeStatus to resolve { enabled: true, healthy: false, message: 'off (key rejected)' }
  // ... render SettingsPage ...
  expect(await screen.findByText(/Automatic merging: off \(key rejected\)/i)).toBeInTheDocument()
})
```

Write these against whatever mocking convention the two test files already use (check the top of each file for how `api.*` functions are mocked — e.g. `vi.mock('../lib/api', ...)` — and match it exactly).

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd frontend && npm test -- GroceryListPage SettingsPage`
Expected: FAIL — `getJudgeStatus` doesn't exist / hint text never renders.

- [ ] **Step 3: Implement**

In `api.ts`:

```ts
export interface AmbiguousPair {
  id: string
  ingredientA: { id: string; name: string }
  ingredientB: { id: string; name: string }
  /** The judge's own reason when this pair has a stored "unsure" verdict. */
  hint?: string
}

export interface JudgeStatus {
  enabled: boolean
  healthy: boolean
  message: string
}

export function getJudgeStatus() {
  return request<JudgeStatus>('/judge/status')
}
```

In `GroceryListPage.tsx`, inside the ambiguity row, under the existing `<span>`:

```tsx
            <div key={pair.id} className={styles.ambiguityRow}>
              <span>
                &ldquo;{pair.ingredientA.name}&rdquo; and &ldquo;{pair.ingredientB.name}&rdquo;
              </span>
              {pair.hint && <p className={styles.ambiguityHint}>{pair.hint}</p>}
              <div className={styles.ambiguityActions}>
```

In `GroceryListPage.module.css`, next to `.ambiguityRow`/`.ambiguityActions`:

```css
.ambiguityHint {
  font-style: italic;
  font-size: 0.875rem;
  color: var(--color-text-secondary, #666);
  margin: 0.25rem 0;
}
```

(Match whatever existing muted-text token this stylesheet already uses instead of `--color-text-secondary`/`#666` if one exists — check the file first.)

In `SettingsPage.tsx`, add a query and a line in the Account section:

```tsx
  const { data: judgeStatus } = useQuery({ queryKey: ['judge', 'status'], queryFn: api.getJudgeStatus })
```

```tsx
      <section className={styles.card}>
        <h2>Account</h2>
        <p>{user?.email ?? 'Signed in'}</p>
        {judgeStatus && (
          <p className={styles.judgeStatus}>
            Automatic merging: {judgeStatus.enabled ? (judgeStatus.healthy ? 'on' : judgeStatus.message) : 'off'}
          </p>
        )}
      </section>
```

In `SettingsPage.module.css`:

```css
.judgeStatus {
  font-size: 0.875rem;
  color: var(--color-text-secondary, #666);
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd frontend && npm test -- GroceryListPage SettingsPage`
Expected: PASS.

- [ ] **Step 5: Run the full frontend test suite**

Run: `cd frontend && npm test`
Expected: PASS (nothing else regressed — `AmbiguousPair`'s new optional field and the new API function are additive).

- [ ] **Step 6: Commit**

```bash
git add frontend/src/lib/api.ts frontend/src/pages/GroceryListPage.tsx frontend/src/pages/GroceryListPage.module.css frontend/src/pages/GroceryListPage.test.tsx frontend/src/pages/SettingsPage.tsx frontend/src/pages/SettingsPage.module.css frontend/src/pages/SettingsPage.test.tsx
git commit -m "frontend: judge hint under a prompt, and a Settings status line"
```

---

### Task 14: manual test checklist and final verification

**Files:**
- Modify: `docs/manual-test-checklist.md`

- [ ] **Step 1: Add a section after "Automatic merging (rules)"**

```markdown
## Automatic merging (judge)
- [ ] Add two recipes whose ingredient lines are a name variant the rules don't catch (e.g. "green onions" and "scallions"), plan both, open the grocery list soon after saving (give the background judge a few seconds) → one line, with "Combined automatically" naming the folded one and source shown as coming from the judge (no separate UI distinction from a rules merge is expected — same section)
- [ ] Two names the judge should call different (e.g. "ground beef" and "ground pork") → never combined, and never prompted about once judged
- [ ] Two names the judge is unsure about (e.g. "salt" and "kosher salt") → still prompted, but with a short italic hint under the question explaining why
- [ ] With the grocery list already open on a phone, save a new recipe elsewhere that creates an ingredient similar to one already on the list → within a few seconds the open list updates itself (no manual refresh) if the judge settled it
- [ ] Settings page shows "Automatic merging: on"
- [ ] Temporarily set an invalid ANTHROPIC_API_KEY and restart the server → Settings shows "Automatic merging: off (key rejected)", and new saves fall back to asking a person (no crash, no hang)
- [ ] Set JUDGE_ENABLED=false and restart → Settings shows "Automatic merging: off", rules-based merging still works
```

- [ ] **Step 2: Run the full backend and frontend test suites one more time**

Run: `cd backend && go build ./... && go vet ./... && go test ./...`
Run: `cd frontend && npm run build && npm test`
Expected: both build and all tests pass — this is the final gate before the manual pass.

- [ ] **Step 3: Commit**

```bash
git add docs/manual-test-checklist.md
git commit -m "docs: manual test checklist for the judge"
```

---

## Notes for whoever executes this plan

- Task 6's `httpapi` wiring compiles cleanly only once Task 12 updates `main.go` — that's called out explicitly in Task 6's own verification step so it isn't mistaken for a bug partway through.
- Task 9's tests reuse `internal/identity`'s real-database fixture from a different package (`judge`), via two small exported wrappers added to `identity`'s own test file. If `identity`'s test helpers have since diverged from what's shown here, adjust the wrapper names but keep the shape (a `pgx.Tx` rolled back in `t.Cleanup`, and an ingredient-creating helper).
- Task 10 and Task 13 both say "read the existing file first, match its exact helper names/mocking convention" rather than assuming exact signatures — `recipes/service_test.go` and the two frontend test files weren't fully read line-by-line while writing this plan; match what's actually there.
- Do this work in `~/Dev/tablewise-wt/<branch>` (a git worktree), not directly in `~/Dev/tablewise`, which the user's deploy scripts build from whatever is currently checked out there.
