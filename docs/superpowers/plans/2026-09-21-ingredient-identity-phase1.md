# Ingredient Identity Phase 1 (rules verdicts) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Settle prep-clause variants of an ingredient ("garlic cloves, minced" / "…, roasted") automatically with deterministic rules, show every automatic merge on the grocery list with an Undo, and never need an API key.

**Architecture:** A new `identity` package holds `MatchKey` (pure rules) and the verdict store. When a recipe save creates a new ingredient, rules verdicts (`same`, source `rules`) are written for every existing ingredient with the same key. When a list is generated, `applyVerdictMerges` merges the ingredients on the list that a `same` verdict connects (as whole groups, keeping the shorter name), unless a person's decision or a `different` verdict says otherwise, and records what it combined in `grocery_list_auto_merges`. The list response returns that record; an Undo endpoint records a person's `separate` decision for the household and regenerates.

**Tech Stack:** Go + pgx + golang-migrate (backend), React + TypeScript + TanStack Query + vitest (frontend).

**Spec:** `docs/superpowers/specs/2026-09-21-ingredient-identity-judge-design.md` (phase 1 only; the LLM judge is phase 2 and is not in this plan).

## Global Constraints

- Branch `ingredient-verdicts-phase1`, in its own worktree, based on the spec branch. One PR carries the spec, this plan and the code.
- The migration only adds two tables; nothing existing changes. No LLM, no API key, no network calls in phase 1.
- Verdicts are global. A person's decision in `ingredient_merge_decisions` always overrides a verdict. A `rules` row is never overwritten by any other source.
- Manual grocery items are never merged. Names containing " or " are alternatives and never equal a name without it.
- Phase 1 records rules verdicts synchronously inside the recipe save transaction (they are cheap and deterministic, so no queue); the spec's background queue arrives with the judge in phase 2.
- The `ingredient-parser`/experiment code is gone; do not recreate it.
- Backend tests run against the dev database. A worktree has no `.env`, so load the main checkout's: `set -a; . /home/bash/Dev/tablewise/.env; set +a` before every `go test`. Confirm tests ran (no `SKIP`).
- Test ingredient names carry a `-<uuid>` suffix because `ingredients.name` is unique and shared with real dev data.
- Commit after each task, one commit per task, ending with `Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>`.
- `internal/recipes/service.go` is not `gofmt`-clean on `main` (unrelated struct alignment); do not reformat it. Run `gofmt -l` and ignore only that file.

## File Structure

**Backend, create**
- `backend/migrations/000030_ingredient_pair_verdicts.up.sql` / `.down.sql`
- `backend/internal/identity/matchkey.go`, `matchkey_test.go`
- `backend/internal/identity/store.go`, `store_test.go`, `testdb_test.go`
- `backend/internal/grocery/verdicts.go`, `verdict_merge_test.go`
- `backend/internal/grocery/undo_auto_merge_test.go`
- `backend/internal/recipes/identity_verdict_test.go`

**Backend, modify**
- `backend/internal/recipes/service.go`: `resolveIngredient` reports whether it created the ingredient; `insertIngredientLines` records rules verdicts.
- `backend/internal/grocery/generate.go`: call `applyVerdictMerges`.
- `backend/internal/grocery/service.go`: `List.AutoMerges`; `loadList` loads it; `UndoAutoMerge`.
- `backend/internal/grocery/handler.go`: response field and the undo handler.
- `backend/internal/httpapi/router.go`: the undo route.
- `backend/cmd/server/main.go`: `-backfill-identity` flag.

**Frontend, modify**
- `frontend/src/lib/api.ts`, `pages/GroceryListPage.tsx`, `pages/GroceryListPage.module.css`, `pages/GroceryListPage.test.tsx`, and the fixtures in `components/LiveSync.test.tsx`, `lib/diffGroceryList.test.ts`, `lib/groceryRefresh.test.ts`.

**Docs, modify:** `docs/db-schema.md`, `docs/api-contract.md`, `docs/manual-test-checklist.md`, `docs/backlog.md`, the spec.

---

### Task 1: The tables and `MatchKey`

**Files:**
- Create: `backend/migrations/000030_ingredient_pair_verdicts.up.sql`, `backend/migrations/000030_ingredient_pair_verdicts.down.sql`
- Create: `backend/internal/identity/matchkey.go`
- Test: `backend/internal/identity/matchkey_test.go`

**Interfaces:**
- Produces: `func MatchKey(name string) string` (lower-case, deterministic, idempotent); tables `ingredient_pair_verdicts` and `grocery_list_auto_merges`.

- [ ] **Step 1: Write the failing tests**

Create `backend/internal/identity/matchkey_test.go`:

```go
package identity

import "testing"

func TestMatchKey(t *testing.T) {
	cases := []struct{ name, want string }{
		// Prep clauses are cut, and the last word is made singular.
		{"garlic cloves, minced", "garlic clove"},
		{"garlic cloves, roasted", "garlic clove"},
		{"garlic cloves, grated or minced", "garlic clove"},
		{"garlic, minced", "garlic"},
		{"garlic clove", "garlic clove"},
		{"large eggs, beaten", "large egg"},
		{"large eggs", "large egg"},
		{"eggs", "egg"},
		{"butter, melted", "butter"},
		{"kosher salt, divided", "kosher salt"},
		{"olive oil, divided, as needed", "olive oil"},
		{"extra virgin olive oil, as needed", "extra virgin olive oil"},
		{"ground black pepper, plus more to taste", "ground black pepper"},
		{"ground black pepper, divided", "ground black pepper"},
		{"pecorino Romano cheese, grated, plus more for serving", "pecorino romano cheese"},
		{"lemon, juiced and zested", "lemon"},
		{"large red bell peppers, sliced into 1/4-inch strips", "large red bell pepper"},
		{"chicken (about 3 lb), cubed", "chicken"},
		{"  Garlic Cloves,   Minced ", "garlic clove"},

		// A comma that is part of the name is left alone: only a tail made entirely of
		// prep or filler words is cut.
		{"boneless, skinless chicken breasts", "boneless, skinless chicken breast"},
		{"tomato paste, 6-oz can", "tomato paste, 6-oz can"},

		// Alternatives keep their "or", so they equal only themselves.
		{"butter or oil", "butter or oil"},
		{"red or yellow onion, sliced", "red or yellow onion"},

		// Singularizing is conservative.
		{"tomatoes", "tomato"},
		{"berries", "berry"},
		{"molasses", "molasses"},
		{"hummus", "hummus"},
		{"asparagus", "asparagus"},
		{"glass", "glass"},
		{"cheese", "cheese"},

		{"", ""},
	}
	for _, tc := range cases {
		if got := MatchKey(tc.name); got != tc.want {
			t.Errorf("MatchKey(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestMatchKey_IsIdempotent(t *testing.T) {
	for _, name := range []string{
		"garlic cloves, minced", "boneless, skinless chicken breasts", "tomato paste, 6-oz can",
		"butter or oil", "large red bell peppers, sliced into 1/4-inch strips", "berries", "olive oil, divided, as needed",
	} {
		once := MatchKey(name)
		if twice := MatchKey(once); twice != once {
			t.Errorf("MatchKey is not idempotent for %q: %q then %q", name, once, twice)
		}
	}
}

func TestMatchKey_PrepVariantsShareAKeyButDifferentIngredientsDoNot(t *testing.T) {
	same := [][2]string{
		{"garlic cloves, minced", "garlic cloves, roasted"},
		{"garlic cloves, sliced", "garlic cloves, smashed"},
		{"large eggs", "large eggs, beaten"},
		{"kosher salt", "kosher salt, divided"},
	}
	for _, pair := range same {
		if MatchKey(pair[0]) != MatchKey(pair[1]) {
			t.Errorf("%q and %q should share a key: %q vs %q", pair[0], pair[1], MatchKey(pair[0]), MatchKey(pair[1]))
		}
	}
	different := [][2]string{
		{"butter", "buttermilk"},
		{"butter", "peanut butter"},
		{"butter", "butter or oil"},
		{"ground beef", "ground pork"},
		{"kosher salt", "salt"}, // a variety merge: for the judge in phase 2, not for rules
		{"red onion", "red or yellow onion"},
	}
	for _, pair := range different {
		if MatchKey(pair[0]) == MatchKey(pair[1]) {
			t.Errorf("%q and %q must not share a key (%q)", pair[0], pair[1], MatchKey(pair[0]))
		}
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && go test ./internal/identity -run TestMatchKey -v 2>&1 | head -5`
Expected: build failure, `undefined: MatchKey`.

- [ ] **Step 3: Implement `MatchKey`**

Create `backend/internal/identity/matchkey.go`:

```go
// Package identity decides when two ingredient names are the same grocery purchase.
// MatchKey is the deterministic, offline half; verdicts are stored by store.go.
package identity

import (
	"regexp"
	"strings"
	"unicode"
)

var parentheticals = regexp.MustCompile(`\([^)]*\)`)

func setOf(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// Ordinary cooking preparation words. Chosen from general cooking vocabulary, not from any
// one household's recipes.
var prepWords = setOf(
	"chopped", "minced", "diced", "sliced", "grated", "shredded", "melted", "softened", "divided",
	"cubed", "crushed", "peeled", "sifted", "beaten", "halved", "quartered", "roasted", "toasted",
	"cooked", "drained", "rinsed", "trimmed", "thawed", "packed", "mashed", "pureed", "julienned",
	"cored", "seeded", "pitted", "zested", "juiced", "smashed", "whisked", "warmed", "chilled",
	"finely", "coarsely", "roughly", "thinly", "thickly", "freshly", "lightly", "well",
)

// Words that carry no identity: "plus more for serving", "as needed", "cut into pieces".
var fillerWords = setOf(
	"and", "or", "for", "serving", "to", "taste", "plus", "more", "about", "as", "needed", "if",
	"desired", "at", "room", "temperature", "the", "a", "of", "into", "in", "cut", "optional",
	"pieces", "strips", "cubes", "rings", "wedges", "slices", "chunks", "half", "halves",
)

func tokens(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '/' || r == '.')
	})
}

// isFiller reports whether a word is prep, filler, or a measurement ("1/4-inch", "6-oz").
func isFiller(tok string) bool {
	if prepWords[tok] || fillerWords[tok] {
		return true
	}
	for _, r := range tok {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func allPrepOrFiller(tail string) bool {
	for _, tok := range tokens(tail) {
		if !isFiller(tok) {
			return false
		}
	}
	return true
}

var keepPlural = setOf("molasses", "hummus", "asparagus", "couscous", "swiss", "watercress", "lemongrass", "grits", "citrus")

func singularWord(word string) string {
	if keepPlural[word] || len(word) <= 3 {
		return word
	}
	switch {
	case strings.HasSuffix(word, "ies"):
		return word[:len(word)-3] + "y"
	case strings.HasSuffix(word, "oes"):
		return word[:len(word)-2]
	case strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") && !strings.HasSuffix(word, "us") && !strings.HasSuffix(word, "is"):
		return word[:len(word)-1]
	}
	return word
}

// MatchKey reduces an ingredient name to what grocery matching should compare: lower-case,
// parentheses removed, a trailing prep clause cut, the last word made singular. Two names with
// the same key are the same purchase.
//
// The clause after the first comma is cut only when every word in it is prep or filler. A comma
// that is part of the name ("boneless, skinless chicken breasts") is therefore left alone and
// is left for the judge to see. A name containing " or " keeps it, so an alternative ("butter or
// oil") equals only itself and is never merged with a single ingredient.
func MatchKey(name string) string {
	s := strings.ToLower(parentheticals.ReplaceAllString(name, " "))
	s = strings.Join(strings.Fields(s), " ")
	if head, tail, found := strings.Cut(s, ","); found {
		head = strings.TrimSpace(head)
		if head != "" && allPrepOrFiller(tail) {
			s = head
		}
	}
	s = strings.Trim(s, " ,.")
	words := strings.Fields(s)
	if len(words) == 0 {
		return ""
	}
	words[len(words)-1] = singularWord(words[len(words)-1])
	return strings.Join(words, " ")
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && gofmt -l internal/identity; go vet ./internal/identity && go test ./internal/identity -v 2>&1 | grep -E "^(--- |ok|FAIL)|MatchKey\("`
Expected: `TestMatchKey`, `TestMatchKey_IsIdempotent`, `TestMatchKey_PrepVariantsShareAKeyButDifferentIngredientsDoNot` all PASS. If a row of the table fails, fix the *rule* (or, only if the expected value in the table is wrong given the rules above, the value), never by special-casing a name.

- [ ] **Step 5: Add and apply the migration**

Create `backend/migrations/000030_ingredient_pair_verdicts.up.sql`:

```sql
CREATE TABLE ingredient_pair_verdicts (
  ingredient_a_id uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  ingredient_b_id uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  verdict         text NOT NULL CHECK (verdict IN ('same', 'different', 'unsure')),
  source          text NOT NULL CHECK (source IN ('rules', 'llm')),
  reason          text NOT NULL DEFAULT '',
  model           text NOT NULL DEFAULT '',
  prompt_version  integer NOT NULL DEFAULT 0,
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (ingredient_a_id, ingredient_b_id),
  CHECK (ingredient_a_id < ingredient_b_id)
);

CREATE TABLE grocery_list_auto_merges (
  grocery_list_id      uuid NOT NULL REFERENCES grocery_lists(id) ON DELETE CASCADE,
  folded_ingredient_id uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  kept_ingredient_id   uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  source               text NOT NULL CHECK (source IN ('rules', 'llm')),
  PRIMARY KEY (grocery_list_id, folded_ingredient_id)
);
```

Create `backend/migrations/000030_ingredient_pair_verdicts.down.sql`:

```sql
DROP TABLE grocery_list_auto_merges;
DROP TABLE ingredient_pair_verdicts;
```

Run:
```bash
cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && set -a && . /home/bash/Dev/tablewise/.env && set +a
migrate -database "$DATABASE_URL" -path migrations up 2>&1 | tail -1
migrate -database "$DATABASE_URL" -path migrations down 1 2>&1 | tail -1
migrate -database "$DATABASE_URL" -path migrations up 2>&1 | tail -1
psql "$DATABASE_URL" -Atc "select count(*) from information_schema.tables where table_name in ('ingredient_pair_verdicts','grocery_list_auto_merges')"
```
Expected: `30/u ingredient_pair_verdicts`, `30/d ingredient_pair_verdicts`, `30/u ingredient_pair_verdicts`, then `2`.

- [ ] **Step 6: Commit**

```bash
cd /home/bash/Dev/tablewise-wt/verdicts-phase1
git add backend/migrations/000030_ingredient_pair_verdicts.up.sql backend/migrations/000030_ingredient_pair_verdicts.down.sql backend/internal/identity/matchkey.go backend/internal/identity/matchkey_test.go
git commit -m "Add the pair verdict tables and the MatchKey rules"
```

---

### Task 2: The verdict store

**Files:**
- Create: `backend/internal/identity/store.go`, `backend/internal/identity/testdb_test.go`
- Test: `backend/internal/identity/store_test.go`

**Interfaces:**
- Consumes: `MatchKey` (Task 1); the tables (Task 1).
- Produces: `type DB interface{ Query; Exec }` (satisfied by `pgx.Tx`, `*pgxpool.Pool`); `func OrderedPair(a, b uuid.UUID) (lo, hi uuid.UUID)`; `func RecordRulesVerdicts(ctx, db DB, newID uuid.UUID, newName string) (int64, error)`; `type BackfillResult struct{ Ingredients, Groups int; Verdicts int64 }`; `func BackfillRules(ctx, db DB) (BackfillResult, error)`.

- [ ] **Step 1: Write the test helper and the failing tests**

Create `backend/internal/identity/testdb_test.go`:

```go
package identity

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// txForTest gives every test its own transaction, rolled back at the end, so nothing is left
// in the dev database (which also holds real data).
func txForTest(t *testing.T) pgx.Tx {
	t.Helper()
	if os.Getenv("DATABASE_URL") == "" {
		_ = godotenv.Load("../../../.env")
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set; skipping test that requires Postgres")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("creating pool: %v", err)
	}
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() {
		_ = tx.Rollback(context.Background())
		pool.Close()
	})
	return tx
}

func newIngredient(t *testing.T, tx pgx.Tx, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := tx.QueryRow(context.Background(), `INSERT INTO ingredients (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatalf("creating ingredient %q: %v", name, err)
	}
	return id
}

func verdictBetween(t *testing.T, tx pgx.Tx, a, b uuid.UUID) (verdict, source string, found bool) {
	t.Helper()
	lo, hi := OrderedPair(a, b)
	err := tx.QueryRow(context.Background(),
		`SELECT verdict, source FROM ingredient_pair_verdicts WHERE ingredient_a_id = $1 AND ingredient_b_id = $2`, lo, hi,
	).Scan(&verdict, &source)
	return verdict, source, err == nil
}
```

Create `backend/internal/identity/store_test.go`:

```go
package identity

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestRecordRulesVerdicts_WritesSameOnlyForNamesWithTheSameKey(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	minced := newIngredient(t, tx, "idt-"+u+" cloves, minced")
	roasted := newIngredient(t, tx, "idt-"+u+" cloves, roasted")
	other := newIngredient(t, tx, "idt-other-"+u)
	added := newIngredient(t, tx, "idt-"+u+" cloves, sliced")

	written, err := RecordRulesVerdicts(ctx, tx, added, "idt-"+u+" cloves, sliced")
	if err != nil {
		t.Fatalf("RecordRulesVerdicts: %v", err)
	}
	if written != 2 {
		t.Errorf("written = %d, want 2 (minced and roasted)", written)
	}
	for _, sibling := range []uuid.UUID{minced, roasted} {
		if v, src, ok := verdictBetween(t, tx, added, sibling); !ok || v != "same" || src != "rules" {
			t.Errorf("verdict with a sibling = %q/%q found=%v, want same/rules", v, src, ok)
		}
	}
	if _, _, ok := verdictBetween(t, tx, added, other); ok {
		t.Error("a verdict was written for an unrelated ingredient")
	}
}

func TestRecordRulesVerdicts_IsRepeatable(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	newIngredient(t, tx, "idt-"+u+" cloves, minced")
	added := newIngredient(t, tx, "idt-"+u+" cloves, roasted")

	if _, err := RecordRulesVerdicts(ctx, tx, added, "idt-"+u+" cloves, roasted"); err != nil {
		t.Fatalf("first: %v", err)
	}
	written, err := RecordRulesVerdicts(ctx, tx, added, "idt-"+u+" cloves, roasted")
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if written != 0 {
		t.Errorf("second run wrote %d rows, want 0", written)
	}
}

func TestRecordRulesVerdicts_ReplacesAModelVerdictButNotTheOtherWayAround(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	a := newIngredient(t, tx, "idt-"+u+" cloves, minced")
	b := newIngredient(t, tx, "idt-"+u+" cloves, roasted")
	lo, hi := OrderedPair(a, b)
	if _, err := tx.Exec(ctx,
		`INSERT INTO ingredient_pair_verdicts (ingredient_a_id, ingredient_b_id, verdict, source) VALUES ($1, $2, 'unsure', 'llm')`, lo, hi,
	); err != nil {
		t.Fatalf("seeding llm verdict: %v", err)
	}

	if _, err := RecordRulesVerdicts(ctx, tx, b, "idt-"+u+" cloves, roasted"); err != nil {
		t.Fatalf("RecordRulesVerdicts: %v", err)
	}
	if v, src, _ := verdictBetween(t, tx, a, b); v != "same" || src != "rules" {
		t.Errorf("after rules: %q/%q, want same/rules (rules replace a model verdict)", v, src)
	}
}

func TestRecordRulesVerdicts_DoesNothingForAnEmptyKey(t *testing.T) {
	tx := txForTest(t)
	id := newIngredient(t, tx, "   ")
	written, err := RecordRulesVerdicts(context.Background(), tx, id, "   ")
	if err != nil || written != 0 {
		t.Errorf("written = %d err = %v, want 0 and no error", written, err)
	}
}

func TestBackfillRules_WritesEveryPairInAGroupAndIsRepeatable(t *testing.T) {
	tx := txForTest(t)
	ctx := context.Background()
	u := uuid.New().String()
	a := newIngredient(t, tx, "idb-"+u+" cloves, minced")
	b := newIngredient(t, tx, "idb-"+u+" cloves, roasted")
	c := newIngredient(t, tx, "idb-"+u+" cloves, sliced")
	lone := newIngredient(t, tx, "idb-lone-"+u)

	first, err := BackfillRules(ctx, tx)
	if err != nil {
		t.Fatalf("BackfillRules: %v", err)
	}
	if first.Groups < 1 || first.Verdicts < 3 {
		t.Errorf("result = %+v, want at least the 1 group and 3 pairs made here", first)
	}
	for _, pair := range [][2]uuid.UUID{{a, b}, {a, c}, {b, c}} {
		if v, src, ok := verdictBetween(t, tx, pair[0], pair[1]); !ok || v != "same" || src != "rules" {
			t.Errorf("group pair verdict = %q/%q found=%v, want same/rules", v, src, ok)
		}
	}
	if _, _, ok := verdictBetween(t, tx, a, lone); ok {
		t.Error("a verdict was written for an ingredient outside the group")
	}

	second, err := BackfillRules(ctx, tx)
	if err != nil {
		t.Fatalf("second BackfillRules: %v", err)
	}
	if second.Verdicts != 0 {
		t.Errorf("second run wrote %d rows, want 0", second.Verdicts)
	}
}
```

- [ ] **Step 2: Run to verify they fail**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && set -a && . /home/bash/Dev/tablewise/.env && set +a && go vet ./internal/identity 2>&1 | head -4`
Expected: `undefined: RecordRulesVerdicts` (and `OrderedPair`, `BackfillRules`).

- [ ] **Step 3: Implement the store**

Create `backend/internal/identity/store.go`:

```go
package identity

import (
	"bytes"
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB is what the store needs; both pgx.Tx and *pgxpool.Pool satisfy it.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// OrderedPair orders two ids the way the verdict and decision tables require (a < b).
func OrderedPair(a, b uuid.UUID) (lo, hi uuid.UUID) {
	if bytes.Compare(a[:], b[:]) > 0 {
		return b, a
	}
	return a, b
}

type namedIngredient struct {
	id   uuid.UUID
	name string
}

// loadIngredients reads the whole catalogue first, so no rows are open when the inserts run.
func loadIngredients(ctx context.Context, db DB) ([]namedIngredient, error) {
	rows, err := db.Query(ctx, `SELECT id, name FROM ingredients`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []namedIngredient
	for rows.Next() {
		var n namedIngredient
		if err := rows.Scan(&n.id, &n.name); err != nil {
			return nil, err
		}
		all = append(all, n)
	}
	return all, rows.Err()
}

// recordSame stores a rules verdict of "same" and returns 1 if it wrote or replaced a row. A rules
// row is left alone; a row from any other source is replaced, since rules are deterministic.
func recordSame(ctx context.Context, db DB, a, b uuid.UUID) (int64, error) {
	lo, hi := OrderedPair(a, b)
	tag, err := db.Exec(ctx,
		`INSERT INTO ingredient_pair_verdicts (ingredient_a_id, ingredient_b_id, verdict, source)
		 VALUES ($1, $2, 'same', 'rules')
		 ON CONFLICT (ingredient_a_id, ingredient_b_id) DO UPDATE
		 SET verdict = 'same', source = 'rules', reason = '', model = '', prompt_version = 0, created_at = now()
		 WHERE ingredient_pair_verdicts.source <> 'rules'`,
		lo, hi,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// RecordRulesVerdicts compares a newly created ingredient with every other ingredient and stores a
// "same" verdict for each one whose MatchKey is equal. It returns how many rows it wrote.
func RecordRulesVerdicts(ctx context.Context, db DB, newID uuid.UUID, newName string) (int64, error) {
	key := MatchKey(newName)
	if key == "" {
		return 0, nil
	}
	all, err := loadIngredients(ctx, db)
	if err != nil {
		return 0, err
	}
	var written int64
	for _, other := range all {
		if other.id == newID || MatchKey(other.name) != key {
			continue
		}
		n, err := recordSame(ctx, db, newID, other.id)
		if err != nil {
			return written, err
		}
		written += n
	}
	return written, nil
}

// BackfillResult reports what BackfillRules did.
type BackfillResult struct {
	Ingredients int   // ingredients looked at
	Groups      int   // groups of two or more ingredients sharing a key
	Verdicts    int64 // verdict rows written or replaced
}

// BackfillRules writes a "same" verdict for every pair of existing ingredients that share a key.
// It is safe to run repeatedly: a second run writes nothing.
func BackfillRules(ctx context.Context, db DB) (BackfillResult, error) {
	all, err := loadIngredients(ctx, db)
	if err != nil {
		return BackfillResult{}, err
	}
	result := BackfillResult{Ingredients: len(all)}
	byKey := map[string][]uuid.UUID{}
	for _, ing := range all {
		if key := MatchKey(ing.name); key != "" {
			byKey[key] = append(byKey[key], ing.id)
		}
	}
	for _, ids := range byKey {
		if len(ids) < 2 {
			continue
		}
		result.Groups++
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				n, err := recordSame(ctx, db, ids[i], ids[j])
				if err != nil {
					return result, err
				}
				result.Verdicts += n
			}
		}
	}
	return result, nil
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && set -a && . /home/bash/Dev/tablewise/.env && set +a && gofmt -l internal/identity; go vet ./internal/identity && go test ./internal/identity -count=1 -v 2>&1 | grep -E "^(--- |ok|FAIL|SKIP)"`
Expected: every test PASS, `ok`, and no `SKIP`.

- [ ] **Step 5: Commit**

```bash
cd /home/bash/Dev/tablewise-wt/verdicts-phase1
git add backend/internal/identity
git commit -m "Add the pair verdict store: rules verdicts for a new ingredient, and a backfill"
```

---

### Task 3: Record rules verdicts when a recipe creates an ingredient

**Files:**
- Modify: `backend/internal/recipes/service.go` (`insertIngredientLines`, `resolveIngredient`)
- Test: `backend/internal/recipes/identity_verdict_test.go`

**Interfaces:**
- Consumes: `identity.RecordRulesVerdicts`, `identity.OrderedPair` (Task 2); recipes test helpers `testPool`, `createTestUser`, `ensureUnit`, `cleanupRecipe` (existing).
- Produces: a `same`/`rules` verdict row for every pair (new ingredient, existing ingredient with the same key), written in the save transaction.

- [ ] **Step 1: Write the failing test**

Create `backend/internal/recipes/identity_verdict_test.go`:

```go
package recipes

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tablewise/backend/internal/identity"
)

func verdictRow(t *testing.T, pool *pgxpool.Pool, a, b uuid.UUID) (verdict, source string, found bool) {
	t.Helper()
	lo, hi := identity.OrderedPair(a, b)
	err := pool.QueryRow(context.Background(),
		`SELECT verdict, source FROM ingredient_pair_verdicts WHERE ingredient_a_id = $1 AND ingredient_b_id = $2`, lo, hi,
	).Scan(&verdict, &source)
	return verdict, source, err == nil
}

func ingredientIDByName(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM ingredients WHERE name = $1`, name).Scan(&id); err != nil {
		t.Fatalf("finding ingredient %q: %v", name, err)
	}
	return id
}

func createWithIngredient(t *testing.T, pool *pgxpool.Pool, svc *Service, userID uuid.UUID, in IngredientInput) Recipe {
	t.Helper()
	recipe, err := svc.Create(context.Background(), userID, CreateInput{
		Title: "Verdict test", Instructions: []string{"Cook."}, Servings: 1, MealTypes: []string{"dinner"},
		Ingredients: []IngredientInput{in},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	cleanupRecipe(t, pool, recipe.ID)
	return recipe
}

func TestCreate_NewIngredientWithTheSameKeyGetsARulesVerdict(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	first := "vrd-" + u + " cloves, minced"
	second := "vrd-" + u + " cloves, roasted"
	unrelated := "vrd-unrelated-" + u

	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: first, Quantity: 1, Unit: "gram"})
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: second, Quantity: 1, Unit: "gram"})
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: unrelated, Quantity: 1, Unit: "gram"})

	firstID, secondID, unrelatedID := ingredientIDByName(t, pool, first), ingredientIDByName(t, pool, second), ingredientIDByName(t, pool, unrelated)
	if v, src, ok := verdictRow(t, pool, firstID, secondID); !ok || v != "same" || src != "rules" {
		t.Errorf("verdict between the prep variants = %q/%q found=%v, want same/rules", v, src, ok)
	}
	if _, _, ok := verdictRow(t, pool, firstID, unrelatedID); ok {
		t.Error("a verdict was written for an unrelated ingredient")
	}
}

func TestCreate_ReusingAnExistingIngredientWritesNoVerdicts(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	name := "vrd-reuse-" + u + " cloves, minced"
	sibling := "vrd-reuse-" + u + " cloves, roasted"
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: sibling, Quantity: 1, Unit: "gram"})
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: name, Quantity: 1, Unit: "gram"})
	id := ingredientIDByName(t, pool, name)

	var before int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM ingredient_pair_verdicts WHERE ingredient_a_id = $1 OR ingredient_b_id = $1`, id).Scan(&before)
	if _, err := pool.Exec(context.Background(), `DELETE FROM ingredient_pair_verdicts WHERE ingredient_a_id = $1 OR ingredient_b_id = $1`, id); err != nil {
		t.Fatalf("clearing verdicts: %v", err)
	}

	// Reusing the ingredient by id (a confirmed suggestion) creates nothing, so nothing is recorded.
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientID: &id, IngredientName: name, Quantity: 2, Unit: "gram"})

	var after int
	pool.QueryRow(context.Background(), `SELECT count(*) FROM ingredient_pair_verdicts WHERE ingredient_a_id = $1 OR ingredient_b_id = $1`, id).Scan(&after)
	if before < 1 || after != 0 {
		t.Errorf("verdict rows: before clearing %d (want at least 1), after reuse %d (want 0)", before, after)
	}
}

func TestCreate_SavingAgainWithTheSameNameWritesNoDuplicateVerdicts(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	ensureUnit(t, pool, "gram", "g", "weight", 1)
	u := uuid.New().String()
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: "vrd-twice-" + u + " cloves, minced", Quantity: 1, Unit: "gram"})
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: "vrd-twice-" + u + " cloves, roasted", Quantity: 1, Unit: "gram"})
	// The same name again upserts the existing row, so the ingredient is not newly created.
	createWithIngredient(t, pool, svc, userID, IngredientInput{IngredientName: "vrd-twice-" + u + " cloves, roasted", Quantity: 2, Unit: "gram"})

	var rows int
	pool.QueryRow(context.Background(),
		`SELECT count(*) FROM ingredient_pair_verdicts v JOIN ingredients a ON a.id = v.ingredient_a_id WHERE a.name LIKE $1`,
		"vrd-twice-"+u+"%").Scan(&rows)
	if rows != 1 {
		t.Errorf("verdict rows for the pair = %d, want exactly 1", rows)
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && set -a && . /home/bash/Dev/tablewise/.env && set +a && go test ./internal/recipes -run 'TestCreate_NewIngredientWithTheSameKey|TestCreate_Reusing|TestCreate_SavingAgain' -count=1 2>&1 | grep -E "^(--- FAIL|FAIL|ok)|want"`
Expected: `TestCreate_NewIngredientWithTheSameKeyGetsARulesVerdict` FAILS (no verdict row). The other two may pass vacuously until the hook exists; they guard against over-recording afterwards.

- [ ] **Step 3: Make `resolveIngredient` report whether it created the ingredient**

In `backend/internal/recipes/service.go`, replace `resolveIngredient` with:

```go
// resolveIngredient implements FR7a: a confirmed ingredientId reuses that
// row; otherwise the ingredient is upserted by name, so the unique
// constraint on ingredients.name naturally reuses an existing row with a
// matching name instead of erroring. created reports whether this call
// inserted the row (an upsert onto an existing name does not count).
func resolveIngredient(ctx context.Context, tx pgx.Tx, line IngredientInput) (id uuid.UUID, name string, created bool, err error) {
	if line.IngredientID != nil {
		err := tx.QueryRow(ctx, `SELECT name FROM ingredients WHERE id = $1`, *line.IngredientID).Scan(&name)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return uuid.UUID{}, "", false, validationErrorf("ingredientId %q does not exist", *line.IngredientID)
			}
			return uuid.UUID{}, "", false, err
		}
		return *line.IngredientID, name, false, nil
	}

	err = tx.QueryRow(ctx,
		`INSERT INTO ingredients (name) VALUES ($1)
		 ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		 RETURNING id, (xmax = 0)`,
		line.IngredientName,
	).Scan(&id, &created)
	if err != nil {
		return uuid.UUID{}, "", false, err
	}
	return id, line.IngredientName, created, nil
}
```

- [ ] **Step 4: Record verdicts in `insertIngredientLines`**

In `insertIngredientLines`, change the call and add the hook. The block currently reads:

```go
		ingredientID, canonicalName, err := resolveIngredient(ctx, tx, line)
		if err != nil {
			return nil, err
		}
```

Replace it with:

```go
		ingredientID, canonicalName, created, err := resolveIngredient(ctx, tx, line)
		if err != nil {
			return nil, err
		}
		// A brand-new ingredient is compared with the rest of the catalogue by the rules, in the same
		// transaction: a "same" verdict for every ingredient that differs only in preparation.
		if created {
			if _, err := identity.RecordRulesVerdicts(ctx, tx, ingredientID, canonicalName); err != nil {
				return nil, err
			}
		}
```

Add `"tablewise/backend/internal/identity"` to the imports of `service.go` (with the other `tablewise/backend/...` imports, if any, otherwise in the block after the third-party imports).

- [ ] **Step 5: Run the tests to verify they pass**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && set -a && . /home/bash/Dev/tablewise/.env && set +a && go vet ./... && go test ./internal/recipes -count=1 2>&1 | tail -4 && go test ./internal/recipes -count=1 -run 'TestCreate_NewIngredientWithTheSameKey|TestCreate_Reusing|TestCreate_SavingAgain' -v 2>&1 | grep -E "^--- "`
Expected: the whole `recipes` package passes and the three new tests PASS.

- [ ] **Step 6: Commit**

```bash
cd /home/bash/Dev/tablewise-wt/verdicts-phase1
git add backend/internal/recipes
git commit -m "Record rules verdicts when a recipe creates a new ingredient"
```

---

### Task 4: Merge on verdicts when a list is generated

**Files:**
- Create: `backend/internal/grocery/verdicts.go`
- Modify: `backend/internal/grocery/generate.go`, `backend/internal/grocery/service.go` (`List`, `loadList`), `backend/internal/grocery/handler.go`
- Test: `backend/internal/grocery/verdict_merge_test.go`

**Interfaces:**
- Consumes: the tables (Task 1); `mergeItemsForIngredients(ctx, tx queryer, listID uuid.UUID, ingredientIDs []uuid.UUID, keepIngredientID uuid.UUID) error`, `sortIDs`, `queryer` (existing); test helpers `testPool`, `createTestUser`, `createTestWeek`, `ensureUnit`, `createTestIngredient`, `createTestRecipeWithIngredient`, `addPlanSlot` (existing).
- Produces: `type AutoMerge struct{ FoldedIngredientID uuid.UUID; FoldedName, KeptName, Source string }`; `List.AutoMerges []AutoMerge`; JSON `autoMerges: [{foldedIngredientId, foldedName, keptName, source}]` (always an array); `func applyVerdictMerges(ctx, tx queryer, userID, listID uuid.UUID) error`.

- [ ] **Step 1: Write the failing tests**

Create `backend/internal/grocery/verdict_merge_test.go`:

```go
package grocery

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type verdictFixture struct {
	pool   *pgxpool.Pool
	svc    *Service
	userID uuid.UUID
	planID uuid.UUID
	cupID  uuid.UUID
	suffix string
}

func newVerdictFixture(t *testing.T) verdictFixture {
	t.Helper()
	pool := testPool(t)
	userID := createTestUser(t, pool)
	return verdictFixture{
		pool: pool, svc: NewService(pool), userID: userID,
		planID: createTestWeek(t, pool, userID),
		cupID:  ensureUnit(t, pool, "cup", "c", "volume", 236.588),
		suffix: uuid.New().String(),
	}
}

// planned creates an ingredient and puts a recipe needing qty cups of it on the plan.
func (f verdictFixture) planned(t *testing.T, name string, qty float64) uuid.UUID {
	t.Helper()
	ingredientID := createTestIngredient(t, f.pool, name+"-"+f.suffix)
	recipe := createTestRecipeWithIngredient(t, f.pool, f.userID, ingredientID, f.cupID, qty)
	addPlanSlot(t, f.pool, f.planID, recipe, 0, "dinner", 1)
	return ingredientID
}

func (f verdictFixture) verdict(t *testing.T, a, b uuid.UUID, verdict, source string) {
	t.Helper()
	lo, hi := sortIDs(a, b)
	if _, err := f.pool.Exec(context.Background(),
		`INSERT INTO ingredient_pair_verdicts (ingredient_a_id, ingredient_b_id, verdict, source) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (ingredient_a_id, ingredient_b_id) DO UPDATE SET verdict = EXCLUDED.verdict, source = EXCLUDED.source`,
		lo, hi, verdict, source,
	); err != nil {
		t.Fatalf("storing verdict: %v", err)
	}
}

func (f verdictFixture) personSeparate(t *testing.T, a, b uuid.UUID) {
	t.Helper()
	lo, hi := sortIDs(a, b)
	if _, err := f.pool.Exec(context.Background(),
		`INSERT INTO ingredient_merge_decisions (user_id, ingredient_a_id, ingredient_b_id, decision) VALUES ($1, $2, $3, 'separate')`,
		f.userID, lo, hi,
	); err != nil {
		t.Fatalf("storing decision: %v", err)
	}
}

func (f verdictFixture) generate(t *testing.T) List {
	t.Helper()
	list, err := f.svc.Generate(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return list
}

func names(items []Item) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.IngredientName
	}
	return out
}

func TestGenerate_MergesIngredientsWithASameVerdictAndKeepsTheShorterName(t *testing.T) {
	f := newVerdictFixture(t)
	short := f.planned(t, "eggs", 2)
	long := f.planned(t, "large eggs", 1)
	f.verdict(t, short, long, "same", "rules")

	list := f.generate(t)

	if len(list.Items) != 1 {
		t.Fatalf("items = %v, want 1 merged line", names(list.Items))
	}
	if list.Items[0].IngredientName != "eggs-"+f.suffix || list.Items[0].Quantity != 3 || list.Items[0].Unit != "cup" {
		t.Errorf("item = %+v, want 3 cup of the shorter name", list.Items[0])
	}
	if len(list.AutoMerges) != 1 {
		t.Fatalf("AutoMerges = %+v, want 1", list.AutoMerges)
	}
	m := list.AutoMerges[0]
	if m.FoldedIngredientID != long || m.FoldedName != "large eggs-"+f.suffix || m.KeptName != "eggs-"+f.suffix || m.Source != "rules" {
		t.Errorf("AutoMerge = %+v, want the long name folded into the short one, source rules", m)
	}
}

func TestGetForPlan_ReturnsWhatWasCombinedAutomatically(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	f.generate(t)

	got, err := f.svc.GetForPlan(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("GetForPlan: %v", err)
	}
	if len(got.AutoMerges) != 1 {
		t.Errorf("AutoMerges = %+v, want 1 (returned on read, not only on generate)", got.AutoMerges)
	}
}

func TestGenerate_WithoutAVerdictNothingIsMerged(t *testing.T) {
	f := newVerdictFixture(t)
	f.planned(t, "eggs", 1)
	f.planned(t, "large eggs", 1)

	list := f.generate(t)
	if len(list.Items) != 2 || len(list.AutoMerges) != 0 {
		t.Errorf("items = %v, AutoMerges = %+v, want 2 lines and none combined", names(list.Items), list.AutoMerges)
	}
}

func TestGenerate_MergesAConnectedGroupAsAWhole(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "garlic cloves", 1)
	b := f.planned(t, "garlic cloves, minced", 1)
	c := f.planned(t, "garlic cloves, roasted", 1)
	// Only a chain: a~b and b~c. The group is still one purchase.
	f.verdict(t, a, b, "same", "rules")
	f.verdict(t, b, c, "same", "rules")

	list := f.generate(t)

	if len(list.Items) != 1 || list.Items[0].Quantity != 3 {
		t.Fatalf("items = %+v, want one line of 3 cups", list.Items)
	}
	if list.Items[0].IngredientName != "garlic cloves-"+f.suffix {
		t.Errorf("kept name = %q, want the shortest, %q", list.Items[0].IngredientName, "garlic cloves-"+f.suffix)
	}
	if len(list.AutoMerges) != 2 {
		t.Errorf("AutoMerges = %+v, want 2 folded names", list.AutoMerges)
	}
}

func TestGenerate_APersonsKeepSeparateBeatsAVerdict(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	f.personSeparate(t, a, b)

	list := f.generate(t)
	if len(list.Items) != 2 || len(list.AutoMerges) != 0 {
		t.Errorf("items = %v, AutoMerges = %+v, want the person's decision to keep 2 lines", names(list.Items), list.AutoMerges)
	}
}

func TestGenerate_LeavesAGroupAloneWhenItContainsADifferentVerdict(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "onion", 1)
	b := f.planned(t, "red onion", 1)
	c := f.planned(t, "yellow onion", 1)
	f.verdict(t, a, b, "same", "rules")
	f.verdict(t, a, c, "same", "rules")
	f.verdict(t, b, c, "different", "llm") // b and c must stay apart, so the group cannot merge as a whole

	list := f.generate(t)
	if len(list.Items) != 3 || len(list.AutoMerges) != 0 {
		t.Errorf("items = %v, AutoMerges = %+v, want the conflicted group left for a person", names(list.Items), list.AutoMerges)
	}
}

func TestGenerate_NeverMergesManualItems(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	list := f.generate(t)
	if _, err := f.svc.AddManualItem(context.Background(), f.userID, list.ID, "large eggs-"+f.suffix, 6, ""); err != nil {
		t.Fatalf("AddManualItem: %v", err)
	}

	regenerated := f.generate(t)
	manual := 0
	for _, item := range regenerated.Items {
		if item.IsManual {
			manual++
		}
	}
	if manual != 1 || len(regenerated.Items) != 2 {
		t.Errorf("items = %+v, want the merged plan line plus the untouched manual item", regenerated.Items)
	}
}

func TestGenerate_RebuildsTheAutoMergeRecordEveryTime(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	if len(f.generate(t).AutoMerges) != 1 {
		t.Fatal("setup: expected one automatic merge")
	}

	f.personSeparate(t, a, b)
	again := f.generate(t)
	if len(again.AutoMerges) != 0 || len(again.Items) != 2 {
		t.Errorf("items = %v, AutoMerges = %+v, want none after a person said keep separate", names(again.Items), again.AutoMerges)
	}
}

func TestApprove_IsNotBlockedByAutomaticMerges(t *testing.T) {
	f := newVerdictFixture(t)
	// Names similar enough that they would raise a prompt if they were not merged.
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	list := f.generate(t)

	approved, err := f.svc.Approve(context.Background(), f.userID, list.ID)
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if approved.Status != "approved" {
		t.Errorf("Status = %q, want approved", approved.Status)
	}
}
```

- [ ] **Step 2: Run to verify they fail**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && set -a && . /home/bash/Dev/tablewise/.env && set +a && go vet ./internal/grocery 2>&1 | head -4`
Expected: `list.AutoMerges undefined (type List has no field or method AutoMerges)`.

- [ ] **Step 3: Add the `AutoMerge` type and the field**

In `backend/internal/grocery/service.go`, add above `type List struct`:

```go
// AutoMerge records that two ingredients on a list were combined because a stored verdict says
// they are one purchase, so the page can say so after the merged line is gone.
type AutoMerge struct {
	FoldedIngredientID uuid.UUID
	FoldedName         string
	KeptName           string
	Source             string // "rules" or "llm"
}
```

and add a field to `List` (after `AutoRegenerate`):

```go
	AutoMerges []AutoMerge
```

- [ ] **Step 4: Load the record in `loadList`**

In `loadList`, immediately before its final `return list, nil`, add:

```go
	merges, err := s.pool.Query(ctx,
		`SELECT m.folded_ingredient_id, fi.name, ki.name, m.source
		 FROM grocery_list_auto_merges m
		 JOIN ingredients fi ON fi.id = m.folded_ingredient_id
		 JOIN ingredients ki ON ki.id = m.kept_ingredient_id
		 WHERE m.grocery_list_id = $1
		 ORDER BY ki.name, fi.name`,
		listID,
	)
	if err != nil {
		return List{}, err
	}
	defer merges.Close()
	list.AutoMerges = []AutoMerge{}
	for merges.Next() {
		var m AutoMerge
		if err := merges.Scan(&m.FoldedIngredientID, &m.FoldedName, &m.KeptName, &m.Source); err != nil {
			return List{}, err
		}
		list.AutoMerges = append(list.AutoMerges, m)
	}
	if err := merges.Err(); err != nil {
		return List{}, err
	}
```

- [ ] **Step 5: Implement `applyVerdictMerges`**

Create `backend/internal/grocery/verdicts.go`:

```go
package grocery

import (
	"bytes"
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"
)

type idPair struct{ lo, hi uuid.UUID }

func pairOf(a, b uuid.UUID) idPair {
	lo, hi := sortIDs(a, b)
	return idPair{lo, hi}
}

type verdictEdge struct {
	a, b   uuid.UUID
	source string
}

// listIngredients returns the ingredient of every plan-derived (non-manual) item on the list.
func listIngredients(ctx context.Context, tx queryer, listID uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := tx.Query(ctx,
		`SELECT DISTINCT gli.ingredient_id, i.name
		 FROM grocery_list_items gli JOIN ingredients i ON i.id = gli.ingredient_id
		 WHERE gli.grocery_list_id = $1 AND gli.is_manual = false`,
		listID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[uuid.UUID]string{}
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		names[id] = name
	}
	return names, rows.Err()
}

// loadVerdicts returns the "same" edges and the pairs that must stay apart, among the given ingredients.
func loadVerdicts(ctx context.Context, tx queryer, ids []uuid.UUID) (same []verdictEdge, apart map[idPair]bool, err error) {
	apart = map[idPair]bool{}
	rows, err := tx.Query(ctx,
		`SELECT ingredient_a_id, ingredient_b_id, verdict, source FROM ingredient_pair_verdicts
		 WHERE ingredient_a_id = ANY($1) AND ingredient_b_id = ANY($1)`,
		ids,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a, b uuid.UUID
		var verdict, source string
		if err := rows.Scan(&a, &b, &verdict, &source); err != nil {
			return nil, nil, err
		}
		switch verdict {
		case "same":
			same = append(same, verdictEdge{a, b, source})
		case "different":
			apart[pairOf(a, b)] = true
		}
	}
	return same, apart, rows.Err()
}

// loadPersonSeparates adds the pairs this person has said to keep separate.
func loadPersonSeparates(ctx context.Context, tx queryer, userID uuid.UUID, ids []uuid.UUID, apart map[idPair]bool) (map[idPair]bool, error) {
	separates := map[idPair]bool{}
	rows, err := tx.Query(ctx,
		`SELECT ingredient_a_id, ingredient_b_id FROM ingredient_merge_decisions
		 WHERE user_id = $1 AND decision = 'separate' AND ingredient_a_id = ANY($2) AND ingredient_b_id = ANY($2)`,
		userID, ids,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a, b uuid.UUID
		if err := rows.Scan(&a, &b); err != nil {
			return nil, err
		}
		separates[pairOf(a, b)] = true
		apart[pairOf(a, b)] = true
	}
	return separates, rows.Err()
}

// shorterName reports whether ingredient a's name should win over b's: fewer words, then fewer
// characters, then the lower id, so the choice is stable.
func shorterName(names map[uuid.UUID]string, a, b uuid.UUID) bool {
	wa, wb := len(strings.Fields(names[a])), len(strings.Fields(names[b]))
	if wa != wb {
		return wa < wb
	}
	if len(names[a]) != len(names[b]) {
		return len(names[a]) < len(names[b])
	}
	return bytes.Compare(a[:], b[:]) < 0
}

// applyVerdictMerges combines the ingredients on the list that stored "same" verdicts connect, as
// whole groups, and records what it combined. It runs after a person's own merge decisions have been
// applied. A person's "keep separate" beats a verdict, and a group that contains a pair that must stay
// apart (a person's keep-separate or a "different" verdict) is left alone for a person to decide.
func applyVerdictMerges(ctx context.Context, tx queryer, userID, listID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM grocery_list_auto_merges WHERE grocery_list_id = $1`, listID); err != nil {
		return err
	}

	names, err := listIngredients(ctx, tx, listID)
	if err != nil || len(names) < 2 {
		return err
	}
	ids := make([]uuid.UUID, 0, len(names))
	for id := range names {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return bytes.Compare(ids[i][:], ids[j][:]) < 0 })

	same, apart, err := loadVerdicts(ctx, tx, ids)
	if err != nil {
		return err
	}
	separates, err := loadPersonSeparates(ctx, tx, userID, ids, apart)
	if err != nil {
		return err
	}

	// Union-find over the "same" edges a person has not vetoed.
	parent := map[uuid.UUID]uuid.UUID{}
	var find func(uuid.UUID) uuid.UUID
	find = func(x uuid.UUID) uuid.UUID {
		if p, ok := parent[x]; ok && p != x {
			parent[x] = find(p)
			return parent[x]
		}
		parent[x] = x
		return x
	}
	var used []verdictEdge
	for _, e := range same {
		if separates[pairOf(e.a, e.b)] {
			continue
		}
		used = append(used, e)
		if ra, rb := find(e.a), find(e.b); ra != rb {
			parent[ra] = rb
		}
	}

	groups := map[uuid.UUID][]uuid.UUID{}
	for _, id := range ids {
		if _, ok := parent[id]; ok {
			groups[find(id)] = append(groups[find(id)], id)
		}
	}
	nonRules := map[uuid.UUID]bool{}
	for _, e := range used {
		if e.source != "rules" {
			nonRules[find(e.a)] = true
		}
	}

	roots := make([]uuid.UUID, 0, len(groups))
	for root := range groups {
		roots = append(roots, root)
	}
	sort.Slice(roots, func(i, j int) bool { return bytes.Compare(roots[i][:], roots[j][:]) < 0 })

	for _, root := range roots {
		members := groups[root]
		if len(members) < 2 {
			continue
		}
		conflict := false
		for i := 0; i < len(members) && !conflict; i++ {
			for j := i + 1; j < len(members); j++ {
				if apart[pairOf(members[i], members[j])] {
					conflict = true
					break
				}
			}
		}
		if conflict {
			continue
		}

		keep := members[0]
		for _, m := range members[1:] {
			if shorterName(names, m, keep) {
				keep = m
			}
		}
		if err := mergeItemsForIngredients(ctx, tx, listID, members, keep); err != nil {
			return err
		}
		source := "rules"
		if nonRules[root] {
			source = "llm"
		}
		for _, m := range members {
			if m == keep {
				continue
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO grocery_list_auto_merges (grocery_list_id, folded_ingredient_id, kept_ingredient_id, source) VALUES ($1, $2, $3, $4)`,
				listID, m, keep, source,
			); err != nil {
				return err
			}
		}
	}
	return nil
}
```

- [ ] **Step 6: Call it from `Generate`**

In `backend/internal/grocery/generate.go`, directly after the `applyExistingMergeDecisions` block:

```go
	if err := applyExistingMergeDecisions(ctx, tx, userID, listID); err != nil {
		return List{}, err
	}
```

add:

```go
	if err := applyVerdictMerges(ctx, tx, userID, listID); err != nil {
		return List{}, err
	}
```

- [ ] **Step 7: Return it from the API**

In `backend/internal/grocery/handler.go`, add above `type listResponse struct`:

```go
type autoMergeResponse struct {
	FoldedIngredientID string `json:"foldedIngredientId"`
	FoldedName         string `json:"foldedName"`
	KeptName           string `json:"keptName"`
	Source             string `json:"source"`
}
```

add `AutoMerges []autoMergeResponse `json:"autoMerges"`` as the last field of `listResponse`, and in `toListResponse` build it before the return:

```go
	autoMerges := make([]autoMergeResponse, len(l.AutoMerges))
	for i, m := range l.AutoMerges {
		autoMerges[i] = autoMergeResponse{
			FoldedIngredientID: m.FoldedIngredientID.String(), FoldedName: m.FoldedName, KeptName: m.KeptName, Source: m.Source,
		}
	}
```

and set `AutoMerges: autoMerges,` in the returned `listResponse` literal.

- [ ] **Step 8: Run the tests to verify they pass**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && set -a && . /home/bash/Dev/tablewise/.env && set +a && gofmt -l internal/grocery; go vet ./... && go test ./internal/grocery -count=1 2>&1 | tail -3; go test ./internal/grocery -count=1 -v -run 'TestGenerate_Merges|TestGetForPlan_ReturnsWhatWas|TestGenerate_Without|TestGenerate_APersons|TestGenerate_LeavesAGroup|TestGenerate_NeverMerges|TestGenerate_Rebuilds|TestApprove_IsNotBlocked' 2>&1 | grep -E "^--- "`
Expected: the whole `grocery` package passes, and all 9 new tests PASS. If `TestApprove_IsNotBlockedByAutomaticMerges` fails, print `ListAmbiguities` for the list to see which pair remains.

- [ ] **Step 9: Commit**

```bash
cd /home/bash/Dev/tablewise-wt/verdicts-phase1
git add backend/internal/grocery
git commit -m "Merge ingredients that a stored verdict says are one purchase when a list is generated"
```

---

### Task 5: Undo an automatic merge

**Files:**
- Modify: `backend/internal/grocery/service.go` (add `UndoAutoMerge`), `backend/internal/grocery/handler.go` (add handler), `backend/internal/httpapi/router.go`
- Test: `backend/internal/grocery/undo_auto_merge_test.go`

**Interfaces:**
- Consumes: `applyVerdictMerges`/`AutoMerge` (Task 4); `listTarget`, `checkListOwnership`, `sortIDs`, `Service.Generate`, `joinHousehold` test helper (existing).
- Produces: `func (s *Service) UndoAutoMerge(ctx context.Context, userID, listID, foldedIngredientID uuid.UUID) (List, error)`; route `POST /api/v1/grocery-lists/{id}/auto-merges/{foldedIngredientId}/undo` returning the regenerated list (200); `ErrNotFound` when there is no such automatic merge on the list.

- [ ] **Step 1: Write the failing tests**

Create `backend/internal/grocery/undo_auto_merge_test.go`:

```go
package grocery

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestUndoAutoMerge_SplitsTheListAndSticksForEveryHouseholdMember(t *testing.T) {
	f := newVerdictFixture(t)
	partner := createTestUser(t, f.pool)
	joinHousehold(t, f.pool, f.userID, partner)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	merged := f.generate(t)
	if len(merged.AutoMerges) != 1 {
		t.Fatal("setup: expected one automatic merge")
	}

	undone, err := f.svc.UndoAutoMerge(context.Background(), f.userID, merged.ID, b)
	if err != nil {
		t.Fatalf("UndoAutoMerge: %v", err)
	}
	if len(undone.Items) != 2 || len(undone.AutoMerges) != 0 {
		t.Errorf("items = %v, AutoMerges = %+v, want the two lines back and nothing combined", names(undone.Items), undone.AutoMerges)
	}

	// It sticks: regenerating as either member keeps the lines apart.
	for _, who := range []uuid.UUID{f.userID, partner} {
		list, err := f.svc.Generate(context.Background(), who, f.planID)
		if err != nil {
			t.Fatalf("Generate as %v: %v", who, err)
		}
		if len(list.Items) != 2 || len(list.AutoMerges) != 0 {
			t.Errorf("regenerated as %v: items = %v, AutoMerges = %+v, want 2 lines", who, names(list.Items), list.AutoMerges)
		}
	}
}

func TestUndoAutoMerge_UnknownFoldedIngredientIsNotFound(t *testing.T) {
	f := newVerdictFixture(t)
	f.planned(t, "eggs", 1)
	list := f.generate(t)

	_, err := f.svc.UndoAutoMerge(context.Background(), f.userID, list.ID, uuid.New())
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestUndoAutoMerge_ForbiddenForSomeoneOutsideTheHousehold(t *testing.T) {
	f := newVerdictFixture(t)
	a := f.planned(t, "eggs", 1)
	b := f.planned(t, "large eggs", 1)
	f.verdict(t, a, b, "same", "rules")
	list := f.generate(t)
	outsider := createTestUser(t, f.pool)

	_, err := f.svc.UndoAutoMerge(context.Background(), outsider, list.ID, b)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("err = %v, want ErrForbidden", err)
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && set -a && . /home/bash/Dev/tablewise/.env && set +a && go vet ./internal/grocery 2>&1 | head -3`
Expected: `f.svc.UndoAutoMerge undefined`.

- [ ] **Step 3: Implement `UndoAutoMerge`**

Append to `backend/internal/grocery/verdicts.go`:

```go
// UndoAutoMerge splits an automatic merge. It records "keep separate" for the folded and kept
// ingredients for every current member of the caller's household (a person's decisions are stored
// per user, so recording it only for the caller would let a partner's next regeneration merge the
// pair again), then regenerates the list. It does not cover a member who joins later.
func (s *Service) UndoAutoMerge(ctx context.Context, userID, listID, foldedIngredientID uuid.UUID) (List, error) {
	if err := checkListOwnership(ctx, s.pool, userID, listID); err != nil {
		return List{}, err
	}
	var keptID uuid.UUID
	err := s.pool.QueryRow(ctx,
		`SELECT kept_ingredient_id FROM grocery_list_auto_merges WHERE grocery_list_id = $1 AND folded_ingredient_id = $2`,
		listID, foldedIngredientID,
	).Scan(&keptID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return List{}, ErrNotFound
		}
		return List{}, err
	}

	lo, hi := sortIDs(foldedIngredientID, keptID)
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO ingredient_merge_decisions (user_id, ingredient_a_id, ingredient_b_id, decision, keep_ingredient_id)
		 SELECT hm.user_id, $2, $3, 'separate', NULL
		 FROM household_members hm
		 WHERE hm.household_id = (SELECT household_id FROM household_members WHERE user_id = $1)
		 ON CONFLICT (user_id, ingredient_a_id, ingredient_b_id)
		 DO UPDATE SET decision = 'separate', keep_ingredient_id = NULL`,
		userID, lo, hi,
	); err != nil {
		return List{}, err
	}

	planID, _, err := listTarget(ctx, s.pool, listID)
	if err != nil {
		return List{}, err
	}
	return s.Generate(ctx, userID, planID)
}
```

and add `"errors"` and `"github.com/jackc/pgx/v5"` to the import block of `verdicts.go`.

- [ ] **Step 4: Add the handler and the route**

In `backend/internal/grocery/handler.go`, add (next to `DeleteList`):

```go
func (h *Handler) UndoAutoMerge(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	listID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "list not found")
		return
	}
	foldedID, err := uuid.Parse(r.PathValue("foldedIngredientId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "automatic merge not found")
		return
	}

	list, err := h.svc.UndoAutoMerge(r.Context(), userID, listID, foldedID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toListResponse(list))
}
```

In `backend/internal/httpapi/router.go`, add after the `.../approve` route line:

```go
	mux.Handle("POST /api/v1/grocery-lists/{id}/auto-merges/{foldedIngredientId}/undo", requireAuth(http.HandlerFunc(groceryHandler.UndoAutoMerge)))
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && set -a && . /home/bash/Dev/tablewise/.env && set +a && gofmt -l internal/grocery internal/httpapi; go vet ./... && go test -count=1 ./... 2>&1 | grep -v "no test files"`
Expected: every package `ok`, including the three new undo tests.

- [ ] **Step 6: Commit**

```bash
cd /home/bash/Dev/tablewise-wt/verdicts-phase1
git add backend/internal/grocery backend/internal/httpapi
git commit -m "Let a person undo an automatic merge, for their whole household"
```

---

### Task 6: A backfill flag on the server binary

**Files:**
- Modify: `backend/cmd/server/main.go`

**Interfaces:**
- Consumes: `identity.BackfillRules` (Task 2).
- Produces: `tablewise-api -backfill-identity` runs the backfill against the configured database, prints what it did, and exits (no HTTP server).

- [ ] **Step 1: Add the flag**

In `backend/cmd/server/main.go`, add `"flag"` to the imports and `"tablewise/backend/internal/identity"` with the other `tablewise/backend/...` imports. At the top of `main`, before `godotenv.Load`:

```go
	backfillIdentity := flag.Bool("backfill-identity", false, "write rules verdicts for the existing ingredient catalogue, then exit")
	flag.Parse()
```

and directly after the `defer pool.Close()` line:

```go
	if *backfillIdentity {
		result, err := identity.BackfillRules(ctx, pool)
		if err != nil {
			log.Fatalf("identity backfill: %v", err)
		}
		log.Printf("identity backfill: looked at %d ingredients; %d groups share a name once prep is removed; wrote %d verdict rows",
			result.Ingredients, result.Groups, result.Verdicts)
		return
	}
```

- [ ] **Step 2: Verify it builds and runs against the dev database**

Run:
```bash
cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && set -a && . /home/bash/Dev/tablewise/.env && set +a
go vet ./... && go build -o /tmp/tw-server ./cmd/server && echo built
/tmp/tw-server -backfill-identity 2>&1 | tail -2
/tmp/tw-server -backfill-identity 2>&1 | tail -1
psql "$DATABASE_URL" -c "select verdict, source, count(*) from ingredient_pair_verdicts group by 1,2"
```
Expected: `built`; the first run reports the ingredients, some groups (your garlic variants among them), and a number of rows written; the second run reports `wrote 0 verdict rows`; the table shows `same | rules | <n>`. This writes real verdicts into the dev database, which is intended.

- [ ] **Step 3: Commit**

```bash
cd /home/bash/Dev/tablewise-wt/verdicts-phase1
rm -f /tmp/tw-server
git add backend/cmd/server/main.go
git commit -m "Add a -backfill-identity flag to write rules verdicts for existing ingredients"
```

---

### Task 7: The list shows what it combined, with an Undo

**Files:**
- Modify: `frontend/src/lib/api.ts`, `frontend/src/pages/GroceryListPage.tsx`, `frontend/src/pages/GroceryListPage.module.css`
- Test: `frontend/src/pages/GroceryListPage.test.tsx`; fixtures in `components/LiveSync.test.tsx`, `lib/diffGroceryList.test.ts`, `lib/groceryRefresh.test.ts`

**Interfaces:**
- Consumes: JSON `autoMerges` and `POST .../auto-merges/:foldedIngredientId/undo` (Tasks 4 and 5).
- Produces: `GroceryList.autoMerges: AutoMerge[]`; `api.undoAutoMerge(listId, foldedIngredientId): Promise<GroceryList>`; a "Combined automatically" section with an Undo button per line.

- [ ] **Step 1: Write the failing tests**

In `frontend/src/pages/GroceryListPage.test.tsx`: add `undoAutoMerge: vi.fn(),` to the `vi.mock('../lib/api', …)` object, add `const mockedUndo = vi.mocked(api.undoAutoMerge)` next to the other mocked constants, add `mockedUndo.mockReset()` to `beforeEach`, and add `autoMerges: [],` to the `list()` helper's defaults (after `autoRegenerate: false,`). Then add these tests inside `describe('GroceryListPage', …)` after the `'shows no banner for a fresh list'` test:

```tsx
  it('lists what was combined automatically, with an Undo for each', async () => {
    mockedGet.mockResolvedValue(
      list({
        autoMerges: [
          { foldedIngredientId: 'f1', foldedName: 'large eggs', keptName: 'eggs', source: 'rules' },
          { foldedIngredientId: 'f2', foldedName: 'garlic cloves, minced', keptName: 'garlic cloves', source: 'rules' },
        ],
      }),
    )
    renderAt('p1')

    expect(await screen.findByText('Combined automatically')).toBeInTheDocument()
    expect(screen.getByText(/“large eggs” was combined into “eggs”/)).toBeInTheDocument()
    expect(screen.getByText(/“garlic cloves, minced” was combined into “garlic cloves”/)).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Undo' })).toHaveLength(2)
  })

  it('shows no "Combined automatically" section when nothing was combined', async () => {
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
    expect(screen.queryByText('Combined automatically')).not.toBeInTheDocument()
  })

  it('undoes one automatic merge and shows the list the server returns', async () => {
    mockedGet.mockResolvedValue(
      list({ autoMerges: [{ foldedIngredientId: 'f1', foldedName: 'large eggs', keptName: 'eggs', source: 'rules' }] }),
    )
    mockedUndo.mockResolvedValue(list({ autoMerges: [] }))
    const user = userEvent.setup()
    renderAt('p1')

    await user.click(await screen.findByRole('button', { name: 'Undo' }))

    expect(mockedUndo).toHaveBeenCalledWith('l1', 'f1')
    await waitFor(() => expect(screen.queryByText('Combined automatically')).not.toBeInTheDocument())
  })

  it('shows an error and keeps the section when the undo fails', async () => {
    mockedGet.mockResolvedValue(
      list({ autoMerges: [{ foldedIngredientId: 'f1', foldedName: 'large eggs', keptName: 'eggs', source: 'rules' }] }),
    )
    mockedUndo.mockRejectedValue(new Error('boom'))
    const user = userEvent.setup()
    renderAt('p1')

    await user.click(await screen.findByRole('button', { name: 'Undo' }))

    expect(await screen.findByText('Could not undo that. Try again.')).toBeInTheDocument()
    expect(screen.getByText('Combined automatically')).toBeInTheDocument()
  })
```

- [ ] **Step 2: Run to verify they fail**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/frontend && npx vitest run src/pages/GroceryListPage.test.tsx 2>&1 | grep -E "^ *×|Tests |Test Files"`
Expected: the new tests that need the section FAIL (no such text/button); `mockedUndo` is undefined-safe because `api.undoAutoMerge` is mocked only once it exists, so also expect a TypeScript-level failure of `api.undoAutoMerge`, which is fine.

- [ ] **Step 3: Add the type and the API function**

In `frontend/src/lib/api.ts`, add above `export interface GroceryList`:

```ts
export interface AutoMerge {
  foldedIngredientId: string
  foldedName: string
  keptName: string
  source: 'rules' | 'llm'
}
```

add to `GroceryList` (after `autoRegenerate`):

```ts
  /** Ingredients the list combined because a stored verdict says they are one purchase. */
  autoMerges: AutoMerge[]
```

and add next to `deleteGroceryList`:

```ts
export function undoAutoMerge(listId: string, foldedIngredientId: string) {
  return request<GroceryList>(`/grocery-lists/${listId}/auto-merges/${foldedIngredientId}/undo`, { method: 'POST' })
}
```

- [ ] **Step 4: Add the mutation and the section to the page**

In `frontend/src/pages/GroceryListPage.tsx`, next to `removeItemMutation`, add:

```tsx
  const undoAutoMergeMutation = useMutation({
    mutationFn: (foldedIngredientId: string) => {
      if (!list) return Promise.reject(new Error('no list loaded'))
      return api.undoAutoMerge(list.id, foldedIngredientId)
    },
    onSuccess: (updated) => {
      queryClient.setQueryData(['groceryList', planId], updated)
      queryClient.invalidateQueries({ queryKey: ['ambiguities', updated.id] })
      queryClient.invalidateQueries({ queryKey: ['unitConflicts', updated.id] })
    },
    onError: () => setError('Could not undo that. Try again.'),
  })
```

and in the markup, directly before the `{ambiguities.length > 0 && (` block, add:

```tsx
      {list.autoMerges.length > 0 && (
        <div className={styles.autoMerges}>
          <h2>Combined automatically</h2>
          <ul>
            {list.autoMerges.map((merge) => (
              <li key={merge.foldedIngredientId}>
                <span>
                  &ldquo;{merge.foldedName}&rdquo; was combined into &ldquo;{merge.keptName}&rdquo;.
                </span>
                <button type="button" className="secondary" onClick={() => undoAutoMergeMutation.mutate(merge.foldedIngredientId)}>
                  Undo
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
```

Append to `frontend/src/pages/GroceryListPage.module.css`:

```css
.autoMerges {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: var(--space-3);
  margin: 0 0 var(--space-3);
}

.autoMerges h2 {
  margin: 0 0 var(--space-2);
  font-size: 0.95rem;
}

.autoMerges ul {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.autoMerges li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  font-size: 0.9rem;
}

.autoMerges li button {
  font-size: 0.8rem;
  padding: 0.3rem 0.7rem;
}
```

- [ ] **Step 5: Fix the other typed fixtures**

Run `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/frontend && npx tsc -b 2>&1 | grep -E "error TS"`. Expect `Property 'autoMerges' is missing` in `components/LiveSync.test.tsx`, `lib/diffGroceryList.test.ts` and `lib/groceryRefresh.test.ts`. At each reported literal add `autoMerges: [],` next to `autoRegenerate: false,`. Re-run `npx tsc -b`; expected: no output.

- [ ] **Step 6: Run everything**

Run: `cd /home/bash/Dev/tablewise-wt/verdicts-phase1/frontend && npx tsc -b && npx vitest run 2>&1 | grep -E "^ *×|Tests |Test Files"; npm run lint 2>&1 | grep -E "GroceryListPage|api.ts"`
Expected: all test files pass (including the 4 new tests) and no lint findings for the touched files.

- [ ] **Step 7: Commit**

```bash
cd /home/bash/Dev/tablewise-wt/verdicts-phase1
git add frontend/src
git commit -m "Show what a list combined automatically, with an Undo for each"
```

---

### Task 8: Docs and end-to-end verification

**Files:**
- Modify: `docs/db-schema.md`, `docs/api-contract.md`, `docs/manual-test-checklist.md`, `docs/backlog.md`, `docs/superpowers/specs/2026-09-21-ingredient-identity-judge-design.md`

- [ ] **Step 1: Schema doc**

In `docs/db-schema.md`, add after the `ingredient_merge_decisions` table (find `### ingredient_merge_decisions`; add a new section after its table):

```markdown
### ingredient_pair_verdicts
| column | type | notes |
|---|---|---|
| ingredient_a_id | uuid, FK → ingredients.id, not null | ordered: a < b, like `ingredient_merge_decisions` |
| ingredient_b_id | uuid, FK → ingredients.id, not null | |
| verdict | text, not null | 'same' \| 'different' \| 'unsure' |
| source | text, not null | 'rules' \| 'llm'. A 'rules' row is never overwritten by another source |
| reason, model | text | the judge's reason and model (empty for rules) |
| prompt_version | integer | which judge prompt produced it (0 for rules) |
| created_at | timestamptz | |
| | | primary key (ingredient_a_id, ingredient_b_id). Global, not per user: a verdict about two names is a fact about the names |

### grocery_list_auto_merges
| column | type | notes |
|---|---|---|
| grocery_list_id | uuid, FK → grocery_lists.id, not null | |
| folded_ingredient_id | uuid, FK → ingredients.id, not null | the ingredient that was combined into another |
| kept_ingredient_id | uuid, FK → ingredients.id, not null | the shorter-named ingredient that survived |
| source | text, not null | 'rules' \| 'llm' |
| | | primary key (grocery_list_id, folded_ingredient_id). Rebuilt on every generation so the page can say what it combined |
```

- [ ] **Step 2: API contract**

In `docs/api-contract.md`, in the grocery-list response JSON example, add after `"autoRegenerate": false,`:

```json
  "autoMerges": [{ "foldedIngredientId": "uuid", "foldedName": "large eggs", "keptName": "eggs", "source": "rules" }],
```

and add a section before `## Grocery list staleness`:

```markdown
## Automatic merging (verdicts)

`ingredient_pair_verdicts` records, per pair of ingredients, whether one grocery purchase satisfies both (`same`), not (`different`), or a person should decide (`unsure`). In phase 1 the only source is the rules: when a recipe save creates a new ingredient, every existing ingredient with the same `MatchKey` (lower-case, parentheses and a trailing prep clause removed, last word singular) gets a `same` verdict.

When a list is generated, after a person's own merge decisions are applied, the ingredients on the list that `same` verdicts connect are merged as whole groups, keeping the shorter name (fewer words, then fewer characters, then the lower id). A person's `keep separate` decision beats a verdict, and a group that contains a pair that must stay apart (a person's keep-separate or a `different` verdict) is left alone. Manual items are never merged. Each folded ingredient is recorded in `grocery_list_auto_merges` and returned as `autoMerges`. Automatic merges never block approval.

`POST /grocery-lists/:id/auto-merges/:foldedIngredientId/undo` → `200` the regenerated list; `404` if that ingredient was not combined automatically on this list. It records `keep separate` for the two ingredients for every current member of the caller's household, then regenerates.
```

- [ ] **Step 3: Manual checklist**

In `docs/manual-test-checklist.md`, add before `## Cross-cutting`:

```markdown
## Automatic merging (rules)
- [ ] Add two recipes whose ingredient lines differ only in preparation ("garlic cloves, minced" and "garlic cloves, roasted"), plan both, open the grocery list → one garlic line with the quantities added, and a "Combined automatically" section naming the folded one
- [ ] Press Undo on it → the two lines come back, the section disappears, and regenerating keeps them apart
- [ ] With Amber's account (same household), regenerate the list → the undone pair is still apart there too
- [ ] "butter" and "butter or oil", and "boneless, skinless chicken breasts" against "chicken breasts", are NOT combined automatically
- [ ] A list with automatic merges can still be approved
```

- [ ] **Step 4: Backlog and spec**

In `docs/backlog.md`, add to the Done list (before `## Ingredient identity`):

```markdown
- **Ingredient identity part B, phase 1: prep-clause variants merge automatically**
  — a new ingredient is compared with the catalogue by deterministic rules (prep
  clause cut only when everything after the comma is prep or filler, last word
  singular), a `same` verdict is stored per pair, and a generated list merges the
  ingredients those verdicts connect (as whole groups, shorter name wins), shows
  "Combined automatically" with an Undo, and lets a person's decision override.
  `tablewise-api -backfill-identity` fills in existing ingredients. Needs no API
  key. Phase 2 (the LLM judge) is next; see the design spec.
```

In the spec, change `Status: draft for review` to `Status: phase 1 implemented; phase 2 (the judge) not started`, in "Backfill" replace `A one-time command (`go run ./cmd/judge-backfill`)` with `A one-time flag on the server binary (`tablewise-api -backfill-identity` for the rules; the judge backfill is added to it in phase 2)`, and add one sentence to "Producing verdicts (background)" → "Trigger": `In phase 1 the rules step runs inline in the recipe-save transaction (it is cheap and deterministic); the queue arrives with the judge in phase 2.`

- [ ] **Step 5: Full automated verification**

Run:
```bash
cd /home/bash/Dev/tablewise-wt/verdicts-phase1/backend && set -a && . /home/bash/Dev/tablewise/.env && set +a && go vet ./... && go test -count=1 ./... 2>&1 | grep -v "no test files"
cd ../frontend && npx tsc -b && npx vitest run 2>&1 | grep -E "^ *×|Tests |Test Files"
```
Expected: every backend package `ok`; `tsc` silent; all frontend tests pass.

- [ ] **Step 6: End-to-end check against the running app**

Restart the dev backend from this worktree (`cd backend && set -a && . /home/bash/Dev/tablewise/.env && set +a && go run ./cmd/server`) and Vite from `frontend`. With a throwaway account (delete it, its recipes and ingredients afterwards): create two recipes through the API whose lines are `vrd-e2e-<u> cloves, minced` and `vrd-e2e-<u> cloves, roasted`; plan both; `POST /plans/:id/grocery-list`; confirm one merged line and one `autoMerges` entry; open the list page in Chromium and confirm the "Combined automatically" section shows; press Undo and confirm two lines return; confirm the database has a `separate` decision for the user. Expected: all four hold.

- [ ] **Step 7: Commit and report**

```bash
cd /home/bash/Dev/tablewise-wt/verdicts-phase1
git add docs
git commit -m "Document automatic merging and add a manual test pass"
```

Then push the branch and open the PR only after the user says so.
