# Grocery List Staleness Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tell the user when a grocery list is out of date with its plan, and fill the list in automatically when it was made on an empty plan that has since been planned, without ever touching manual items.

**Architecture:** `grocery_lists.plan_hash` stores a SHA-256 fingerprint of the plan's raw ingredient lines at generate time. `GET` recomputes the fingerprint and returns `stale` and `autoRegenerate`. The client calls the existing generate endpoint when `autoRegenerate` is true, and otherwise shows a banner with an "Update from plan" button.

**Tech Stack:** Go + pgx + golang-migrate (backend), React + TypeScript + TanStack Query + vitest (frontend).

**Spec:** `docs/superpowers/specs/2026-09-20-grocery-list-staleness-design.md`

## Global Constraints

- Branch `grocery-staleness`, stacked on `live-sync` (PR base `live-sync`, retarget to `main` after that merges).
- The migration is additive and nullable, so a rolled-back or not-yet-deployed backend keeps working against it.
- Manual items (`is_manual = true`) are never modified or deleted by anything in this plan.
- `GET .../grocery-list` writes only in one case: storing the fingerprint for a list whose `plan_hash` is NULL. It publishes no event.
- Names and the day/meal position of a recipe are not part of the fingerprint.
- Floats are hashed with `strconv.FormatFloat(v, 'g', -1, 64)`; lines are sorted by their full encoded tuple.
- Commit after each task, one commit per task.
- Backend tests run against the dev database from the repo-root `.env`. Load it with `set -a && . ../.env && set +a` from `backend/`.

## File Structure

**Backend — create**
- `backend/migrations/000028_grocery_lists_plan_hash.up.sql` / `.down.sql`
- `backend/internal/grocery/fingerprint.go` — `planFingerprint`, `emptyPlanFingerprint`
- `backend/internal/grocery/fingerprint_test.go`
- `backend/internal/grocery/staleness.go` — `(*Service).applyStaleness`
- `backend/internal/grocery/staleness_test.go`
- `backend/internal/grocery/response_test.go`

**Backend — modify**
- `backend/internal/grocery/service.go` — `List` gains `Stale`, `AutoRegenerate`; `GetForPlan` calls `applyStaleness`
- `backend/internal/grocery/generate.go` — store the fingerprint
- `backend/internal/grocery/handler.go` — `listResponse` gains two fields

**Frontend — modify**
- `frontend/src/lib/api.ts` — `GroceryList` type
- `frontend/src/pages/GroceryListPage.tsx`, `GroceryListPage.module.css`, `GroceryListPage.test.tsx`
- Test fixtures that build a `GroceryList`: `components/LiveSync.test.tsx`, `lib/api.test.ts`, `lib/diffGroceryList.test.ts`, `lib/groceryRefresh.test.ts`

**Docs — modify:** `docs/api-contract.md`, `docs/db-schema.md`, `docs/manual-test-checklist.md`

---

### Task 1: Migration and the fingerprint function

**Files:**
- Create: `backend/migrations/000028_grocery_lists_plan_hash.up.sql`, `backend/migrations/000028_grocery_lists_plan_hash.down.sql`
- Create: `backend/internal/grocery/fingerprint.go`
- Test: `backend/internal/grocery/fingerprint_test.go`

**Interfaces:**
- Produces: `func planFingerprint(lines []rawLine) string` (lower-case hex SHA-256, order-independent); `var emptyPlanFingerprint string` equal to `planFingerprint(nil)`.

- [ ] **Step 1: Write the failing tests**

Create `backend/internal/grocery/fingerprint_test.go`:

```go
package grocery

import (
	"testing"

	"github.com/google/uuid"
)

var (
	fpFlour = uuid.MustParse("00000000-0000-0000-0000-0000000000a1")
	fpEgg   = uuid.MustParse("00000000-0000-0000-0000-0000000000a2")
	fpCup   = uuid.MustParse("00000000-0000-0000-0000-0000000000b1")
	fpGram  = uuid.MustParse("00000000-0000-0000-0000-0000000000b2")
)

func fpLine() rawLine {
	return rawLine{
		IngredientID: fpFlour, IngredientName: "flour", Quantity: 2, ServingsMultiplier: 1,
		UnitID: fpCup, UnitName: "cup", UnitType: "volume", ConversionToBase: 236.588,
	}
}

func TestPlanFingerprint_EmptyPlanIsStableAndDistinctFromANonEmptyPlan(t *testing.T) {
	if planFingerprint(nil) != emptyPlanFingerprint {
		t.Fatal("planFingerprint(nil) must equal emptyPlanFingerprint")
	}
	if planFingerprint([]rawLine{}) != emptyPlanFingerprint {
		t.Error("an empty slice must hash like nil")
	}
	if planFingerprint([]rawLine{fpLine()}) == emptyPlanFingerprint {
		t.Error("a plan that needs flour must not hash like an empty plan")
	}
}

func TestPlanFingerprint_IgnoresLineOrder(t *testing.T) {
	a := fpLine()
	b := fpLine()
	b.IngredientID, b.IngredientName = fpEgg, "egg"
	if planFingerprint([]rawLine{a, b}) != planFingerprint([]rawLine{b, a}) {
		t.Error("the same lines in a different order must hash the same")
	}
}

func TestPlanFingerprint_OrdersByFullTupleNotJustName(t *testing.T) {
	// Same ingredient, same name, two different units: only the full tuple
	// distinguishes them, and their relative order must not matter.
	cup := fpLine()
	gram := fpLine()
	gram.UnitID, gram.UnitName, gram.UnitType, gram.ConversionToBase, gram.Quantity = fpGram, "gram", "weight", 1, 250
	if planFingerprint([]rawLine{cup, gram}) != planFingerprint([]rawLine{gram, cup}) {
		t.Error("lines that share a name must still hash order-independently")
	}
}

func TestPlanFingerprint_CountsDuplicateLines(t *testing.T) {
	one := planFingerprint([]rawLine{fpLine()})
	two := planFingerprint([]rawLine{fpLine(), fpLine()})
	if one == two {
		t.Error("the same recipe planned twice needs twice as much, so the hash must differ")
	}
}

func TestPlanFingerprint_ChangesWhenWhatIsNeededChanges(t *testing.T) {
	base := planFingerprint([]rawLine{fpLine()})
	density := 0.5
	cases := map[string]func(*rawLine){
		"quantity":            func(l *rawLine) { l.Quantity = 3 },
		"servings multiplier": func(l *rawLine) { l.ServingsMultiplier = 2 },
		"unit":                func(l *rawLine) { l.UnitID, l.UnitType = fpGram, "weight" },
		"unit conversion":     func(l *rawLine) { l.ConversionToBase = 240 },
		"ingredient":          func(l *rawLine) { l.IngredientID = fpEgg },
		"density":             func(l *rawLine) { l.DensityGramsPerML = &density },
		"preferred unit": func(l *rawLine) {
			l.PreferredUnit = &preferredUnit{ID: fpGram, UnitType: "weight", ConversionToBase: 1}
		},
	}
	for name, mutate := range cases {
		line := fpLine()
		mutate(&line)
		if planFingerprint([]rawLine{line}) == base {
			t.Errorf("changing %s must change the fingerprint", name)
		}
	}
}

func TestPlanFingerprint_IgnoresDisplayNames(t *testing.T) {
	renamed := fpLine()
	renamed.IngredientName, renamed.UnitName = "all-purpose flour", "cups"
	if planFingerprint([]rawLine{fpLine()}) != planFingerprint([]rawLine{renamed}) {
		t.Error("renaming an ingredient or unit does not change what must be bought")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /home/bash/Dev/tablewise/backend && go test ./internal/grocery -run TestPlanFingerprint -v`
Expected: build failure, `undefined: planFingerprint` and `undefined: emptyPlanFingerprint`.

- [ ] **Step 3: Implement the fingerprint**

Create `backend/internal/grocery/fingerprint.go`:

```go
package grocery

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
)

// emptyPlanFingerprint is the fingerprint of a plan that needs nothing. A list
// whose stored plan_hash equals it was generated before the plan was filled in.
var emptyPlanFingerprint = planFingerprint(nil)

// planFingerprint summarises what a plan asks the grocery list to contain, so a
// stored value can be compared with the plan as it is now. It hashes the same
// raw lines generation aggregates, not the stored list: the list also holds
// manual items, checked state and removals, none of which are plan changes.
//
// Display names and the day/meal a recipe sits in are left out on purpose. Each
// line is encoded from its full field tuple and the encodings are sorted, so
// the result does not depend on query order, and two lines that share an
// ingredient name cannot swap places.
func planFingerprint(lines []rawLine) string {
	encoded := make([]string, len(lines))
	for i, l := range lines {
		encoded[i] = encodeRawLine(l)
	}
	sort.Strings(encoded)
	sum := sha256.Sum256([]byte(strings.Join(encoded, "\n")))
	return hex.EncodeToString(sum[:])
}

func encodeRawLine(l rawLine) string {
	fields := []string{
		l.IngredientID.String(),
		l.UnitID.String(),
		l.UnitType,
		formatFloat(l.Quantity),
		formatFloat(l.ServingsMultiplier),
		formatFloat(l.ConversionToBase),
		"-",
		"-",
	}
	if l.DensityGramsPerML != nil {
		fields[6] = formatFloat(*l.DensityGramsPerML)
	}
	if l.PreferredUnit != nil {
		p := l.PreferredUnit
		fields[7] = p.ID.String() + "/" + p.UnitType + "/" + formatFloat(p.ConversionToBase)
	}
	return strings.Join(fields, "|")
}

// formatFloat writes the shortest exact text form, so 1.5 and 1.50 cannot hash
// differently.
func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /home/bash/Dev/tablewise/backend && go test ./internal/grocery -run TestPlanFingerprint -v`
Expected: all six `TestPlanFingerprint_*` tests PASS.

- [ ] **Step 5: Add and apply the migration**

Create `backend/migrations/000028_grocery_lists_plan_hash.up.sql`:

```sql
ALTER TABLE grocery_lists ADD COLUMN plan_hash text;
```

Create `backend/migrations/000028_grocery_lists_plan_hash.down.sql`:

```sql
ALTER TABLE grocery_lists DROP COLUMN plan_hash;
```

Run: `cd /home/bash/Dev/tablewise/backend && set -a && . ../.env && set +a && migrate -database "$DATABASE_URL" -path migrations up`
Expected: `28/u grocery_lists_plan_hash`

- [ ] **Step 6: Commit**

```bash
cd /home/bash/Dev/tablewise
git add backend/migrations/000028_grocery_lists_plan_hash.up.sql backend/migrations/000028_grocery_lists_plan_hash.down.sql backend/internal/grocery/fingerprint.go backend/internal/grocery/fingerprint_test.go
git commit -m "Add plan fingerprint and grocery_lists.plan_hash"
```

---

### Task 2: Store the fingerprint at generate time and report staleness on read

**Files:**
- Modify: `backend/internal/grocery/generate.go` (after the `fetchRawLines` call, around line 33)
- Modify: `backend/internal/grocery/service.go` (`List` struct; `GetForPlan`)
- Create: `backend/internal/grocery/staleness.go`
- Test: `backend/internal/grocery/staleness_test.go`

**Interfaces:**
- Consumes: `planFingerprint(lines []rawLine) string`, `emptyPlanFingerprint` (Task 1); `fetchRawLines(ctx context.Context, q queryer, planID uuid.UUID) ([]rawLine, error)` (existing); test helpers `testPool`, `createTestUser`, `createTestWeek`, `ensureUnit`, `createTestIngredient`, `createTestRecipeWithIngredient`, `addPlanSlot`, `createEmptyList` (existing, `testdb_test.go`).
- Produces: `List.Stale bool`, `List.AutoRegenerate bool`; `func (s *Service) applyStaleness(ctx context.Context, planID uuid.UUID, list *List) error`.

- [ ] **Step 1: Write the failing tests**

Create `backend/internal/grocery/staleness_test.go`:

```go
package grocery

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type stalenessFixture struct {
	pool   *pgxpool.Pool
	svc    *Service
	userID uuid.UUID
	planID uuid.UUID
	cupID  uuid.UUID
	flour  uuid.UUID
	egg    uuid.UUID
}

func newStalenessFixture(t *testing.T) stalenessFixture {
	t.Helper()
	pool := testPool(t)
	userID := createTestUser(t, pool)
	return stalenessFixture{
		pool:   pool,
		svc:    NewService(pool),
		userID: userID,
		planID: createTestWeek(t, pool, userID),
		cupID:  ensureUnit(t, pool, "cup", "c", "volume", 236.588),
		flour:  createTestIngredient(t, pool, "flour-"+uuid.New().String()),
		egg:    createTestIngredient(t, pool, "egg-"+uuid.New().String()),
	}
}

func (f stalenessFixture) generate(t *testing.T) List {
	t.Helper()
	list, err := f.svc.Generate(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return list
}

func (f stalenessFixture) get(t *testing.T) List {
	t.Helper()
	list, err := f.svc.GetForPlan(context.Background(), f.userID, f.planID)
	if err != nil {
		t.Fatalf("GetForPlan: %v", err)
	}
	return list
}

// plan adds a recipe needing `quantity` cups of `ingredient` to the plan.
func (f stalenessFixture) plan(t *testing.T, ingredient uuid.UUID, quantity float64) (recipeID, slotID uuid.UUID) {
	t.Helper()
	recipeID = createTestRecipeWithIngredient(t, f.pool, f.userID, ingredient, f.cupID, quantity)
	slotID = addPlanSlot(t, f.pool, f.planID, recipeID, 0, "dinner", 1)
	return recipeID, slotID
}

func (f stalenessFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func TestGetForPlan_FreshRightAfterGenerate(t *testing.T) {
	f := newStalenessFixture(t)
	f.plan(t, f.flour, 2)
	f.generate(t)

	got := f.get(t)
	if got.Stale || got.AutoRegenerate {
		t.Errorf("Stale=%v AutoRegenerate=%v, want both false", got.Stale, got.AutoRegenerate)
	}
}

func TestGetForPlan_StaleWhenThePlanGainsARecipe(t *testing.T) {
	f := newStalenessFixture(t)
	f.plan(t, f.flour, 2)
	f.generate(t)
	f.plan(t, f.egg, 1)

	got := f.get(t)
	if !got.Stale {
		t.Error("Stale = false, want true after a recipe was added")
	}
	if got.AutoRegenerate {
		t.Error("AutoRegenerate = true, want false: the list already had plan items")
	}
}

func TestGetForPlan_NotStaleWhenARecipeMovesToAnotherDay(t *testing.T) {
	f := newStalenessFixture(t)
	_, slotID := f.plan(t, f.flour, 2)
	f.generate(t)
	f.exec(t, `UPDATE plan_slots SET day_of_week = 4, meal_type = 'lunch' WHERE id = $1`, slotID)

	if got := f.get(t); got.Stale {
		t.Error("Stale = true, want false: moving a recipe does not change what to buy")
	}
}

func TestGetForPlan_StaleWhenARecipeIngredientQuantityChanges(t *testing.T) {
	f := newStalenessFixture(t)
	recipeID, _ := f.plan(t, f.flour, 2)
	f.generate(t)
	f.exec(t, `UPDATE recipe_ingredients SET quantity = quantity + 1 WHERE recipe_id = $1`, recipeID)

	if got := f.get(t); !got.Stale {
		t.Error("Stale = false, want true after the recipe itself was edited")
	}
}

func TestGetForPlan_AutoRegenerateWhenTheListWasMadeOnAnEmptyPlan(t *testing.T) {
	f := newStalenessFixture(t)
	f.generate(t) // the plan has no slots yet
	f.plan(t, f.flour, 2)

	got := f.get(t)
	if !got.Stale || !got.AutoRegenerate {
		t.Errorf("Stale=%v AutoRegenerate=%v, want both true", got.Stale, got.AutoRegenerate)
	}
}

func TestGetForPlan_NoAutoRegenerateOnceApproved(t *testing.T) {
	f := newStalenessFixture(t)
	list := f.generate(t)
	f.exec(t, `UPDATE grocery_lists SET status = 'approved', approved_at = now() WHERE id = $1`, list.ID)
	f.plan(t, f.flour, 2)

	got := f.get(t)
	if !got.Stale {
		t.Error("Stale = false, want true")
	}
	if got.AutoRegenerate {
		t.Error("AutoRegenerate = true, want false for an approved list")
	}
}

func TestGetForPlan_NoAutoRegenerateWhenTheUserRemovedEveryPlanItem(t *testing.T) {
	f := newStalenessFixture(t)
	f.plan(t, f.flour, 2)
	list := f.generate(t)
	// The user deliberately clears the list. It now looks like a list with no
	// plan items, but it was generated against a non-empty plan.
	f.exec(t, `DELETE FROM grocery_list_items WHERE grocery_list_id = $1`, list.ID)
	f.plan(t, f.egg, 1)

	got := f.get(t)
	if !got.Stale {
		t.Error("Stale = false, want true")
	}
	if got.AutoRegenerate {
		t.Error("AutoRegenerate = true, want false: regenerating would bring back what the user removed")
	}
}

func TestGetForPlan_AdoptsTheCurrentPlanForAListWithNoStoredFingerprint(t *testing.T) {
	f := newStalenessFixture(t)
	f.plan(t, f.flour, 2)
	listID := createEmptyList(t, f.pool, f.planID) // plan_hash is NULL, as for a pre-existing list

	if got := f.get(t); got.Stale || got.AutoRegenerate {
		t.Fatalf("Stale=%v AutoRegenerate=%v, want both false on first read", got.Stale, got.AutoRegenerate)
	}
	var stored *string
	if err := f.pool.QueryRow(context.Background(), `SELECT plan_hash FROM grocery_lists WHERE id = $1`, listID).Scan(&stored); err != nil {
		t.Fatalf("reading plan_hash: %v", err)
	}
	if stored == nil {
		t.Fatal("plan_hash is still NULL, want the current fingerprint stored")
	}

	f.plan(t, f.egg, 1)
	if got := f.get(t); !got.Stale {
		t.Error("Stale = false, want true once the plan changes after adoption")
	}
}

func TestGenerate_ClearsStaleness(t *testing.T) {
	f := newStalenessFixture(t)
	f.plan(t, f.flour, 2)
	f.generate(t)
	f.plan(t, f.egg, 1)
	if !f.get(t).Stale {
		t.Fatal("setup: list should be stale")
	}

	f.generate(t)
	if got := f.get(t); got.Stale || got.AutoRegenerate {
		t.Errorf("Stale=%v AutoRegenerate=%v, want both false after regenerating", got.Stale, got.AutoRegenerate)
	}
}

func TestGenerate_KeepsManualItemsWhenFillingAListMadeOnAnEmptyPlan(t *testing.T) {
	f := newStalenessFixture(t)
	list := f.generate(t) // empty plan
	if _, err := f.svc.AddManualItem(context.Background(), f.userID, list.ID, "ketchup", 1, ""); err != nil {
		t.Fatalf("AddManualItem: %v", err)
	}
	f.plan(t, f.flour, 2)

	filled := f.generate(t)
	var manual, planned int
	for _, item := range filled.Items {
		if item.IsManual {
			manual++
		} else {
			planned++
		}
	}
	if manual != 1 || planned != 1 {
		t.Errorf("items = %+v, want the manual item kept plus one planned item", filled.Items)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /home/bash/Dev/tablewise/backend && set -a && . ../.env && set +a && go test ./internal/grocery -run 'TestGetForPlan_|TestGenerate_ClearsStaleness|TestGenerate_KeepsManual' 2>&1 | head -10`
Expected: build failure, `got.Stale undefined (type List has no field or method Stale)`.

- [ ] **Step 3: Add the fields to `List`**

In `backend/internal/grocery/service.go`, replace the `List` struct with:

```go
type List struct {
	ID          uuid.UUID
	GeneratedAt time.Time
	Status      string
	ApprovedAt  *time.Time
	Items       []Item
	// Stale reports that the plan needs something different from what the list
	// was last generated for. AutoRegenerate additionally says regenerating
	// cannot undo anything the user did (see applyStaleness). Both are only
	// filled in by GetForPlan; a list just returned by Generate is fresh.
	Stale          bool
	AutoRegenerate bool
}
```

- [ ] **Step 4: Store the fingerprint in `Generate`**

In `backend/internal/grocery/generate.go`, immediately after the `fetchRawLines` error check, insert the `UPDATE`. The block should read:

```go
	rawLines, err := fetchRawLines(ctx, tx, planID)
	if err != nil {
		return List{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE grocery_lists SET plan_hash = $1 WHERE id = $2`,
		planFingerprint(rawLines), listID,
	); err != nil {
		return List{}, err
	}
	baseUnits, err := getBaseUnits(ctx, tx)
```

- [ ] **Step 5: Implement `applyStaleness`**

Create `backend/internal/grocery/staleness.go`:

```go
package grocery

import (
	"context"

	"github.com/google/uuid"
)

// applyStaleness compares the plan as it is now with the plan the list was last
// generated for, and sets list.Stale and list.AutoRegenerate.
//
// AutoRegenerate is deliberately narrow: the list is stale, it was generated
// while the plan needed nothing (its stored hash is emptyPlanFingerprint), and
// it is not approved. Then there are no plan-derived items to resurrect and no
// approval to revert, so regenerating cannot undo anything the user did. It
// keys on the stored hash rather than on "the list has no plan items", because
// the latter cannot tell "nothing planned yet" from "the user removed every
// plan item on purpose".
//
// A list created before plan_hash existed has none stored. Adopt the current
// fingerprint and report it fresh; treating NULL as stale would put a banner on
// every existing list at deploy. This is the only write a GET performs, and it
// publishes no event.
func (s *Service) applyStaleness(ctx context.Context, planID uuid.UUID, list *List) error {
	var stored *string
	if err := s.pool.QueryRow(ctx, `SELECT plan_hash FROM grocery_lists WHERE id = $1`, list.ID).Scan(&stored); err != nil {
		return err
	}
	rawLines, err := fetchRawLines(ctx, s.pool, planID)
	if err != nil {
		return err
	}
	current := planFingerprint(rawLines)

	if stored == nil {
		_, err := s.pool.Exec(ctx,
			`UPDATE grocery_lists SET plan_hash = $1 WHERE id = $2 AND plan_hash IS NULL`,
			current, list.ID,
		)
		return err
	}

	list.Stale = *stored != current
	list.AutoRegenerate = list.Stale && *stored == emptyPlanFingerprint && list.Status != "approved"
	return nil
}
```

- [ ] **Step 6: Call it from `GetForPlan`**

In `backend/internal/grocery/service.go`, the last line of `GetForPlan` is `return s.loadList(ctx, listID)`. Replace it with:

```go
	list, err := s.loadList(ctx, listID)
	if err != nil {
		return List{}, err
	}
	if err := s.applyStaleness(ctx, planID, &list); err != nil {
		return List{}, err
	}
	return list, nil
```

- [ ] **Step 7: Run tests to verify they pass**

Run: `cd /home/bash/Dev/tablewise/backend && set -a && . ../.env && set +a && go test ./internal/grocery -v -run 'TestGetForPlan_|TestGenerate_ClearsStaleness|TestGenerate_KeepsManual' 2>&1 | grep -E "^(--- |ok|FAIL|PASS)"`
Expected: every listed test `--- PASS`, then `ok`.

Then run the whole package to catch regressions: `go test ./internal/grocery`
Expected: `ok`.

- [ ] **Step 8: Commit**

```bash
cd /home/bash/Dev/tablewise
git add backend/internal/grocery/generate.go backend/internal/grocery/service.go backend/internal/grocery/staleness.go backend/internal/grocery/staleness_test.go
git commit -m "Report grocery list staleness from a plan fingerprint"
```

---

### Task 3: Expose the flags in the API response

**Files:**
- Modify: `backend/internal/grocery/handler.go` (`listResponse`, `toListResponse`, around lines 40-62)
- Test: `backend/internal/grocery/response_test.go`

**Interfaces:**
- Consumes: `List.Stale`, `List.AutoRegenerate` (Task 2).
- Produces: JSON fields `"stale"` and `"autoRegenerate"` (both booleans, always present) on every response built by `toListResponse` (`POST` and `GET .../grocery-list`).

- [ ] **Step 1: Write the failing test**

Create `backend/internal/grocery/response_test.go`:

```go
package grocery

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestToListResponse_IncludesStalenessFlags(t *testing.T) {
	cases := []struct {
		name           string
		stale, auto    bool
	}{
		{"fresh", false, false},
		{"stale", true, false},
		{"stale and auto-regenerating", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(toListResponse(List{
				ID: uuid.New(), GeneratedAt: time.Now(), Status: "unresolved", Items: []Item{},
				Stale: tc.stale, AutoRegenerate: tc.auto,
			}))
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var got map[string]any
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got["stale"] != tc.stale || got["autoRegenerate"] != tc.auto {
				t.Errorf("stale=%v autoRegenerate=%v, want %v and %v (fields must always be present)",
					got["stale"], got["autoRegenerate"], tc.stale, tc.auto)
			}
		})
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd /home/bash/Dev/tablewise/backend && go test ./internal/grocery -run TestToListResponse -v 2>&1 | tail -8`
Expected: FAIL, `stale=<nil> autoRegenerate=<nil>` (the fields are absent).

- [ ] **Step 3: Add the fields**

In `backend/internal/grocery/handler.go`, replace `listResponse` and `toListResponse` with:

```go
type listResponse struct {
	ID             string         `json:"id"`
	GeneratedAt    string         `json:"generatedAt"`
	Status         string         `json:"status"`
	ApprovedAt     *string        `json:"approvedAt"`
	Items          []itemResponse `json:"items"`
	Stale          bool           `json:"stale"`
	AutoRegenerate bool           `json:"autoRegenerate"`
}

func toListResponse(l List) listResponse {
	items := make([]itemResponse, len(l.Items))
	for i, item := range l.Items {
		items[i] = toItemResponse(item)
	}
	var approvedAt *string
	if l.ApprovedAt != nil {
		s := l.ApprovedAt.Format(timeLayout)
		approvedAt = &s
	}
	return listResponse{
		ID: l.ID.String(), GeneratedAt: l.GeneratedAt.Format(timeLayout),
		Status: l.Status, ApprovedAt: approvedAt, Items: items,
		Stale: l.Stale, AutoRegenerate: l.AutoRegenerate,
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /home/bash/Dev/tablewise/backend && set -a && . ../.env && set +a && gofmt -l internal/grocery; go vet ./... && go test ./internal/grocery`
Expected: no `gofmt` output, `go vet` silent, `ok`. If `gofmt -l` prints `response_test.go`, run `gofmt -w internal/grocery/response_test.go` and re-run.

- [ ] **Step 5: Commit**

```bash
cd /home/bash/Dev/tablewise
git add backend/internal/grocery/handler.go backend/internal/grocery/response_test.go
git commit -m "Return stale and autoRegenerate on the grocery list response"
```

---

### Task 4: Frontend: fill in automatically, otherwise show a banner

**Files:**
- Modify: `frontend/src/lib/api.ts` (`GroceryList`, line 272)
- Modify: `frontend/src/pages/GroceryListPage.tsx` (`loadOrGenerateGroceryList`, line 15; markup after the `{error && …}` line, around line 259)
- Modify: `frontend/src/pages/GroceryListPage.module.css`
- Test: `frontend/src/pages/GroceryListPage.test.tsx`; fixtures in `components/LiveSync.test.tsx`, `lib/api.test.ts`, `lib/diffGroceryList.test.ts`, `lib/groceryRefresh.test.ts`

**Interfaces:**
- Consumes: JSON `stale` / `autoRegenerate` from `GET` and `POST .../grocery-list` (Task 3); existing `api.getGroceryList(planId)`, `api.generateGroceryList(planId)`, `ApiError`.
- Produces: `GroceryList.stale: boolean`, `GroceryList.autoRegenerate: boolean`. Banner text `The plan has changed since this list was made.` with a button named `Update from plan`.

- [ ] **Step 1: Write the failing tests**

In `frontend/src/pages/GroceryListPage.test.tsx`, change the `list()` helper so its defaults include the new fields:

```tsx
function list(overrides: Partial<GroceryList> = {}): GroceryList {
  return {
    id: 'l1',
    generatedAt: '2026-09-06T12:00:00Z',
    status: 'unresolved',
    approvedAt: null,
    stale: false,
    autoRegenerate: false,
    items: [
      { id: 'i1', ingredientName: 'flour', quantity: 2, unit: 'cup', isChecked: false, isManual: false, quantityUpdatedSinceChecked: false },
    ],
    ...overrides,
  }
}
```

Then add these tests inside `describe('GroceryListPage', …)`, directly after the `it('renders an existing list directly', …)` test:

```tsx
  it('regenerates on its own when the list was made before the plan was filled in', async () => {
    mockedGet.mockResolvedValue(list({ stale: true, autoRegenerate: true, items: [] }))
    mockedGenerate.mockResolvedValue(list())
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
    expect(mockedGenerate).toHaveBeenCalledWith('p1')
    expect(screen.queryByText(/plan has changed since this list was made/)).not.toBeInTheDocument()
  })

  it('shows a banner instead of regenerating when the list is stale but not safe to fill in silently', async () => {
    mockedGet.mockResolvedValue(list({ stale: true }))
    renderAt('p1')

    expect(await screen.findByText(/plan has changed since this list was made/)).toBeInTheDocument()
    expect(screen.getByText('2 cups flour')).toBeInTheDocument()
    expect(mockedGenerate).not.toHaveBeenCalled()
  })

  it('updates the list from the plan when the banner button is pressed', async () => {
    mockedGet.mockResolvedValue(list({ stale: true }))
    mockedGenerate.mockResolvedValue(list())
    const user = userEvent.setup()
    renderAt('p1')

    await user.click(await screen.findByRole('button', { name: 'Update from plan' }))

    await waitFor(() => expect(screen.queryByText(/plan has changed since this list was made/)).not.toBeInTheDocument())
    expect(mockedGenerate).toHaveBeenCalledWith('p1')
  })

  it('keeps the list and shows the banner when the automatic regeneration fails', async () => {
    mockedGet.mockResolvedValue(list({ stale: true, autoRegenerate: true }))
    mockedGenerate.mockRejectedValue(new Error('boom'))
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
    expect(screen.getByText(/plan has changed since this list was made/)).toBeInTheDocument()
  })

  it('shows no banner for a fresh list', async () => {
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
    expect(screen.queryByText(/plan has changed since this list was made/)).not.toBeInTheDocument()
    expect(mockedGenerate).not.toHaveBeenCalled()
  })
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd /home/bash/Dev/tablewise/frontend && npx vitest run src/pages/GroceryListPage.test.tsx 2>&1 | tail -30`
Expected: the four new stale/auto tests FAIL (no banner rendered, `generateGroceryList` not called); "shows no banner for a fresh list" and all older tests pass.

- [ ] **Step 3: Extend the type**

In `frontend/src/lib/api.ts`, replace the `GroceryList` interface with:

```ts
export interface GroceryList {
  id: string
  generatedAt: string
  status: 'unresolved' | 'approved'
  approvedAt: string | null
  /** The plan needs something different from what this list was last generated for. */
  stale: boolean
  /** Stale, and regenerating cannot undo anything the user did: the page should do it without asking. */
  autoRegenerate: boolean
  items: GroceryListItem[]
}
```

- [ ] **Step 4: Regenerate automatically in `loadOrGenerateGroceryList`**

In `frontend/src/pages/GroceryListPage.tsx`, replace the comment and function at the top (lines 10-26) with:

```tsx
// No list exists yet for a freshly-created plan (404) -- generate it
// immediately as part of loading rather than making the user click a
// separate "Generate" button first. A failure to generate is tagged
// distinctly from a genuine load failure so the two render different
// messages.
//
// A list made while the plan was still empty, then planned afterwards, is
// filled in the same way: the server flags it `autoRegenerate` only when
// regenerating cannot undo anything the user did. If that regeneration fails,
// keep the list we have; it is still flagged `stale`, so the banner offers it.
async function loadOrGenerateGroceryList(planId: string): Promise<api.GroceryList> {
  let existing: api.GroceryList
  try {
    existing = await api.getGroceryList(planId)
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) {
      try {
        return await api.generateGroceryList(planId)
      } catch {
        throw new Error('generate-failed')
      }
    }
    throw err
  }
  if (existing.autoRegenerate) {
    try {
      return await api.generateGroceryList(planId)
    } catch {
      return existing
    }
  }
  return existing
}
```

- [ ] **Step 5: Add the banner and its style**

In `frontend/src/pages/GroceryListPage.tsx`, directly after the line `{error && <p className="error-text">{error}</p>}` in the main render, add:

```tsx
      {list.stale && (
        <p className={styles.staleNotice} role="status">
          The plan has changed since this list was made.
          <button type="button" className="secondary" onClick={handleGenerate}>
            Update from plan
          </button>
        </p>
      )}
```

Append to `frontend/src/pages/GroceryListPage.module.css`:

```css
.staleNotice {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-3);
  background: var(--color-oat-light);
  border: 1px solid var(--accent);
  border-radius: var(--radius-sm);
  padding: var(--space-2) var(--space-3);
  margin: 0 0 var(--space-3);
}

.staleNotice button {
  font-size: 0.8rem;
  padding: 0.3rem 0.7rem;
}
```

- [ ] **Step 6: Run the page tests to verify they pass**

Run: `cd /home/bash/Dev/tablewise/frontend && npx vitest run src/pages/GroceryListPage.test.tsx 2>&1 | tail -8`
Expected: all tests in the file pass.

- [ ] **Step 7: Fix every other `GroceryList` fixture**

Run: `cd /home/bash/Dev/tablewise/frontend && npx tsc -b 2>&1 | head -20`
Expected: errors of the form `Property 'stale' is missing in type … but required in type 'GroceryList'`, in `components/LiveSync.test.tsx`, `lib/api.test.ts`, `lib/diffGroceryList.test.ts` and `lib/groceryRefresh.test.ts`. At each reported line, add `stale: false, autoRegenerate: false,` next to `approvedAt`. Re-run `npx tsc -b`; expected: no output.

- [ ] **Step 8: Run all frontend checks**

Run: `cd /home/bash/Dev/tablewise/frontend && npx vitest run 2>&1 | tail -6 && npm run lint 2>&1 | grep -E "GroceryList|found" | head`
Expected: all tests pass; lint reports nothing for `GroceryListPage.tsx` (existing warnings in other files are not from this branch).

- [ ] **Step 9: Commit**

```bash
cd /home/bash/Dev/tablewise
git add frontend/src
git commit -m "Fill in a list made on an empty plan; show a banner when the plan has changed"
```

---

### Task 5: Docs and the manual test pass

**Files:**
- Modify: `docs/api-contract.md` (the grocery-list response example near line 121; add a section before `## URL import security`)
- Modify: `docs/db-schema.md` (the `grocery_lists` table that lists `status` and `approved_at`)
- Modify: `docs/manual-test-checklist.md` (new section before `## Cross-cutting`)

- [ ] **Step 1: API contract**

In `docs/api-contract.md`, in the grocery-list response JSON example that contains `"generatedAt": "2026-09-06T12:00:00Z",`, add after the `"approvedAt"` line:

```json
  "stale": false,
  "autoRegenerate": false,
```

Add this section immediately before `## URL import security (`POST /recipes/import`)`:

```markdown
## Grocery list staleness

`GET /plans/:planId/grocery-list` reports whether the list is out of date with its plan:

- `stale` — the plan needs something different from what the list was last generated for. Computed by comparing a fingerprint of the plan's ingredient requirements (recipe ingredient × slot, with units, servings, densities and preferred units) with the one stored when the list was generated. Moving a recipe to another day, or renaming an ingredient, does not change it; adding a recipe, changing servings, or editing a recipe's ingredients does.
- `autoRegenerate` — `stale`, the list was generated while the plan needed nothing, and it is not `approved`. Regenerating then cannot undo anything the user did, so the client calls `POST /plans/:planId/grocery-list` without asking. Manual items are kept, as for any regenerate.

Both are `false` on the response to `POST`. For a list created before fingerprints existed, the first `GET` stores the current fingerprint and returns both `false`; this is the only write a `GET` performs and it publishes no event.
```

- [ ] **Step 2: DB schema**

In `docs/db-schema.md`, in the `grocery_lists` table that has `status` and `approved_at` rows, add this row after `approved_at`:

```markdown
| plan_hash | text, nullable | SHA-256 of the plan's ingredient requirements when the list was last generated; compared on read to report `stale`. NULL for lists created before it existed |
```

- [ ] **Step 3: Manual test pass**

In `docs/manual-test-checklist.md`, add before `## Cross-cutting`:

```markdown
## Grocery list vs. plan changes
- [ ] Open a week with no recipes, open the grocery list, add a manual item (e.g. ketchup). Go back, drag recipes into the week, open the grocery list → the recipes' ingredients appear and the manual item is still there, with no banner
- [ ] With that list showing plan items, add another recipe to the week and open the list → a banner says the plan changed; the list is unchanged until you press "Update from plan"; afterwards the banner is gone and the new ingredients are there
- [ ] Move a recipe to a different day and open the list → no banner
- [ ] Edit a planned recipe's ingredient quantity and open the list → banner
- [ ] Approve a list, then add a recipe to the week → banner (the list is not regenerated on its own)
- [ ] Remove every planned item from a list by hand, then add a recipe to the week → banner, and the removed items are not brought back until you press "Update from plan"
- [ ] With the list open on a second device, fill in the plan on the first and open the list there → the second device highlights the newly added rows
```

- [ ] **Step 4: Commit**

```bash
cd /home/bash/Dev/tablewise
git add docs/api-contract.md docs/db-schema.md docs/manual-test-checklist.md
git commit -m "Document grocery list staleness and add a manual test pass"
```

---

### Task 6: Verify end to end

- [ ] **Step 1: Full automated pass**

Run:
```bash
cd /home/bash/Dev/tablewise/backend && set -a && . ../.env && set +a && go vet ./... && go test ./...
cd /home/bash/Dev/tablewise/frontend && npx tsc -b && npx vitest run
```
Expected: `go vet` silent, every package `ok`, `tsc` silent, all vitest tests pass.

- [ ] **Step 2: Walk the manual pass locally**

Start the backend (`cd backend && set -a && . ../.env && set +a && go run ./cmd/server`) and the frontend (`cd frontend && npm run dev`), then work through the new "Grocery list vs. plan changes" section of `docs/manual-test-checklist.md` at `http://localhost:5173`. Confirm the two Network-tab facts that unit tests cannot: opening a list that is not stale makes one `GET grocery-list` and no `POST`; opening a list made on an empty plan makes a `GET` followed by exactly one `POST`.

- [ ] **Step 3: Existing lists on the dev database**

Run: `cd /home/bash/Dev/tablewise && set -a && . ./.env && set +a && psql "$DATABASE_URL" -c "SELECT count(*) FILTER (WHERE plan_hash IS NULL) AS unadopted, count(*) AS total FROM grocery_lists;"`
Open one of your existing lists, then re-run the query. Expected: `unadopted` drops by one and the list shows no banner.

- [ ] **Step 4: Open the stacked PR (ask first)**

Push and open the PR with base `live-sync`, only after the user approves:
```bash
git push -u origin grocery-staleness
gh pr create --base live-sync --head grocery-staleness --title "Tell the user when a grocery list is out of date with its plan"
```
Note in the PR that deploying runs migration 28 (additive, nullable), and that it should be retargeted to `main` once the live-sync PR merges.
