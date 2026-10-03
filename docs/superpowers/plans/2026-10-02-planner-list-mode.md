# Planner List Mode Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a week be planned as a single-column list of recipes (no days or meals) instead of the day-by-meal grid, chosen per week through tabs, with a saved preferred style for new weeks.

**Architecture:** `weekly_plans.mode` (`grid` | `list`) says how a week is planned. In a list week, `plan_slots.day_of_week` and `meal_type` are both null. A week is locked once it has any slot or a grocery list, and switching a locked week clears both in one atomic server request, so a week never mixes modes and grocery generation needs no change. A per-user `preferred_plan_mode` sets the mode a new week starts in.

**Tech Stack:** Go + pgx + golang-migrate (backend), React + TypeScript + TanStack Query + vitest (frontend).

**Spec:** `docs/superpowers/specs/2026-10-02-planner-list-mode-design.md`

## Global Constraints

- Work in a worktree, not in `~/Dev/tablewise`: `git worktree add ../tablewise-wt/planner-list-mode planner-list-mode` (the branch already exists), then `ln -s /home/bash/Dev/tablewise/frontend/node_modules frontend/node_modules`. The main checkout stays on clean `main`.
- No code comments of any kind in Go, TypeScript, CSS or SQL. Decisions go in `docs/decisions.md`, contract in `docs/api-contract.md`, schema in `docs/db-schema.md`, in the same commit as the code they describe.
- Migrations are additive until Task 1's down migration, which deletes list-week slots by design. They number `000034` and `000035`.
- Backend tests run against the dev database from the repo-root `.env`: from `backend/` run `set -a && . ../.env && set +a` first. Run multi-package test commands with `-p 1`, because the packages share one database.
- Apply new migrations to the dev database before running backend tests: `migrate -database "$DATABASE_URL" -path migrations up` from `backend/`.
- A week's `mode` is `"grid"` or `"list"`. A slot's `dayOfWeek` and `mealType` are both present or both `null`.
- The tab labels are exactly `Grid` and `List`. The locked-week line is exactly `This week already has recipes or a grocery list. Clear them to switch.` The confirmation title is `Switch to <grid|list> planning?` and its confirm button is `Clear and switch`.
- Keep the existing `Remove <title>` and `Servings multiplier for <title>` accessible names on list-view controls, so tests and screen readers behave the same as in the grid.
- Commit after each task, one commit per task, with the message given in the task.

## Review Focus

- Two household members at once: one adds a recipe while the other switches modes. Expected: the switch waits for the add and then reports "not empty", never leaving a half-cleared week. Pinned by `TestSetMode_WaitsForAnInFlightAddSlotAndThenRefuses` (Task 2).
- A week with a grocery list but no recipes, which is what **Reset plan** leaves behind. Expected: still locked, and switching it requires clearing the list too. Pinned by `TestSetMode_RefusesWhenOnlyAGroceryListExists` (Task 2) and the locked-tab test (Task 6).
- An old or cached page posts a grid slot with the day missing. Expected: `400`, not a recipe silently placed on Sunday. Pinned by `TestAddSlotHandler_DayWithoutMealIs400` (Task 1).
- The second household member opens a week the first created. Expected: the week keeps the creator's mode, whatever the second member prefers. Pinned by `TestGetOrCreateWeek_AnExistingWeekKeepsItsModeForTheOtherMember` (Task 3).
- The switch request fails or races. Expected: an error message, the week unchanged, and the dialog closed. Pinned by `shows a message and keeps the week when switching is refused` (Task 6).

## File Structure

**Backend — create**
- `backend/migrations/000034_planner_list_mode.up.sql` / `.down.sql` — `weekly_plans.mode`, nullable slot day and meal
- `backend/migrations/000035_users_preferred_plan_mode.up.sql` / `.down.sql`

**Backend — modify**
- `backend/internal/plans/service.go` — mode and lock logic, mode-aware slot operations, `SetMode`, preference methods
- `backend/internal/plans/handler.go` — JSON shape, `SetMode`, `Preferences`, `SetPreferences`
- `backend/internal/plans/service_test.go`, `handler_test.go`, `testdb_test.go`
- `backend/internal/grocery/generate_test.go` — generation from a list week
- `backend/internal/httpapi/router.go`, `backend/cmd/server/main.go` — routes and notifier wiring

**Frontend — create**
- `frontend/src/components/PlannerListView.tsx`, `.module.css`, `.test.tsx`
- `frontend/src/components/PlannerModeTabs.tsx`, `.module.css`, `.test.tsx`

**Frontend — modify**
- `frontend/src/lib/api.ts`, `api.test.ts`
- `frontend/src/pages/PlannerPage.tsx`, `PlannerPage.test.tsx`
- `frontend/src/components/MobilePlannerView.test.tsx` (fixtures only)
- `frontend/src/pages/SettingsPage.tsx`, `SettingsPage.module.css`, `SettingsPage.test.tsx`

**Docs — modify**
- `docs/api-contract.md`, `docs/db-schema.md`, `docs/decisions.md`, `docs/manual-test-checklist.md`

---

### Task 1: A week has a mode, and list-week slots have no day or meal

**Files:**
- Create: `backend/migrations/000034_planner_list_mode.up.sql`, `backend/migrations/000034_planner_list_mode.down.sql`
- Modify: `backend/internal/plans/service.go`, `backend/internal/plans/handler.go`, `backend/internal/plans/service_test.go`, `backend/internal/plans/handler_test.go`, `backend/internal/plans/testdb_test.go`, `backend/internal/grocery/generate_test.go`
- Modify: `docs/api-contract.md`, `docs/db-schema.md`, `docs/decisions.md`

**Interfaces:**
- Produces (Go): `plans.ModeGrid`, `plans.ModeList` (string consts); `WeeklyPlan.Mode string`, `WeeklyPlan.ModeLocked bool`; `PlanSlot.Scheduled bool` (false for a list-week slot, whose `DayOfWeek` and `MealType` are then zero values); `AddSlotInput.Unscheduled bool`; unexported `lockPlanMode(ctx, tx, planID, lock string) (string, error)` with `lockShare` and `lockUpdate`; unexported `planIsLocked(ctx, q rowQuerier, planID) (bool, error)`; test helper `setPlanMode(t, pool, planID, mode)`.
- Produces (HTTP): `WeeklyPlan` JSON gains `mode` and `modeLocked`; slot JSON `dayOfWeek` and `mealType` are `null` for list-week slots; `POST /plans/:id/slots` accepts both omitted.

- [ ] **Step 1: Add the test helper**

Append to `backend/internal/plans/testdb_test.go`:

```go
func setPlanMode(t *testing.T, pool *pgxpool.Pool, planID uuid.UUID, mode string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `UPDATE weekly_plans SET mode = $1 WHERE id = $2`, mode, planID); err != nil {
		t.Fatalf("setting plan mode: %v", err)
	}
}
```

- [ ] **Step 2: Write the failing service tests**

Append to `backend/internal/plans/service_test.go`:

```go
func newListPlan(t *testing.T, svc *Service, userID uuid.UUID) WeeklyPlan {
	t.Helper()
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	setPlanMode(t, svc.pool, plan.ID, ModeList)
	return plan
}

func TestAddSlot_ListPlanStoresARecipeWithNoDayOrMeal(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		Unscheduled: true, SlotOrder: 0, RecipeID: recipeID, ServingsMultiplier: 2,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}
	if slot.Scheduled {
		t.Error("Scheduled = true, want false for a list-week slot")
	}

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if len(reloaded.Slots) != 1 || reloaded.Slots[0].Scheduled || reloaded.Slots[0].Recipe.Title != "Chili" {
		t.Errorf("Slots = %+v, want one unscheduled Chili slot", reloaded.Slots)
	}
}

func TestAddSlot_ListPlanRejectsADayAndMeal(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	_, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "dinner", RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestAddSlot_GridPlanRejectsAnUnscheduledRecipe(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	_, err = svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		Unscheduled: true, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestAddSlot_ListPlanRejectsLeftovers(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	_, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		Unscheduled: true, IsLeftover: true, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestUpdateSlotServings_WorksOnAnUnscheduledSlot(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")
	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		Unscheduled: true, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	updated, err := svc.UpdateSlotServings(context.Background(), userID, plan.ID, slot.ID, 3)
	if err != nil {
		t.Fatalf("UpdateSlotServings returned error: %v", err)
	}
	if updated.ServingsMultiplier != 3 || updated.Scheduled {
		t.Errorf("updated = %+v, want multiplier 3 and unscheduled", updated)
	}
}

func TestMoveSlot_IsRefusedOnAListPlan(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")
	slot, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		Unscheduled: true, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	_, err = svc.MoveSlot(context.Background(), userID, plan.ID, slot.ID, 1, "dinner", 0)
	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestGetOrCreateWeek_ReportsTheModeAndWhetherItIsLocked(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if plan.Mode != ModeGrid || plan.ModeLocked {
		t.Fatalf("new plan = mode %q locked %v, want grid and unlocked", plan.Mode, plan.ModeLocked)
	}

	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}
	locked, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if !locked.ModeLocked {
		t.Error("ModeLocked = false after a recipe was added, want true")
	}

	if err := svc.ResetWeek(context.Background(), userID, plan.ID); err != nil {
		t.Fatalf("ResetWeek returned error: %v", err)
	}
	reset, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if reset.ModeLocked {
		t.Error("ModeLocked = true after the plan was reset with no grocery list, want false")
	}
}
```

- [ ] **Step 3: Write the failing handler tests**

Append to `backend/internal/plans/handler_test.go`:

```go
func TestAddSlotHandler_ListPlanSlotComesBackWithNullDayAndMeal(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan := newListPlan(t, svc, userID)
	recipeID := createTestRecipe(t, svc.pool, &userID, "manual", "Chili")

	body, _ := json.Marshal(map[string]any{"recipeId": recipeID.String(), "slotOrder": 0, "servingsMultiplier": 1})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/"+plan.ID.String()+"/slots", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddSlot(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if string(raw["dayOfWeek"]) != "null" || string(raw["mealType"]) != "null" {
		t.Errorf("dayOfWeek = %s, mealType = %s, want null and null", raw["dayOfWeek"], raw["mealType"])
	}
}

func TestAddSlotHandler_DayWithoutMealIs400(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, svc.pool, &userID, "manual", "Oatmeal")

	body, _ := json.Marshal(map[string]any{"dayOfWeek": 2, "recipeId": recipeID.String(), "servingsMultiplier": 1})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/"+plan.ID.String()+"/slots", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddSlot(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestAddSlotHandler_NoDayOrMealOnAGridWeekIs400(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, svc.pool, &userID, "manual", "Oatmeal")

	body, _ := json.Marshal(map[string]any{"recipeId": recipeID.String(), "servingsMultiplier": 1})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/"+plan.ID.String()+"/slots", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddSlot(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestGetWeekHandler_IncludesModeAndLock(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/plans?weekStart=2026-09-06", nil), userID)
	rec := httptest.NewRecorder()
	handler.Plans(rec, req)

	var resp weeklyPlanResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Mode != ModeGrid || resp.ModeLocked {
		t.Errorf("mode = %q locked = %v, want grid and false", resp.Mode, resp.ModeLocked)
	}
}
```

Also update the existing assertion in `handler_test.go` (it currently reads `resp.DayOfWeek != 3 || resp.MealType != "dinner" || resp.SlotOrder != 1`), because those fields become pointers:

```go
	if resp.DayOfWeek == nil || *resp.DayOfWeek != 3 || resp.MealType == nil || *resp.MealType != "dinner" || resp.SlotOrder != 1 {
```

- [ ] **Step 4: Write the failing grocery test**

Append to `backend/internal/grocery/generate_test.go`:

```go
func TestGenerate_WorksFromAListWeekWhoseSlotsHaveNoDayOrMeal(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	if _, err := pool.Exec(context.Background(), `UPDATE weekly_plans SET mode = 'list' WHERE id = $1`, planID); err != nil {
		t.Fatalf("setting list mode: %v", err)
	}
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	flourID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, flourID, cupID, 2)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, flourID, cupID, 1)
	for i, recipeID := range []uuid.UUID{recipeA, recipeB} {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier)
			 VALUES ($1, NULL, NULL, $2, $3, 1)`,
			planID, i, recipeID,
		); err != nil {
			t.Fatalf("inserting list slot: %v", err)
		}
	}

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if len(list.Items) != 1 || list.Items[0].Quantity != 3 || list.Items[0].Unit != "cup" {
		t.Errorf("Items = %+v, want one line of 3 cup", list.Items)
	}
}
```

- [ ] **Step 5: Run the tests to verify they fail**

Run (from `backend/`): `set -a && . ../.env && set +a && go test ./internal/plans/ ./internal/grocery/ -run 'ListPlan|Unscheduled|ListWeek|ModeAndLock|DayWithoutMeal|NoDayOrMeal|ReportsTheMode|MoveSlot_IsRefused' -v 2>&1 | head -40`
Expected: build FAIL with `undefined: ModeList`, `unknown field Unscheduled`, `plan.Mode undefined`.

- [ ] **Step 6: Write the migration**

`backend/migrations/000034_planner_list_mode.up.sql`:

```sql
ALTER TABLE weekly_plans
  ADD COLUMN mode text NOT NULL DEFAULT 'grid' CHECK (mode IN ('grid', 'list'));

ALTER TABLE plan_slots
  ALTER COLUMN day_of_week DROP NOT NULL,
  ALTER COLUMN meal_type DROP NOT NULL,
  ADD CONSTRAINT plan_slots_day_and_meal_together CHECK ((day_of_week IS NULL) = (meal_type IS NULL));
```

`backend/migrations/000034_planner_list_mode.down.sql`:

```sql
ALTER TABLE plan_slots DROP CONSTRAINT plan_slots_day_and_meal_together;
DELETE FROM plan_slots WHERE day_of_week IS NULL;
ALTER TABLE plan_slots
  ALTER COLUMN day_of_week SET NOT NULL,
  ALTER COLUMN meal_type SET NOT NULL;
ALTER TABLE weekly_plans DROP COLUMN mode;
```

Apply it (from `backend/`): `set -a && . ../.env && set +a && migrate -database "$DATABASE_URL" -path migrations up`
Expected: `34/u planner_list_mode`.

- [ ] **Step 7: Implement the service changes**

In `backend/internal/plans/service.go`, add after the `validMealTypes` map:

```go
const (
	ModeGrid = "grid"
	ModeList = "list"
)

const (
	lockShare  = "FOR SHARE"
	lockUpdate = "FOR UPDATE"
)

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
}
```

Change the types:

```go
type PlanSlot struct {
	ID                 uuid.UUID
	Scheduled          bool
	DayOfWeek          int
	MealType           string
	SlotOrder          int
	Recipe             SlotRecipe
	ServingsMultiplier float64
	IsLeftover         bool
}

func (p *PlanSlot) setPosition(day *int, meal *string) {
	if day == nil || meal == nil {
		p.Scheduled = false
		return
	}
	p.Scheduled = true
	p.DayOfWeek = *day
	p.MealType = *meal
}

type WeeklyPlan struct {
	ID            uuid.UUID
	WeekStartDate time.Time
	Mode          string
	ModeLocked    bool
	Slots         []PlanSlot
}

type AddSlotInput struct {
	Unscheduled        bool
	DayOfWeek          int
	MealType           string
	SlotOrder          int
	RecipeID           uuid.UUID
	ServingsMultiplier float64
	IsLeftover         bool
}
```

Add the helpers (after `householdIDForUser`):

```go
func planIsLocked(ctx context.Context, q rowQuerier, planID uuid.UUID) (bool, error) {
	var locked bool
	err := q.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM plan_slots WHERE weekly_plan_id = $1)
		     OR EXISTS (SELECT 1 FROM grocery_lists WHERE weekly_plan_id = $1)`,
		planID,
	).Scan(&locked)
	return locked, err
}

func lockPlanMode(ctx context.Context, tx pgx.Tx, planID uuid.UUID, lock string) (string, error) {
	var mode string
	err := tx.QueryRow(ctx, `SELECT mode FROM weekly_plans WHERE id = $1 `+lock, planID).Scan(&mode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return mode, nil
}
```

Replace the body of `GetOrCreateWeek` with:

```go
func (s *Service) GetOrCreateWeek(ctx context.Context, userID uuid.UUID, weekStart time.Time) (WeeklyPlan, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WeeklyPlan{}, err
	}
	defer tx.Rollback(ctx)

	householdID, err := householdIDForUser(ctx, tx, userID)
	if err != nil {
		return WeeklyPlan{}, err
	}

	var plan WeeklyPlan
	err = tx.QueryRow(ctx,
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date) VALUES ($1, $2, $3)
		 ON CONFLICT (household_id, week_start_date) DO UPDATE SET household_id = EXCLUDED.household_id
		 RETURNING id, week_start_date, mode`,
		userID, householdID, weekStart,
	).Scan(&plan.ID, &plan.WeekStartDate, &plan.Mode)
	if err != nil {
		return WeeklyPlan{}, err
	}

	plan.ModeLocked, err = planIsLocked(ctx, tx, plan.ID)
	if err != nil {
		return WeeklyPlan{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return WeeklyPlan{}, err
	}

	slots, err := s.loadSlots(ctx, plan.ID)
	if err != nil {
		return WeeklyPlan{}, err
	}
	plan.Slots = slots

	return plan, nil
}
```

Replace `AddSlot` with:

```go
func (s *Service) AddSlot(ctx context.Context, userID, planID uuid.UUID, input AddSlotInput) (PlanSlot, error) {
	if input.Unscheduled {
		if input.IsLeftover {
			return PlanSlot{}, validationErrorf("a list week has no leftover slots")
		}
	} else {
		if input.DayOfWeek < 0 || input.DayOfWeek > 6 {
			return PlanSlot{}, validationErrorf("dayOfWeek must be between 0 and 6")
		}
		if !validMealTypes[input.MealType] {
			return PlanSlot{}, validationErrorf("invalid meal type %q", input.MealType)
		}
	}
	if input.ServingsMultiplier <= 0 {
		return PlanSlot{}, validationErrorf("servingsMultiplier must be greater than zero")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return PlanSlot{}, err
	}
	defer tx.Rollback(ctx)

	if err := checkPlanOwnership(ctx, tx, userID, planID); err != nil {
		return PlanSlot{}, err
	}

	mode, err := lockPlanMode(ctx, tx, planID, lockShare)
	if err != nil {
		return PlanSlot{}, err
	}
	if input.Unscheduled && mode != ModeList {
		return PlanSlot{}, validationErrorf("this week is planned by day, so a recipe needs a day and a meal")
	}
	if !input.Unscheduled && mode != ModeGrid {
		return PlanSlot{}, validationErrorf("this week is planned as a list, so a recipe has no day or meal")
	}

	var recipeTitle string
	err = tx.QueryRow(ctx,
		`SELECT title FROM recipes WHERE id = $1 AND (
		   owner_user_id IN (SELECT user_id FROM household_members WHERE household_id = (SELECT household_id FROM household_members WHERE user_id = $2))
		   OR source_type = 'starter'
		 )`,
		input.RecipeID, userID,
	).Scan(&recipeTitle)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PlanSlot{}, validationErrorf("recipe not found")
		}
		return PlanSlot{}, err
	}

	slot := PlanSlot{
		Scheduled:          !input.Unscheduled,
		SlotOrder:          input.SlotOrder,
		ServingsMultiplier: input.ServingsMultiplier,
		Recipe:             SlotRecipe{ID: input.RecipeID, Title: recipeTitle},
		IsLeftover:         input.IsLeftover,
	}
	var day, meal interface{}
	if !input.Unscheduled {
		slot.DayOfWeek = input.DayOfWeek
		slot.MealType = input.MealType
		day = input.DayOfWeek
		meal = input.MealType
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id`,
		planID, day, meal, input.SlotOrder, input.RecipeID, input.ServingsMultiplier, input.IsLeftover,
	).Scan(&slot.ID)
	if err != nil {
		return PlanSlot{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return PlanSlot{}, err
	}
	return slot, nil
}
```

In `UpdateSlotServings`, replace the declarations and scan:

```go
	var slot PlanSlot
	var recipeID uuid.UUID
	var day *int
	var meal *string
	err = tx.QueryRow(ctx,
		`UPDATE plan_slots SET servings_multiplier = $1
		 WHERE id = $2 AND weekly_plan_id = $3
		 RETURNING id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover`,
		multiplier, slotID, planID,
	).Scan(&slot.ID, &day, &meal, &slot.SlotOrder, &recipeID, &slot.ServingsMultiplier, &slot.IsLeftover)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PlanSlot{}, ErrNotFound
		}
		return PlanSlot{}, err
	}
	slot.setPosition(day, meal)
```

In `MoveSlot`, add after the `checkPlanOwnership` call:

```go
	mode, err := lockPlanMode(ctx, tx, planID, lockShare)
	if err != nil {
		return PlanSlot{}, err
	}
	if mode != ModeGrid {
		return PlanSlot{}, validationErrorf("a list week has no days or meals to move a recipe between")
	}
```

and replace its declarations and scan:

```go
	var slot PlanSlot
	var recipeID uuid.UUID
	var day *int
	var meal *string
	err = tx.QueryRow(ctx,
		`UPDATE plan_slots SET day_of_week = $1, meal_type = $2, slot_order = $3
		 WHERE id = $4 AND weekly_plan_id = $5
		 RETURNING id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover`,
		dayOfWeek, mealType, slotOrder, slotID, planID,
	).Scan(&slot.ID, &day, &meal, &slot.SlotOrder, &recipeID, &slot.ServingsMultiplier, &slot.IsLeftover)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PlanSlot{}, ErrNotFound
		}
		return PlanSlot{}, err
	}
	slot.setPosition(day, meal)
```

In `loadSlots`, replace the loop body:

```go
	slots := []PlanSlot{}
	for rows.Next() {
		var s PlanSlot
		var day *int
		var meal *string
		if err := rows.Scan(&s.ID, &day, &meal, &s.SlotOrder, &s.ServingsMultiplier, &s.IsLeftover, &s.Recipe.ID, &s.Recipe.Title); err != nil {
			return nil, err
		}
		s.setPosition(day, meal)
		slots = append(slots, s)
	}
	return slots, rows.Err()
```

- [ ] **Step 8: Implement the handler changes**

In `backend/internal/plans/handler.go`, replace `slotResponse` and `toSlotResponse`:

```go
type slotResponse struct {
	ID                 string             `json:"id"`
	DayOfWeek          *int               `json:"dayOfWeek"`
	MealType           *string            `json:"mealType"`
	SlotOrder          int                `json:"slotOrder"`
	Recipe             slotRecipeResponse `json:"recipe"`
	ServingsMultiplier float64            `json:"servingsMultiplier"`
	IsLeftover         bool               `json:"isLeftover"`
}

func toSlotResponse(s PlanSlot) slotResponse {
	resp := slotResponse{
		ID:                 s.ID.String(),
		SlotOrder:          s.SlotOrder,
		Recipe:             slotRecipeResponse{ID: s.Recipe.ID.String(), Title: s.Recipe.Title},
		ServingsMultiplier: s.ServingsMultiplier,
		IsLeftover:         s.IsLeftover,
	}
	if s.Scheduled {
		day, meal := s.DayOfWeek, s.MealType
		resp.DayOfWeek = &day
		resp.MealType = &meal
	}
	return resp
}
```

Replace `weeklyPlanResponse` and `toWeeklyPlanResponse`:

```go
type weeklyPlanResponse struct {
	ID            string         `json:"id"`
	WeekStartDate string         `json:"weekStartDate"`
	Mode          string         `json:"mode"`
	ModeLocked    bool           `json:"modeLocked"`
	Slots         []slotResponse `json:"slots"`
}

func toWeeklyPlanResponse(p WeeklyPlan) weeklyPlanResponse {
	slots := make([]slotResponse, len(p.Slots))
	for i, s := range p.Slots {
		slots[i] = toSlotResponse(s)
	}
	return weeklyPlanResponse{
		ID:            p.ID.String(),
		WeekStartDate: p.WeekStartDate.Format(dateLayout),
		Mode:          p.Mode,
		ModeLocked:    p.ModeLocked,
		Slots:         slots,
	}
}
```

Replace `addSlotRequest` and the part of `AddSlot` that builds the input:

```go
type addSlotRequest struct {
	DayOfWeek          *int    `json:"dayOfWeek"`
	MealType           *string `json:"mealType"`
	SlotOrder          int     `json:"slotOrder"`
	RecipeID           string  `json:"recipeId"`
	ServingsMultiplier float64 `json:"servingsMultiplier"`
	IsLeftover         bool    `json:"isLeftover"`
}
```

```go
	unscheduled := req.DayOfWeek == nil && req.MealType == nil
	if !unscheduled && (req.DayOfWeek == nil || req.MealType == nil) {
		auth.WriteError(w, http.StatusBadRequest, "validation_error", "dayOfWeek and mealType must be given together or both left out")
		return
	}

	input := AddSlotInput{
		Unscheduled:        unscheduled,
		SlotOrder:          req.SlotOrder,
		RecipeID:           recipeID,
		ServingsMultiplier: multiplier,
		IsLeftover:         req.IsLeftover,
	}
	if !unscheduled {
		input.DayOfWeek = *req.DayOfWeek
		input.MealType = *req.MealType
	}

	slot, err := h.svc.AddSlot(r.Context(), userID, planID, input)
```

(The existing `slot, err := h.svc.AddSlot(...)` call and its `if err != nil` block are replaced by the lines above plus the unchanged `if err != nil { writePlanError(w, r, err); return }`.)

- [ ] **Step 9: Run the tests to verify they pass**

Run (from `backend/`): `set -a && . ../.env && set +a && go build ./... && go vet ./internal/plans/ && go test -p 1 ./internal/plans/ ./internal/grocery/ 2>&1 | tail -15`
Expected: `ok` for both packages. Any failure means an existing test relied on the old shape: fix the test, not the behavior.

- [ ] **Step 10: Update the docs**

`docs/api-contract.md`: in the Weekly Planner table, replace the `POST /plans/:id/slots` row's request-body and response cells with:

```
| POST | /plans/:id/slots | `{ dayOfWeek, mealType, slotOrder, recipeId, servingsMultiplier }`. In a list week send neither `dayOfWeek` nor `mealType` (omit them or send `null`); sending only one of the two is `400`. A grid week requires both and a list week refuses them (`400`) | `201` `PlanSlot` | FR13, FR14 |
```

and append to the `PUT /plans/:id/slots/:slotId/move` row: ` A list week has nothing to move between: `400`.`

Replace the `WeeklyPlan` shape block with:

````
`WeeklyPlan` shape (response):
```json
{
  "id": "uuid",
  "weekStartDate": "2026-09-07",
  "mode": "grid",
  "modeLocked": false,
  "slots": [
    {
      "id": "uuid",
      "dayOfWeek": 0,
      "mealType": "breakfast",
      "slotOrder": 0,
      "recipe": { "id": "uuid", "title": "Oatmeal" },
      "servingsMultiplier": 1
    }
  ]
}
```

`mode` is `"grid"` or `"list"`. `modeLocked` is true when the week has any slot or a grocery list. In a list week every slot's `dayOfWeek` and `mealType` are `null`, and slots are shown in `slotOrder`.
````

`docs/db-schema.md`: in `### weekly_plans` add the row `| mode | text, not null, default 'grid' | 'grid' \| 'list'. A list week's slots have no day or meal; see docs/decisions.md |` before the unique-constraint row. In `### plan_slots` change the `day_of_week` row to `| day_of_week | integer, nullable | 0–6; null only in a list week |`, the `meal_type` row to `| meal_type | text, nullable | 'breakfast' \| 'lunch' \| 'dinner' \| 'snack'; null exactly when day_of_week is null (check constraint plan_slots_day_and_meal_together) |`.

`docs/decisions.md`: insert immediately before the line `## Grocery list` (the one followed by `### Different count units never merge`):

```
### Recipes in a list week have no day or meal

A week planned as a list holds recipes with no day and no meal, so `plan_slots.day_of_week` and `meal_type` are nullable together: both set (a grid week) or both null (a list week). The database enforces the pairing and the server enforces which one a week accepts, because the check needs the week's mode and a column constraint cannot see another table. A list week also refuses leftover slots and moves, since both depend on a position that does not exist there. A request that gives a day without a meal, or a meal without a day, is rejected instead of guessing, because a missing day used to mean Sunday.

Grocery generation and the staleness fingerprint need no change: they never read the day or the meal, so a list week produces its list exactly as a grid week does.

Applies to: adding, moving and reading plan slots.
```

- [ ] **Step 11: Commit**

```bash
git add backend docs
git commit -m "feat(planner): a week has a mode, and list-week recipes have no day or meal"
```

---

### Task 2: Switching a week's mode locks and clears atomically

**Files:**
- Modify: `backend/internal/plans/service.go`, `backend/internal/plans/handler.go`, `backend/internal/plans/service_test.go`, `backend/internal/plans/handler_test.go`, `backend/internal/httpapi/router.go`, `backend/cmd/server/main.go`
- Modify: `docs/api-contract.md`, `docs/decisions.md`

**Interfaces:**
- Consumes: `ModeGrid`, `ModeList`, `lockPlanMode`, `lockUpdate`, `planIsLocked`, `WeeklyPlan`, `checkPlanOwnership` (Task 1).
- Produces: `ErrPlanNotEmpty`; `(*Service).SetMode(ctx, userID, planID uuid.UUID, mode string, clear bool) (WeeklyPlan, error)`; `Notifier` interface and `(*Service).WithNotifier(n Notifier) *Service`; `(*Handler).SetMode`; route `PUT /api/v1/plans/{id}/mode` with body `{ "mode": "grid"|"list", "clear": bool }`, responses `200` `WeeklyPlan`, `400 validation_error`, `404`, `403`, `409 plan_not_empty`.

- [ ] **Step 1: Write the failing service tests**

Append to `backend/internal/plans/service_test.go` (add `"tablewise/backend/internal/events"` to the imports; `time` is already imported there):

```go
type recordingNotifier struct {
	households []uuid.UUID
	events     []events.Event
}

func (n *recordingNotifier) Publish(householdID uuid.UUID, ev events.Event) {
	n.households = append(n.households, householdID)
	n.events = append(n.events, ev)
}

func insertGroceryList(t *testing.T, pool *pgxpool.Pool, planID uuid.UUID) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO grocery_lists (weekly_plan_id) VALUES ($1)`, planID); err != nil {
		t.Fatalf("inserting grocery list: %v", err)
	}
}

func countRows(t *testing.T, pool *pgxpool.Pool, query string, args ...interface{}) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("counting rows: %v", err)
	}
	return n
}

func TestSetMode_ChangesAnEmptyWeekWithoutClearing(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	updated, err := svc.SetMode(context.Background(), userID, plan.ID, ModeList, false)
	if err != nil {
		t.Fatalf("SetMode returned error: %v", err)
	}
	if updated.Mode != ModeList || updated.ModeLocked || len(updated.Slots) != 0 {
		t.Errorf("updated = %+v, want an unlocked empty list week", updated)
	}
}

func TestSetMode_RefusesAWeekThatHasRecipes(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	_, err = svc.SetMode(context.Background(), userID, plan.ID, ModeList, false)

	if !errors.Is(err, ErrPlanNotEmpty) {
		t.Fatalf("err = %v, want ErrPlanNotEmpty", err)
	}
	after, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if after.Mode != ModeGrid || len(after.Slots) != 1 {
		t.Errorf("week = mode %q with %d slots, want it left as a grid week with 1 slot", after.Mode, len(after.Slots))
	}
}

func TestSetMode_RefusesWhenOnlyAGroceryListExists(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	insertGroceryList(t, pool, plan.ID)

	_, err = svc.SetMode(context.Background(), userID, plan.ID, ModeList, false)

	if !errors.Is(err, ErrPlanNotEmpty) {
		t.Errorf("err = %v, want ErrPlanNotEmpty", err)
	}
}

func TestSetMode_ClearRemovesRecipesAndTheGroceryListThenSwitches(t *testing.T) {
	pool := testPool(t)
	notifier := &recordingNotifier{}
	svc := NewService(pool).WithNotifier(notifier)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}
	insertGroceryList(t, pool, plan.ID)

	updated, err := svc.SetMode(context.Background(), userID, plan.ID, ModeList, true)
	if err != nil {
		t.Fatalf("SetMode returned error: %v", err)
	}

	if updated.Mode != ModeList || updated.ModeLocked || len(updated.Slots) != 0 {
		t.Errorf("updated = %+v, want an unlocked empty list week", updated)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM grocery_lists WHERE weekly_plan_id = $1`, plan.ID); n != 0 {
		t.Errorf("grocery lists left = %d, want 0", n)
	}
	if len(notifier.events) != 1 || notifier.events[0].Type != events.TypeGroceryListDeleted || notifier.events[0].PlanID != plan.ID {
		t.Errorf("events = %+v, want one groceryList.deleted for the plan", notifier.events)
	}
}

func TestSetMode_ClearWithNoGroceryListPublishesNothing(t *testing.T) {
	pool := testPool(t)
	notifier := &recordingNotifier{}
	svc := NewService(pool).WithNotifier(notifier)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	if _, err := svc.SetMode(context.Background(), userID, plan.ID, ModeList, true); err != nil {
		t.Fatalf("SetMode returned error: %v", err)
	}

	if len(notifier.events) != 0 {
		t.Errorf("events = %+v, want none when no list was deleted", notifier.events)
	}
}

func TestSetMode_ToTheSameModeLeavesEverythingAlone(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	updated, err := svc.SetMode(context.Background(), userID, plan.ID, ModeGrid, true)
	if err != nil {
		t.Fatalf("SetMode returned error: %v", err)
	}

	if updated.Mode != ModeGrid || len(updated.Slots) != 1 || !updated.ModeLocked {
		t.Errorf("updated = %+v, want the grid week untouched and still locked", updated)
	}
}

func TestSetMode_RejectsAnUnknownMode(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	_, err = svc.SetMode(context.Background(), userID, plan.ID, "table", false)

	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestSetMode_ForbidsAnotherHouseholdsPlan(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	owner := createTestUser(t, pool)
	stranger := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), owner, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	_, err = svc.SetMode(context.Background(), stranger, plan.ID, ModeList, false)

	if !errors.Is(err, ErrForbidden) {
		t.Errorf("err = %v, want ErrForbidden", err)
	}
}

func TestSetMode_WaitsForAnInFlightAddSlotAndThenRefuses(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Oatmeal")

	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("beginning transaction: %v", err)
	}
	defer tx.Rollback(ctx)
	if _, err := lockPlanMode(ctx, tx, plan.ID, lockShare); err != nil {
		t.Fatalf("locking plan: %v", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id) VALUES ($1, 0, 'dinner', 0, $2)`,
		plan.ID, recipeID,
	); err != nil {
		t.Fatalf("inserting slot: %v", err)
	}

	result := make(chan error, 1)
	go func() {
		_, err := svc.SetMode(ctx, userID, plan.ID, ModeList, false)
		result <- err
	}()
	select {
	case err := <-result:
		t.Fatalf("SetMode returned %v before the in-flight add committed", err)
	case <-time.After(300 * time.Millisecond):
	}

	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("committing the add: %v", err)
	}
	if err := <-result; !errors.Is(err, ErrPlanNotEmpty) {
		t.Errorf("err = %v, want ErrPlanNotEmpty once the add committed", err)
	}
}
```

Also add `"github.com/jackc/pgx/v5/pgxpool"` to `service_test.go`'s imports.

- [ ] **Step 2: Write the failing handler tests**

Append to `backend/internal/plans/handler_test.go`:

```go
func putMode(t *testing.T, handler *Handler, userID uuid.UUID, planID uuid.UUID, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPut, "/api/v1/plans/"+planID.String()+"/mode", bytes.NewReader(raw)), userID),
		map[string]string{"id": planID.String()},
	)
	rec := httptest.NewRecorder()
	handler.SetMode(rec, req)
	return rec
}

func TestSetModeHandler_ChangesAnEmptyWeek(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	rec := putMode(t, handler, userID, plan.ID, map[string]any{"mode": "list"})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp weeklyPlanResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Mode != "list" || resp.ModeLocked {
		t.Errorf("mode = %q locked = %v, want list and false", resp.Mode, resp.ModeLocked)
	}
}

func TestSetModeHandler_LockedWeekWithoutClearIs409(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, svc.pool, &userID, "manual", "Oatmeal")
	if _, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "breakfast", RecipeID: recipeID, ServingsMultiplier: 1,
	}); err != nil {
		t.Fatalf("AddSlot returned error: %v", err)
	}

	rec := putMode(t, handler, userID, plan.ID, map[string]any{"mode": "list"})

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body = %s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("plan_not_empty")) {
		t.Errorf("body = %s, want error code plan_not_empty", rec.Body.String())
	}
}

func TestSetModeHandler_UnknownModeIs400(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	rec := putMode(t, handler, userID, plan.ID, map[string]any{"mode": "table"})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run (from `backend/`): `set -a && . ../.env && set +a && go test ./internal/plans/ -run 'SetMode' 2>&1 | head -20`
Expected: build FAIL with `undefined: ErrPlanNotEmpty`, `svc.SetMode undefined`, `WithNotifier undefined`, `handler.SetMode undefined`.

- [ ] **Step 4: Implement the service**

In `backend/internal/plans/service.go`, add `"log"` and `"tablewise/backend/internal/events"` to the imports. Add to the `var (...)` error block:

```go
	ErrPlanNotEmpty = errors.New("plan has recipes or a grocery list")
```

Change the `Service` struct and add the notifier plumbing:

```go
type Service struct {
	pool     *pgxpool.Pool
	notifier Notifier
}

type Notifier interface {
	Publish(householdID uuid.UUID, ev events.Event)
}

func (s *Service) WithNotifier(n Notifier) *Service {
	s.notifier = n
	return s
}
```

Add `SetMode`:

```go
func (s *Service) SetMode(ctx context.Context, userID, planID uuid.UUID, mode string, clear bool) (WeeklyPlan, error) {
	if mode != ModeGrid && mode != ModeList {
		return WeeklyPlan{}, validationErrorf("mode must be %q or %q", ModeGrid, ModeList)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WeeklyPlan{}, err
	}
	defer tx.Rollback(ctx)

	if err := checkPlanOwnership(ctx, tx, userID, planID); err != nil {
		return WeeklyPlan{}, err
	}

	current, err := lockPlanMode(ctx, tx, planID, lockUpdate)
	if err != nil {
		return WeeklyPlan{}, err
	}

	deletedList := false
	if current != mode {
		locked, err := planIsLocked(ctx, tx, planID)
		if err != nil {
			return WeeklyPlan{}, err
		}
		if locked && !clear {
			return WeeklyPlan{}, ErrPlanNotEmpty
		}
		if locked {
			tag, err := tx.Exec(ctx, `DELETE FROM grocery_lists WHERE weekly_plan_id = $1`, planID)
			if err != nil {
				return WeeklyPlan{}, err
			}
			deletedList = tag.RowsAffected() > 0
			if _, err := tx.Exec(ctx, `DELETE FROM plan_slots WHERE weekly_plan_id = $1`, planID); err != nil {
				return WeeklyPlan{}, err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE weekly_plans SET mode = $1 WHERE id = $2`, mode, planID); err != nil {
			return WeeklyPlan{}, err
		}
	}

	var plan WeeklyPlan
	var householdID uuid.UUID
	err = tx.QueryRow(ctx,
		`SELECT id, week_start_date, mode, household_id FROM weekly_plans WHERE id = $1`,
		planID,
	).Scan(&plan.ID, &plan.WeekStartDate, &plan.Mode, &householdID)
	if err != nil {
		return WeeklyPlan{}, err
	}
	plan.ModeLocked, err = planIsLocked(ctx, tx, planID)
	if err != nil {
		return WeeklyPlan{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return WeeklyPlan{}, err
	}

	if deletedList && s.notifier != nil {
		s.notifier.Publish(householdID, events.Event{
			Type:   events.TypeGroceryListDeleted,
			PlanID: planID,
			Origin: events.OriginFromContext(ctx),
		})
	}

	slots, err := s.loadSlots(ctx, planID)
	if err != nil {
		log.Printf("plans: loading slots after a mode change for plan %v: %v", planID, err)
		return WeeklyPlan{}, err
	}
	plan.Slots = slots
	return plan, nil
}
```

- [ ] **Step 5: Implement the handler and routes**

In `backend/internal/plans/handler.go` add, before `writePlanError`:

```go
type setModeRequest struct {
	Mode  string `json:"mode"`
	Clear bool   `json:"clear"`
}

func (h *Handler) SetMode(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	planID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		auth.WriteError(w, http.StatusNotFound, "not_found", "plan not found")
		return
	}

	var req setModeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		auth.WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	plan, err := h.svc.SetMode(r.Context(), userID, planID, req.Mode, req.Clear)
	if err != nil {
		writePlanError(w, r, err)
		return
	}

	auth.WriteJSON(w, http.StatusOK, toWeeklyPlanResponse(plan))
}
```

and add this case to the `switch` in `writePlanError`:

```go
	case errors.Is(err, ErrPlanNotEmpty):
		auth.WriteError(w, http.StatusConflict, "plan_not_empty", "this week has recipes or a grocery list; clear them to change how it is planned")
```

In `backend/internal/httpapi/router.go`, after the `DELETE /api/v1/plans/{id}/slots` line add:

```go
	mux.Handle("PUT /api/v1/plans/{id}/mode", requireAuth(http.HandlerFunc(plansHandler.SetMode)))
```

In `backend/cmd/server/main.go` change `plansService := plans.NewService(pool)` to:

```go
	plansService := plans.NewService(pool).WithNotifier(eventsHub)
```

- [ ] **Step 6: Run the tests to verify they pass**

Run (from `backend/`): `set -a && . ../.env && set +a && go build ./... && go vet ./... && go test -p 1 ./internal/plans/ ./internal/httpapi/ ./internal/grocery/ 2>&1 | tail -10`
Expected: `ok` for each package.

- [ ] **Step 7: Update the docs**

`docs/api-contract.md`: add a row to the Weekly Planner table after the `DELETE /plans/:id/slots` row:

```
| PUT | /plans/:id/mode | `{ mode: "grid" \| "list", clear?: boolean }` | `200` `WeeklyPlan` — changes how the week is planned. Choosing the mode the week already has changes nothing. A week that has any slot or a grocery list is locked: without `clear: true` it is `409 plan_not_empty`, and with `clear: true` the server deletes every slot and the grocery list, sets the mode, and publishes `groceryList.deleted` if a list was removed, all in one transaction. `400` for an unknown mode, `403`/`404` as for other plan routes | List planning mode |
```

`docs/decisions.md`: insert immediately before `## Grocery list` (after the entry added in Task 1):

```
### A week's mode locks once it has recipes or a grocery list

A week never mixes grid and list recipes, and the way to keep that true is to refuse a mode change while the week has anything in it, slots or a grocery list. A grocery list counts because a list left behind from the old mode would be merged into the new one when regenerated, leaving items from recipes that are gone; deleting a list is already the documented way to start over. The server treats a week with a list but no recipes, which is what Reset plan leaves, as locked too.

Unlocking is one request that clears the recipes and the list and changes the mode together, so the person confirms once and a household member adding a recipe at the same moment cannot leave the week half cleared. The change takes the week's row lock exclusively and adding a recipe takes it shared, so the two serialize: an add that commits first makes the change report that the week is not empty, and a change that commits first makes the add fail because its recipe no longer matches the mode. Deleting the list publishes the same live-sync event as deleting it from the grocery page, so the other phone drops its cached copy.

Applies to: changing a week's planning mode.
```

- [ ] **Step 8: Commit**

```bash
git add backend docs
git commit -m "feat(planner): lock a week's mode once it has recipes, and clear atomically to switch"
```

---

### Task 3: A preferred planning style decides a new week's mode

**Files:**
- Create: `backend/migrations/000035_users_preferred_plan_mode.up.sql`, `backend/migrations/000035_users_preferred_plan_mode.down.sql`
- Modify: `backend/internal/plans/service.go`, `backend/internal/plans/handler.go`, `backend/internal/plans/service_test.go`, `backend/internal/plans/handler_test.go`, `backend/internal/httpapi/router.go`
- Modify: `docs/api-contract.md`, `docs/db-schema.md`, `docs/decisions.md`

**Interfaces:**
- Consumes: `ModeGrid`, `ModeList`, `GetOrCreateWeek`, `ErrValidation`, `ErrNotFound`, test helper `joinHousehold(t, pool, a, b)` (already in `testdb_test.go`).
- Produces: `(*Service).GetPlanModePreference(ctx, userID uuid.UUID) (string, error)`; `(*Service).SetPlanModePreference(ctx, userID uuid.UUID, mode string) error`; `(*Handler).Preferences`, `(*Handler).SetPreferences`; routes `GET /api/v1/preferences` → `200 { "planMode": "grid"|"list" }`, `PUT /api/v1/preferences` with `{ "planMode": ... }` → `200` same shape, `400` for an unknown mode.

- [ ] **Step 1: Write the failing service tests**

Append to `backend/internal/plans/service_test.go`:

```go
func TestPlanModePreference_DefaultsToGridAndCanBeChanged(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)

	initial, err := svc.GetPlanModePreference(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetPlanModePreference returned error: %v", err)
	}
	if initial != ModeGrid {
		t.Errorf("initial = %q, want grid", initial)
	}

	if err := svc.SetPlanModePreference(context.Background(), userID, ModeList); err != nil {
		t.Fatalf("SetPlanModePreference returned error: %v", err)
	}
	changed, err := svc.GetPlanModePreference(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetPlanModePreference returned error: %v", err)
	}
	if changed != ModeList {
		t.Errorf("changed = %q, want list", changed)
	}
}

func TestSetPlanModePreference_RejectsAnUnknownMode(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)

	err := svc.SetPlanModePreference(context.Background(), userID, "table")

	if !errors.Is(err, ErrValidation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestGetOrCreateWeek_ANewWeekStartsInThePreferredMode(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	if err := svc.SetPlanModePreference(context.Background(), userID, ModeList); err != nil {
		t.Fatalf("SetPlanModePreference returned error: %v", err)
	}

	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	if plan.Mode != ModeList {
		t.Errorf("Mode = %q, want list", plan.Mode)
	}
}

func TestGetOrCreateWeek_ChangingThePreferenceLeavesAnExistingWeekAlone(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	if _, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06")); err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	if err := svc.SetPlanModePreference(context.Background(), userID, ModeList); err != nil {
		t.Fatalf("SetPlanModePreference returned error: %v", err)
	}

	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	if plan.Mode != ModeGrid {
		t.Errorf("Mode = %q, want the existing week to stay grid", plan.Mode)
	}
}

func TestGetOrCreateWeek_AnExistingWeekKeepsItsModeForTheOtherMember(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	creator := createTestUser(t, pool)
	other := createTestUser(t, pool)
	joinHousehold(t, pool, creator, other)
	if err := svc.SetPlanModePreference(context.Background(), other, ModeList); err != nil {
		t.Fatalf("SetPlanModePreference returned error: %v", err)
	}
	if _, err := svc.GetOrCreateWeek(context.Background(), creator, mustDate(t, "2026-09-06")); err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	plan, err := svc.GetOrCreateWeek(context.Background(), other, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	if plan.Mode != ModeGrid {
		t.Errorf("Mode = %q, want the creator's grid mode", plan.Mode)
	}
}
```

- [ ] **Step 2: Write the failing handler tests**

Append to `backend/internal/plans/handler_test.go`:

```go
func TestPreferencesHandler_RoundTrips(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	getRec := httptest.NewRecorder()
	handler.Preferences(getRec, withUser(httptest.NewRequest(http.MethodGet, "/api/v1/preferences", nil), userID))
	if getRec.Code != http.StatusOK || !bytes.Contains(getRec.Body.Bytes(), []byte(`"planMode":"grid"`)) {
		t.Fatalf("GET = %d %s, want 200 with planMode grid", getRec.Code, getRec.Body.String())
	}

	body, _ := json.Marshal(map[string]any{"planMode": "list"})
	putRec := httptest.NewRecorder()
	handler.SetPreferences(putRec, withUser(httptest.NewRequest(http.MethodPut, "/api/v1/preferences", bytes.NewReader(body)), userID))
	if putRec.Code != http.StatusOK || !bytes.Contains(putRec.Body.Bytes(), []byte(`"planMode":"list"`)) {
		t.Fatalf("PUT = %d %s, want 200 with planMode list", putRec.Code, putRec.Body.String())
	}

	again := httptest.NewRecorder()
	handler.Preferences(again, withUser(httptest.NewRequest(http.MethodGet, "/api/v1/preferences", nil), userID))
	if !bytes.Contains(again.Body.Bytes(), []byte(`"planMode":"list"`)) {
		t.Errorf("GET after PUT = %s, want planMode list", again.Body.String())
	}
}

func TestPreferencesHandler_UnknownModeIs400(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	body, _ := json.Marshal(map[string]any{"planMode": "table"})
	rec := httptest.NewRecorder()
	handler.SetPreferences(rec, withUser(httptest.NewRequest(http.MethodPut, "/api/v1/preferences", bytes.NewReader(body)), userID))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run (from `backend/`): `set -a && . ../.env && set +a && go test ./internal/plans/ -run 'Preference' 2>&1 | head -10`
Expected: build FAIL with `svc.GetPlanModePreference undefined`, `handler.Preferences undefined`.

- [ ] **Step 4: Write the migration and apply it**

`backend/migrations/000035_users_preferred_plan_mode.up.sql`:

```sql
ALTER TABLE users
  ADD COLUMN preferred_plan_mode text NOT NULL DEFAULT 'grid' CHECK (preferred_plan_mode IN ('grid', 'list'));
```

`backend/migrations/000035_users_preferred_plan_mode.down.sql`:

```sql
ALTER TABLE users DROP COLUMN preferred_plan_mode;
```

Run (from `backend/`): `set -a && . ../.env && set +a && migrate -database "$DATABASE_URL" -path migrations up`
Expected: `35/u users_preferred_plan_mode`.

- [ ] **Step 5: Implement the service**

In `backend/internal/plans/service.go`, change the insert in `GetOrCreateWeek` to read the preference:

```go
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date, mode)
		 VALUES ($1, $2, $3, (SELECT preferred_plan_mode FROM users WHERE id = $1))
		 ON CONFLICT (household_id, week_start_date) DO UPDATE SET household_id = EXCLUDED.household_id
		 RETURNING id, week_start_date, mode`,
```

and add:

```go
func (s *Service) GetPlanModePreference(ctx context.Context, userID uuid.UUID) (string, error) {
	var mode string
	err := s.pool.QueryRow(ctx, `SELECT preferred_plan_mode FROM users WHERE id = $1`, userID).Scan(&mode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	return mode, nil
}

func (s *Service) SetPlanModePreference(ctx context.Context, userID uuid.UUID, mode string) error {
	if mode != ModeGrid && mode != ModeList {
		return validationErrorf("planMode must be %q or %q", ModeGrid, ModeList)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE users SET preferred_plan_mode = $1 WHERE id = $2`, mode, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
```

- [ ] **Step 6: Implement the handler and routes**

In `backend/internal/plans/handler.go` add, before `writePlanError`:

```go
type preferencesResponse struct {
	PlanMode string `json:"planMode"`
}

type setPreferencesRequest struct {
	PlanMode string `json:"planMode"`
}

func (h *Handler) Preferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	mode, err := h.svc.GetPlanModePreference(r.Context(), userID)
	if err != nil {
		writePlanError(w, r, err)
		return
	}

	auth.WriteJSON(w, http.StatusOK, preferencesResponse{PlanMode: mode})
}

func (h *Handler) SetPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUserID(w, r)
	if !ok {
		return
	}

	var req setPreferencesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		auth.WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	if err := h.svc.SetPlanModePreference(r.Context(), userID, req.PlanMode); err != nil {
		writePlanError(w, r, err)
		return
	}

	auth.WriteJSON(w, http.StatusOK, preferencesResponse{PlanMode: req.PlanMode})
}
```

In `backend/internal/httpapi/router.go`, after the `PUT /api/v1/plans/{id}/mode` line add:

```go
	mux.Handle("GET /api/v1/preferences", requireAuth(http.HandlerFunc(plansHandler.Preferences)))
	mux.Handle("PUT /api/v1/preferences", requireAuth(http.HandlerFunc(plansHandler.SetPreferences)))
```

- [ ] **Step 7: Run the tests to verify they pass**

Run (from `backend/`): `set -a && . ../.env && set +a && go build ./... && go vet ./... && go test -p 1 ./internal/plans/ ./internal/httpapi/ 2>&1 | tail -10`
Expected: `ok` for each package.

- [ ] **Step 8: Update the docs**

`docs/api-contract.md`: add a `## Preferences` section after the Weekly Planner section (before `## Grocery List`):

```
## Preferences

| Method | Path | Request body | Response | Covers |
|---|---|---|---|---|
| GET | /preferences | — | `200` `{ planMode: "grid" \| "list" }` — the caller's preferred planning style | List planning mode |
| PUT | /preferences | `{ planMode: "grid" \| "list" }` | `200` `{ planMode }`; `400` for an unknown mode | List planning mode |

`planMode` decides the mode a week starts in when it is first created (`GET /plans?weekStart=`). It never changes a week that already exists.
```

`docs/db-schema.md`: in the `users` table section add the row `| preferred_plan_mode | text, not null, default 'grid' | 'grid' \| 'list'; the mode a week starts in when this person creates it |`.

`docs/decisions.md`: insert immediately before `## Grocery list`:

```
### The preferred planning style is per person and applies when a week is created

A week is created the first time anyone opens it, and it takes the mode from the person who opened it, read from their `preferred_plan_mode`. Changing the preference later never touches a week that exists, and a household member who opens a week the other member created gets that week's mode whatever they prefer. The preference is per person and not per household because people in one household can plan differently; the cost is that the first to open a new week decides it, which is cheap to fix because either member can change the mode while the week is empty.

Applies to: creating a week, and the planning style setting.
```

- [ ] **Step 9: Commit**

```bash
git add backend docs
git commit -m "feat(planner): a preferred planning style decides a new week's mode"
```

---

### Task 4: The frontend API client knows modes, preferences and list-week slots

**Files:**
- Modify: `frontend/src/lib/api.ts`, `frontend/src/lib/api.test.ts`, `frontend/src/pages/PlannerPage.test.tsx`, `frontend/src/components/MobilePlannerView.test.tsx`

**Interfaces:**
- Produces: `type PlanMode = 'grid' | 'list'`; `PlanSlot.dayOfWeek: number | null`, `PlanSlot.mealType: string | null`; `WeeklyPlan.mode: PlanMode`, `WeeklyPlan.modeLocked: boolean`; `AddSlotInput.dayOfWeek?: number`, `AddSlotInput.mealType?: string`; `setPlanMode(planId: string, mode: PlanMode, clear: boolean): Promise<WeeklyPlan>`; `interface Preferences { planMode: PlanMode }`; `getPreferences(): Promise<Preferences>`; `setPreferences(planMode: PlanMode): Promise<Preferences>`.

- [ ] **Step 1: Write the failing tests**

In `frontend/src/lib/api.test.ts` add `getPreferences`, `setPlanMode` and `setPreferences` to the import list from `'./api'` (keep it alphabetical), then add inside `describe('api client', ...)`, directly after the `addSlot` test:

```ts
  it('addSlot sends no day or meal for a list-week recipe', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(201, {
        id: 's1',
        dayOfWeek: null,
        mealType: null,
        slotOrder: 0,
        recipe: { id: 'r1', title: 'Chili' },
        servingsMultiplier: 1,
      }),
    )
    await addSlot('p1', { slotOrder: 0, recipeId: 'r1', servingsMultiplier: 1 })

    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({
      slotOrder: 0,
      recipeId: 'r1',
      servingsMultiplier: 1,
    })
  })

  it('setPlanMode PUTs the mode and the clear flag to /plans/:id/mode', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(200, { id: 'p1', weekStartDate: '2026-09-06', mode: 'list', modeLocked: false, slots: [] }),
    )
    const plan = await setPlanMode('p1', 'list', true)

    expect(fetchMock.mock.calls[0][0]).toContain('/plans/p1/mode')
    expect(fetchMock.mock.calls[0][1].method).toBe('PUT')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({ mode: 'list', clear: true })
    expect(plan.mode).toBe('list')
  })

  it('getPreferences GETs /preferences', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { planMode: 'list' }))
    const preferences = await getPreferences()

    expect(fetchMock.mock.calls[0][0]).toContain('/preferences')
    expect(preferences).toEqual({ planMode: 'list' })
  })

  it('setPreferences PUTs the plan mode to /preferences', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { planMode: 'grid' }))
    await setPreferences('grid')

    expect(fetchMock.mock.calls[0][1].method).toBe('PUT')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({ planMode: 'grid' })
  })
```

- [ ] **Step 2: Run the tests to verify they fail**

Run (from `frontend/`): `npx vitest run src/lib/api.test.ts 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -E "×|Tests "`
Expected: three failures (`setPlanMode`, `getPreferences`, `setPreferences` are not functions). The `addSlot` test passes already, because its change is type-only.

- [ ] **Step 3: Implement the client changes**

In `frontend/src/lib/api.ts` replace the `PlanSlot` and `WeeklyPlan` interfaces:

```ts
export type PlanMode = 'grid' | 'list'

export interface PlanSlot {
  id: string
  dayOfWeek: number | null
  mealType: string | null
  slotOrder: number
  recipe: { id: string; title: string }
  servingsMultiplier: number
  isLeftover?: boolean
}

export interface WeeklyPlan {
  id: string
  weekStartDate: string
  mode: PlanMode
  modeLocked: boolean
  slots: PlanSlot[]
}
```

Replace `AddSlotInput`:

```ts
export interface AddSlotInput {
  dayOfWeek?: number
  mealType?: string
  slotOrder: number
  recipeId: string
  servingsMultiplier: number
  isLeftover?: boolean
}
```

Add after `resetWeek`:

```ts
export function setPlanMode(planId: string, mode: PlanMode, clear: boolean) {
  return request<WeeklyPlan>(`/plans/${planId}/mode`, {
    method: 'PUT',
    body: JSON.stringify({ mode, clear }),
  })
}

export interface Preferences {
  planMode: PlanMode
}

export function getPreferences() {
  return request<Preferences>('/preferences')
}

export function setPreferences(planMode: PlanMode) {
  return request<Preferences>('/preferences', {
    method: 'PUT',
    body: JSON.stringify({ planMode }),
  })
}
```

- [ ] **Step 4: Run the type check to see the fixtures that need the new fields**

Run (from `frontend/`): `npx tsc -b 2>&1 | grep error | cut -c1-120`
Expected: only test files, all `Property 'mode' is missing` (and the follow-on argument errors in `PlannerPage.test.tsx`). Production code compiles, since nullable slot fields are only compared, never used as numbers.

- [ ] **Step 5: Add the new fields to the fixtures**

Run (from `frontend/`):

```bash
sed -i -E "s/weekStartDate: ('[^']+'),/weekStartDate: \1, mode: 'grid', modeLocked: false,/" src/pages/PlannerPage.test.tsx src/components/MobilePlannerView.test.tsx
npx tsc -b 2>&1 | grep error | cut -c1-160
```

Expected: no output. The helper `emptyPlan(weekStart)` in `PlannerPage.test.tsx` builds its object from a variable, so add `mode: 'grid', modeLocked: false,` to it by hand, and do the same for any other fixture `tsc` still reports, until there is no output.

- [ ] **Step 6: Run the whole frontend suite**

Run (from `frontend/`): `npx vitest run 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -E "×|FAIL|Test Files|Tests "`
Expected: `Test Files  42 passed`, all tests passed (the 387 existing plus the 4 new).

- [ ] **Step 7: Commit**

```bash
git add frontend
git commit -m "feat(planner): the API client knows week modes, preferences and list-week slots"
```

---

### Task 5: The list view

**Files:**
- Create: `frontend/src/components/PlannerListView.tsx`, `frontend/src/components/PlannerListView.module.css`, `frontend/src/components/PlannerListView.test.tsx`

**Interfaces:**
- Consumes: `WeeklyPlan`, `PlanSlot` (Task 4), `ServingsInput` (`{ slot, onUpdateServings, className }`), `Modal` (`{ isOpen, onClose, title, children }`), `RecipeSearchPicker` (`{ onPick(recipeId) }`).
- Produces: `PlannerListView` with props `{ plan: WeeklyPlan | null; onAdd(recipeId: string): void; onUpdateServings(slotId: string, multiplier: number): void; onRemove(slotId: string): void }`. Rows are ordered by `slotOrder`; the remove button's accessible name is `Remove <title>`; the add button's is `+ Add recipe`.

- [ ] **Step 1: Write the failing tests**

`frontend/src/components/PlannerListView.test.tsx`:

```tsx
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { PlannerListView } from './PlannerListView'
import { TestQueryProvider } from '../test/TestQueryProvider'
import * as api from '../lib/api'
import type { WeeklyPlan } from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return { ...actual, listRecipes: vi.fn() }
})

const mockedListRecipes = vi.mocked(api.listRecipes)

function listPlan(slots: Array<{ id: string; title: string; slotOrder: number; servings?: number }> = []): WeeklyPlan {
  return {
    id: 'p1',
    weekStartDate: '2026-09-06',
    mode: 'list',
    modeLocked: slots.length > 0,
    slots: slots.map((s) => ({
      id: s.id,
      dayOfWeek: null,
      mealType: null,
      slotOrder: s.slotOrder,
      recipe: { id: `r-${s.id}`, title: s.title },
      servingsMultiplier: s.servings ?? 1,
    })),
  }
}

function renderView(plan: WeeklyPlan | null, handlers: Partial<React.ComponentProps<typeof PlannerListView>> = {}) {
  const props = { onAdd: vi.fn(), onUpdateServings: vi.fn(), onRemove: vi.fn(), ...handlers }
  render(
    <TestQueryProvider>
      <PlannerListView plan={plan} {...props} />
    </TestQueryProvider>,
  )
  return props
}

describe('PlannerListView', () => {
  beforeEach(() => {
    mockedListRecipes.mockReset().mockResolvedValue([{ id: 'r1', title: 'Chili' } as api.Recipe])
  })

  it('shows an empty state when the week has no recipes', () => {
    renderView(listPlan())

    expect(screen.getByText('No recipes yet. Add the meals you plan to cook this week.')).toBeInTheDocument()
  })

  it('lists recipes in the order they were added, with no day labels', () => {
    renderView(
      listPlan([
        { id: 's2', title: 'Soup', slotOrder: 1 },
        { id: 's1', title: 'Chili', slotOrder: 0 },
      ]),
    )

    const rows = within(screen.getByRole('list')).getAllByRole('listitem')
    expect(rows.map((row) => row.textContent)).toEqual([expect.stringContaining('Chili'), expect.stringContaining('Soup')])
    expect(screen.queryByText(/monday|sunday|breakfast|dinner/i)).not.toBeInTheDocument()
  })

  it('removes a recipe by its slot id', async () => {
    const user = userEvent.setup()
    const { onRemove } = renderView(listPlan([{ id: 's1', title: 'Chili', slotOrder: 0 }]))

    await user.click(screen.getByLabelText('Remove Chili'))

    expect(onRemove).toHaveBeenCalledWith('s1')
  })

  it('commits a changed servings multiplier on blur', () => {
    const { onUpdateServings } = renderView(listPlan([{ id: 's1', title: 'Chili', slotOrder: 0 }]))

    const input = screen.getByLabelText('Servings multiplier for Chili')
    fireEvent.change(input, { target: { value: '2' } })
    fireEvent.blur(input)

    expect(onUpdateServings).toHaveBeenCalledWith('s1', 2)
  })

  it('opens a picker, and picking a recipe adds it and closes the picker', async () => {
    const user = userEvent.setup()
    const { onAdd } = renderView(listPlan())

    await user.click(screen.getByRole('button', { name: '+ Add recipe' }))
    await user.click(await screen.findByRole('button', { name: 'Chili' }))

    expect(onAdd).toHaveBeenCalledWith('r1')
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('disables adding until the week has loaded', () => {
    renderView(null)

    expect(screen.getByRole('button', { name: '+ Add recipe' })).toBeDisabled()
  })
})
```

- [ ] **Step 2: Run the tests to verify they fail**

Run (from `frontend/`): `npx vitest run src/components/PlannerListView.test.tsx 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -E "FAIL|Error|Tests "`
Expected: FAIL, `Failed to resolve import "./PlannerListView"`.

- [ ] **Step 3: Implement the component**

`frontend/src/components/PlannerListView.tsx`:

```tsx
import { useState } from 'react'
import type { WeeklyPlan } from '../lib/api'
import { Modal } from './Modal'
import { RecipeSearchPicker } from './RecipeSearchPicker'
import { ServingsInput } from './ServingsInput'
import styles from './PlannerListView.module.css'

interface Props {
  plan: WeeklyPlan | null
  onAdd: (recipeId: string) => void
  onUpdateServings: (slotId: string, multiplier: number) => void
  onRemove: (slotId: string) => void
}

export function PlannerListView({ plan, onAdd, onUpdateServings, onRemove }: Props) {
  const [picking, setPicking] = useState(false)
  const slots = plan ? [...plan.slots].sort((a, b) => a.slotOrder - b.slotOrder) : []

  function handlePick(recipeId: string) {
    setPicking(false)
    onAdd(recipeId)
  }

  return (
    <section className={styles.root} aria-label="Recipes for the week">
      {slots.length === 0 ? (
        <p className={styles.empty}>No recipes yet. Add the meals you plan to cook this week.</p>
      ) : (
        <ol className={styles.list}>
          {slots.map((slot) => (
            <li key={slot.id} className={styles.row}>
              <span className={styles.title}>{slot.recipe.title}</span>
              <label className={styles.servings}>
                &times;
                <ServingsInput slot={slot} onUpdateServings={onUpdateServings} className={styles.servingsInput} />
              </label>
              <button
                type="button"
                className={styles.remove}
                onClick={() => onRemove(slot.id)}
                aria-label={`Remove ${slot.recipe.title}`}
              >
                &times;
              </button>
            </li>
          ))}
        </ol>
      )}
      <button type="button" onClick={() => setPicking(true)} disabled={!plan}>
        + Add recipe
      </button>
      <Modal isOpen={picking} onClose={() => setPicking(false)} title="Add a recipe">
        <RecipeSearchPicker onPick={handlePick} />
      </Modal>
    </section>
  )
}
```

`frontend/src/components/PlannerListView.module.css`:

```css
.root {
  max-width: 36rem;
  margin: 0 auto;
}

.empty {
  color: var(--text-muted);
  margin: var(--space-3) 0;
}

.list {
  list-style: none;
  padding: 0;
  margin: 0 0 var(--space-3);
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: var(--space-2) var(--space-3);
}

.title {
  flex: 1;
  min-width: 0;
}

.servings {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  font-size: 0.875rem;
  color: var(--text-muted);
}

.servingsInput {
  width: 4.5rem;
}

.remove {
  min-width: 2.5rem;
  min-height: 2.5rem;
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run (from `frontend/`): `npx vitest run src/components/PlannerListView.test.tsx 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -E "×|FAIL|Tests " ; npx tsc -b 2>&1 | grep error`
Expected: `Tests  6 passed`, and no type errors.

- [ ] **Step 5: Commit**

```bash
git add frontend
git commit -m "feat(planner): a single-column list view for a list week"
```

---

### Task 6: Tabs, the locked-week switch, and the planner page

**Files:**
- Create: `frontend/src/components/PlannerModeTabs.tsx`, `frontend/src/components/PlannerModeTabs.module.css`, `frontend/src/components/PlannerModeTabs.test.tsx`
- Modify: `frontend/src/pages/PlannerPage.tsx`, `frontend/src/pages/PlannerPage.test.tsx`, `docs/decisions.md`, `docs/manual-test-checklist.md`

**Interfaces:**
- Consumes: `PlanMode`, `WeeklyPlan`, `setPlanMode`, `addSlot` (Task 4); `PlannerListView` (Task 5); `ConfirmDialog` (`{ isOpen, title, message, confirmLabel, onConfirm, onCancel }`).
- Produces: `PlannerModeTabs` with props `{ mode: PlanMode; locked: boolean; onChange(mode: PlanMode): void; onRequestClearAndSwitch(mode: PlanMode): void }`.

- [ ] **Step 1: Write the failing tab tests**

`frontend/src/components/PlannerModeTabs.test.tsx`:

```tsx
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { PlannerModeTabs } from './PlannerModeTabs'

function renderTabs(props: Partial<React.ComponentProps<typeof PlannerModeTabs>> = {}) {
  const handlers = { onChange: vi.fn(), onRequestClearAndSwitch: vi.fn() }
  render(<PlannerModeTabs mode="grid" locked={false} {...handlers} {...props} />)
  return handlers
}

describe('PlannerModeTabs', () => {
  it('marks the week’s mode as the selected tab', () => {
    renderTabs({ mode: 'list' })

    expect(screen.getByRole('tab', { name: 'List' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('tab', { name: 'Grid' })).toHaveAttribute('aria-selected', 'false')
  })

  it('changes mode straight away when the week is not locked', async () => {
    const user = userEvent.setup()
    const { onChange } = renderTabs({ mode: 'grid' })

    await user.click(screen.getByRole('tab', { name: 'List' }))

    expect(onChange).toHaveBeenCalledWith('list')
  })

  it('does nothing when the selected tab is clicked', async () => {
    const user = userEvent.setup()
    const { onChange } = renderTabs({ mode: 'grid' })

    await user.click(screen.getByRole('tab', { name: 'Grid' }))

    expect(onChange).not.toHaveBeenCalled()
  })

  it('disables the other tab and explains why when the week is locked', async () => {
    const user = userEvent.setup()
    const { onChange } = renderTabs({ mode: 'grid', locked: true })

    const other = screen.getByRole('tab', { name: 'List' })
    expect(other).toHaveAttribute('aria-disabled', 'true')
    expect(screen.getByText('This week already has recipes or a grocery list. Clear them to switch.')).toBeInTheDocument()
    await user.click(other)
    expect(onChange).not.toHaveBeenCalled()
  })

  it('offers to clear and switch to the other mode when the week is locked', async () => {
    const user = userEvent.setup()
    const { onRequestClearAndSwitch } = renderTabs({ mode: 'list', locked: true })

    await user.click(screen.getByRole('button', { name: 'Clear and switch to grid' }))

    expect(onRequestClearAndSwitch).toHaveBeenCalledWith('grid')
  })

  it('shows no lock message and no clear button when the week is not locked', () => {
    renderTabs({ locked: false })

    expect(screen.queryByText(/already has recipes/)).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Clear and switch/ })).not.toBeInTheDocument()
  })
})
```

- [ ] **Step 2: Run the tab tests to verify they fail**

Run (from `frontend/`): `npx vitest run src/components/PlannerModeTabs.test.tsx 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -E "FAIL|Error|Tests "`
Expected: FAIL, `Failed to resolve import "./PlannerModeTabs"`.

- [ ] **Step 3: Implement the tabs**

`frontend/src/components/PlannerModeTabs.tsx`:

```tsx
import type { PlanMode } from '../lib/api'
import styles from './PlannerModeTabs.module.css'

interface Props {
  mode: PlanMode
  locked: boolean
  onChange: (mode: PlanMode) => void
  onRequestClearAndSwitch: (mode: PlanMode) => void
}

const MODES: Array<{ mode: PlanMode; label: string }> = [
  { mode: 'grid', label: 'Grid' },
  { mode: 'list', label: 'List' },
]

export function PlannerModeTabs({ mode, locked, onChange, onRequestClearAndSwitch }: Props) {
  const other: PlanMode = mode === 'grid' ? 'list' : 'grid'

  function handleClick(target: PlanMode) {
    if (target === mode || locked) return
    onChange(target)
  }

  return (
    <div>
      <div role="tablist" aria-label="Planning style" className={styles.tabs}>
        {MODES.map(({ mode: tabMode, label }) => (
          <button
            key={tabMode}
            type="button"
            role="tab"
            id={`planner-tab-${tabMode}`}
            aria-selected={tabMode === mode}
            aria-controls="planner-panel"
            aria-disabled={locked && tabMode !== mode ? true : undefined}
            className={styles.tab}
            onClick={() => handleClick(tabMode)}
          >
            {label}
          </button>
        ))}
      </div>
      {locked && (
        <p className={styles.lockNote}>
          This week already has recipes or a grocery list. Clear them to switch.{' '}
          <button type="button" className="secondary" onClick={() => onRequestClearAndSwitch(other)}>
            Clear and switch to {other}
          </button>
        </p>
      )}
    </div>
  )
}
```

`frontend/src/components/PlannerModeTabs.module.css`:

```css
.tabs {
  display: flex;
  gap: var(--space-1);
  margin-bottom: var(--space-2);
}

.tab {
  min-height: 2.5rem;
  padding: 0 var(--space-4);
  background: var(--surface);
  color: var(--text);
  border: 1px solid var(--border);
}

.tab[aria-selected='true'] {
  background: var(--accent);
  color: var(--accent-contrast);
  border-color: var(--accent);
}

.tab[aria-disabled='true'] {
  opacity: 0.55;
  cursor: not-allowed;
}

.lockNote {
  font-size: 0.875rem;
  color: var(--text-muted);
  margin: 0 0 var(--space-3);
}
```

- [ ] **Step 4: Run the tab tests to verify they pass**

Run (from `frontend/`): `npx vitest run src/components/PlannerModeTabs.test.tsx 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -E "×|FAIL|Tests "`
Expected: `Tests  6 passed`.

- [ ] **Step 5: Write the failing planner page tests**

In `frontend/src/pages/PlannerPage.test.tsx`: add `setPlanMode: vi.fn(),` to the object returned by the `vi.mock('../lib/api', ...)` factory, add `const mockedSetPlanMode = vi.mocked(api.setPlanMode)` next to the other `mocked...` constants, and add `mockedSetPlanMode.mockReset()` inside the existing top-level `beforeEach` (add it next to the other `mockReset()` calls there). Then append inside the top-level `describe('PlannerPage', ...)`:

```tsx
  describe('planning style', () => {
    function planOf(overrides: Partial<WeeklyPlan> = {}): WeeklyPlan {
      return { id: 'p1', weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, slots: [], ...overrides }
    }

    function listSlot(id: string, title: string, slotOrder: number): api.PlanSlot {
      return {
        id,
        dayOfWeek: null,
        mealType: null,
        slotOrder,
        recipe: { id: `r-${id}`, title },
        servingsMultiplier: 1,
      }
    }

    it('shows the grid for a grid week, with the Grid tab selected', async () => {
      mockedGetWeekPlan.mockResolvedValue(planOf())
      renderPage()

      expect(await screen.findByRole('tab', { name: 'Grid', selected: true })).toBeInTheDocument()
      expect(screen.getByRole('table')).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: '+ Add recipe' })).not.toBeInTheDocument()
    })

    it('shows only the list for a list week, with no grid and no day labels', async () => {
      mockedGetWeekPlan.mockResolvedValue(
        planOf({ mode: 'list', modeLocked: true, slots: [listSlot('s1', 'Chili', 0)] }),
      )
      renderPage()

      expect(await screen.findByRole('tab', { name: 'List', selected: true })).toBeInTheDocument()
      expect(screen.getByText('Chili')).toBeInTheDocument()
      expect(screen.queryByRole('table')).not.toBeInTheDocument()
    })

    it('shows the list view on a phone-sized screen too', async () => {
      mockedUseMediaQuery.mockReturnValue(true)
      mockedGetWeekPlan.mockResolvedValue(planOf({ mode: 'list' }))
      renderPage()

      expect(await screen.findByRole('button', { name: '+ Add recipe' })).toBeInTheDocument()
    })

    it('switches an empty week to the list straight away', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(planOf())
      mockedSetPlanMode.mockResolvedValue(planOf({ mode: 'list' }))
      renderPage()

      await user.click(await screen.findByRole('tab', { name: 'List' }))

      expect(mockedSetPlanMode).toHaveBeenCalledWith('p1', 'list', false)
      expect(await screen.findByRole('tab', { name: 'List', selected: true })).toBeInTheDocument()
      expect(screen.queryByRole('table')).not.toBeInTheDocument()
    })

    it('locks the other tab for a week that already has recipes', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(
        planOf({
          modeLocked: true,
          slots: [{ id: 's1', dayOfWeek: 0, mealType: 'breakfast', slotOrder: 0, recipe: { id: 'r1', title: 'Oatmeal' }, servingsMultiplier: 1 }],
        }),
      )
      renderPage()

      const listTab = await screen.findByRole('tab', { name: 'List' })
      expect(listTab).toHaveAttribute('aria-disabled', 'true')
      await user.click(listTab)
      expect(mockedSetPlanMode).not.toHaveBeenCalled()
    })

    it('keeps the other tab locked for a week with a grocery list but no recipes', async () => {
      mockedGetWeekPlan.mockResolvedValue(planOf({ modeLocked: true, slots: [] }))
      renderPage()

      expect(await screen.findByRole('tab', { name: 'List' })).toHaveAttribute('aria-disabled', 'true')
    })

    it('clears and switches after a confirmation', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(planOf({ modeLocked: true }))
      mockedSetPlanMode.mockResolvedValue(planOf({ mode: 'list' }))
      renderPage()

      await user.click(await screen.findByRole('button', { name: 'Clear and switch to list' }))
      expect(screen.getByRole('dialog', { name: 'Switch to list planning?' })).toBeInTheDocument()
      expect(mockedSetPlanMode).not.toHaveBeenCalled()
      await user.click(dialogButton('Clear and switch'))

      expect(mockedSetPlanMode).toHaveBeenCalledWith('p1', 'list', true)
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    })

    it('does not switch when the confirmation is cancelled', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(planOf({ modeLocked: true }))
      renderPage()

      await user.click(await screen.findByRole('button', { name: 'Clear and switch to list' }))
      await user.click(dialogButton('Cancel'))

      expect(mockedSetPlanMode).not.toHaveBeenCalled()
    })

    it('shows a message and keeps the week when switching is refused', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(planOf())
      mockedSetPlanMode.mockRejectedValue(new api.ApiError(409, 'plan_not_empty', 'not empty'))
      renderPage()

      await user.click(await screen.findByRole('tab', { name: 'List' }))

      expect(await screen.findByText('Someone just added to this week, so it cannot be switched. Clear it to switch.')).toBeInTheDocument()
      expect(screen.getByRole('tab', { name: 'Grid', selected: true })).toBeInTheDocument()
    })

    it('adds a recipe to a list week with no day or meal, after the last one', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(
        planOf({
          mode: 'list',
          modeLocked: true,
          slots: [listSlot('s1', 'Chili', 0), listSlot('s3', 'Soup', 2)],
        }),
      )
      mockedListRecipes.mockResolvedValue([recipe({ id: 'r9', title: 'Tacos' })])
      mockedAddSlot.mockResolvedValue(listSlot('s4', 'Tacos', 3))
      renderPage()

      await user.click(await screen.findByRole('button', { name: '+ Add recipe' }))
      await user.click(await screen.findByRole('button', { name: 'Tacos' }))

      expect(mockedAddSlot).toHaveBeenCalledWith('p1', { slotOrder: 3, recipeId: 'r9', servingsMultiplier: 1 })
    })

    it('removes a recipe from a list week', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(
        planOf({ mode: 'list', modeLocked: true, slots: [listSlot('s1', 'Chili', 0)] }),
      )
      mockedRemoveSlot.mockResolvedValue(undefined)
      renderPage()

      await user.click(await screen.findByLabelText('Remove Chili'))

      expect(mockedRemoveSlot).toHaveBeenCalledWith('p1', 's1')
    })
  })
```

- [ ] **Step 6: Run the page tests to verify they fail**

Run (from `frontend/`): `npx vitest run src/pages/PlannerPage.test.tsx 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -E "×|Tests "`
Expected: the new `planning style` tests fail (no tabs rendered yet). The existing tests still pass.

- [ ] **Step 7: Implement the page changes**

In `frontend/src/pages/PlannerPage.tsx`:

Add imports:

```tsx
import { PlannerListView } from '../components/PlannerListView'
import { PlannerModeTabs } from '../components/PlannerModeTabs'
```

Add state next to the other `useState` calls inside `PlannerPage`:

```tsx
  const [switchTarget, setSwitchTarget] = useState<api.PlanMode | null>(null)
```

Add the mutations after `resetWeekMutation`:

```tsx
  const setModeMutation = useMutation({
    mutationFn: (vars: { mode: api.PlanMode; clear: boolean }) => {
      if (!plan) throw new Error('no plan loaded')
      return api.setPlanMode(plan.id, vars.mode, vars.clear)
    },
    onSuccess: (updated) => {
      setSwitchTarget(null)
      setError(null)
      queryClient.setQueryData(['weeklyPlan', weekStart], updated)
    },
    onError: (err) => {
      setSwitchTarget(null)
      queryClient.invalidateQueries({ queryKey: ['weeklyPlan', weekStart] })
      setError(
        err instanceof api.ApiError && err.status === 409
          ? 'Someone just added to this week, so it cannot be switched. Clear it to switch.'
          : 'Could not change how this week is planned.',
      )
    },
  })

  const addToListMutation = useMutation({
    mutationFn: (recipeId: string) => {
      if (!plan) throw new Error('no plan loaded')
      const slotOrder = plan.slots.reduce((highest, slot) => Math.max(highest, slot.slotOrder), -1) + 1
      return api.addSlot(plan.id, { slotOrder, recipeId, servingsMultiplier: 1 })
    },
    onSuccess: invalidatePlan,
    onError: () => setError('Could not add that recipe.'),
  })
```

Add before `const leftoverOptions = ...`:

```tsx
  const mode = plan?.mode ?? 'grid'

  function handleConfirmSwitch() {
    if (switchTarget) setModeMutation.mutate({ mode: switchTarget, clear: true })
  }
```

Replace the block that starts `{isMobile ? (` and ends with its closing `)}` (the whole mobile-or-desktop conditional) with:

```tsx
      <PlannerModeTabs
        mode={mode}
        locked={plan?.modeLocked ?? false}
        onChange={(next) => {
          if (plan) setModeMutation.mutate({ mode: next, clear: false })
        }}
        onRequestClearAndSwitch={setSwitchTarget}
      />

      <div id="planner-panel" role="tabpanel" aria-labelledby={`planner-tab-${mode}`}>
        {mode === 'list' ? (
          <PlannerListView
            plan={plan}
            onAdd={(recipeId) => addToListMutation.mutate(recipeId)}
            onUpdateServings={handleUpdateServings}
            onRemove={handleRemove}
          />
        ) : isMobile ? (
          <MobilePlannerView
            plan={plan}
            weekStart={weekStart}
            onAssign={handleAssign}
            onUpdateServings={handleUpdateServings}
            onRemove={handleRemove}
            onMove={handleMobileMove}
            leftoverOptions={leftoverOptions}
            onAssignLeftover={handleAssignLeftover}
          />
        ) : (
          <>
            {selectedRecipe && (
              <p className={styles.selectionBar}>
                Selected &ldquo;{selectedRecipe.title}&rdquo; &mdash; activate a slot&rsquo;s Add button to place it.{' '}
                <button type="button" className="secondary" onClick={() => setSelectedRecipe(null)}>
                  Cancel
                </button>
              </p>
            )}

            <div className={styles.layout}>
              <RecipePicker selectedRecipeId={selectedRecipe?.id ?? null} onSelect={setSelectedRecipe} />

              <div className={styles.tableWrap}>
                <table className={styles.table}>
                  <thead>
                    <tr>
                      <th></th>
                      {DAY_NAMES.map((name) => (
                        <th key={name}>{name}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {MEAL_TYPES.map((mealType) => (
                      <tr key={mealType}>
                        <th>{mealType}</th>
                        {DAY_NAMES.map((dayName, dayOfWeek) => (
                          <td key={dayOfWeek}>
                            <PlanSlotCell
                              slots={slotsFor(plan, dayOfWeek, mealType)}
                              selectedRecipe={selectedRecipe}
                              dayLabel={dayName}
                              mealTypeLabel={mealType}
                              onAssign={(recipeId) => handleAssign(dayOfWeek, mealType, recipeId)}
                              onUpdateServings={handleUpdateServings}
                              onRemove={handleRemove}
                              onMove={(slotId) => handleMove(slotId, dayOfWeek, mealType)}
                              leftoverOptions={leftoverOptions}
                              onAssignLeftover={(recipeId) => handleAssignLeftover(dayOfWeek, mealType, recipeId)}
                            />
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          </>
        )}
      </div>
```

Add a second dialog after the existing `ConfirmDialog`:

```tsx
      <ConfirmDialog
        isOpen={switchTarget !== null}
        title={`Switch to ${switchTarget ?? ''} planning?`}
        message="This removes every recipe from the week and deletes its grocery list. This cannot be undone."
        confirmLabel="Clear and switch"
        onConfirm={handleConfirmSwitch}
        onCancel={() => setSwitchTarget(null)}
      />
```

- [ ] **Step 8: Run the page tests and the whole suite**

Run (from `frontend/`): `npx vitest run 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -E "×|FAIL|Test Files|Tests " ; npx tsc -b 2>&1 | grep error ; npx oxlint 2>&1 | grep -E "PlannerPage|PlannerModeTabs|PlannerListView"`
Expected: all test files pass, no type errors, and no lint warnings naming the new or changed files.

- [ ] **Step 9: Update the docs**

`docs/decisions.md`: insert immediately before `## Grocery list`:

```
### The planner shows one view at a time, chosen by tabs that follow the week's mode

The Grid and List tabs show the week's mode, which is stored on the week, so the selected tab is whatever the week is and it stays selected across visits and devices. Only one view is rendered. In an empty week choosing the other tab changes the mode at once. In a locked week the other tab is disabled and a "Clear and switch" button explains and offers the way out through one confirmation, because switching removes the recipes and deletes the grocery list. If the server refuses because someone added something meanwhile, the page says so, reloads the week and leaves the mode alone.

A recipe added to a list week gets the slot order after the highest existing one, not the count of recipes, so removing a recipe from the middle and adding another never reuses an order. The list view is the same on a phone and on a desktop, because a single column needs no separate layout, and its picker is the same modal the planner already uses for adding a recipe.

Applies to: the planner page.
```

`docs/manual-test-checklist.md`: add before `## Cross-cutting`:

```
## Planner list mode
- [ ] An empty week shows Grid and List tabs; choosing List switches at once and the choice is still List after a reload
- [ ] In a list week, Add recipe opens a picker, picking a recipe adds a row, and there are no day or meal labels anywhere
- [ ] Stack more than 10 recipes in the list → no limit, no layout break on a phone-width window
- [ ] Change a servings multiplier and remove a recipe from the list
- [ ] Generate the grocery list from a list week → the items match the recipes, and Update from plan works after changing the list
- [ ] In a week that has recipes, the other tab is disabled with the explanation, and Clear and switch asks for confirmation before doing anything
- [ ] Cancelling the confirmation changes nothing; confirming empties the week, deletes its grocery list, and shows the other view
- [ ] After Reset plan (recipes gone, grocery list still there) the other tab is still locked until the list is cleared too
- [ ] Two devices in one household: switch an empty week on one, the other shows the new mode after a reload or on refocus
- [ ] Two devices: add a recipe on one while the other tries to switch → the second sees the "Someone just added" message and keeps the week
- [ ] The next week starts in the preferred style, and an existing week does not change when the preference changes
```

- [ ] **Step 10: Commit**

```bash
git add frontend docs
git commit -m "feat(planner): Grid and List tabs, locked-week switching, and the planner page wiring"
```

---

### Task 7: The planning style setting

**Files:**
- Modify: `frontend/src/pages/SettingsPage.tsx`, `frontend/src/pages/SettingsPage.module.css`, `frontend/src/pages/SettingsPage.test.tsx`

**Interfaces:**
- Consumes: `getPreferences`, `setPreferences`, `Preferences`, `PlanMode` (Task 4).
- Produces: a **Planning style** card on the settings page with a radio group named `Planning style`, options `Grid` and `List`, saving on selection.

- [ ] **Step 1: Write the failing tests**

In `frontend/src/pages/SettingsPage.test.tsx`: add `getPreferences: vi.fn(),` and `setPreferences: vi.fn(),` to the object returned by the `vi.mock('../lib/api', ...)` factory, add

```tsx
const mockedGetPreferences = vi.mocked(api.getPreferences)
const mockedSetPreferences = vi.mocked(api.setPreferences)
```

next to the other `mocked...` constants, and add these two lines at the end of the existing `beforeEach`, after the `mockedJudgeStatus` line:

```tsx
    mockedGetPreferences.mockReset().mockResolvedValue({ planMode: 'grid' })
    mockedSetPreferences.mockReset()
```

Then append inside `describe('SettingsPage', ...)`:

```tsx
  it('shows the saved planning style as the selected option', async () => {
    mockedGetPreferences.mockResolvedValue({ planMode: 'list' })
    renderPage()

    expect(await screen.findByRole('radio', { name: /List/, checked: true })).toBeInTheDocument()
    expect(screen.getByRole('radio', { name: /Grid/ })).not.toBeChecked()
  })

  it('saves a new planning style when it is chosen', async () => {
    const user = userEvent.setup()
    mockedSetPreferences.mockResolvedValue({ planMode: 'list' })
    renderPage()

    await user.click(await screen.findByRole('radio', { name: /List/ }))

    expect(mockedSetPreferences).toHaveBeenCalledWith('list')
    expect(await screen.findByRole('radio', { name: /List/, checked: true })).toBeInTheDocument()
  })

  it('keeps the previous choice and says so when saving fails', async () => {
    const user = userEvent.setup()
    mockedSetPreferences.mockRejectedValue(new ApiError(500, 'internal', 'boom'))
    renderPage()

    await user.click(await screen.findByRole('radio', { name: /List/ }))

    expect(await screen.findByText('Could not save your planning style.')).toBeInTheDocument()
    expect(screen.getByRole('radio', { name: /Grid/ })).toBeChecked()
  })
```

- [ ] **Step 2: Run the tests to verify they fail**

Run (from `frontend/`): `npx vitest run src/pages/SettingsPage.test.tsx 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -E "×|Tests "`
Expected: the three new tests fail (no radios found). Existing tests still pass.

- [ ] **Step 3: Implement the setting**

In `frontend/src/pages/SettingsPage.tsx`, add state and the query and mutation next to the others inside `SettingsPage`:

```tsx
  const [styleError, setStyleError] = useState<string | null>(null)
  const { data: preferences } = useQuery({ queryKey: ['preferences'], queryFn: api.getPreferences })

  const setStyleMutation = useMutation({
    mutationFn: (planMode: api.PlanMode) => api.setPreferences(planMode),
    onSuccess: (saved) => {
      setStyleError(null)
      queryClient.setQueryData(['preferences'], saved)
    },
    onError: () => setStyleError('Could not save your planning style.'),
  })
```

Add this card in the JSX directly after the Account card (`</section>` that closes `<h2>Account</h2>`):

```tsx
      <section className={styles.card}>
        <h2>Planning style</h2>
        <p className={styles.hint}>How a new week starts. A week with no recipes yet can still be switched.</p>
        <div role="radiogroup" aria-label="Planning style" className={styles.styleChoices}>
          <label>
            <input
              type="radio"
              name="planMode"
              value="grid"
              checked={preferences?.planMode === 'grid'}
              onChange={() => setStyleMutation.mutate('grid')}
            />{' '}
            Grid: plan each meal on each day
          </label>
          <label>
            <input
              type="radio"
              name="planMode"
              value="list"
              checked={preferences?.planMode === 'list'}
              onChange={() => setStyleMutation.mutate('list')}
            />{' '}
            List: pick the meals for the week, no days
          </label>
        </div>
        {styleError && <p className="error-text">{styleError}</p>}
      </section>
```

Append to `frontend/src/pages/SettingsPage.module.css`:

```css
.hint {
  font-size: 0.875rem;
  color: var(--text-muted);
}

.styleChoices {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run (from `frontend/`): `npx vitest run 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -E "×|FAIL|Test Files|Tests " ; npx tsc -b 2>&1 | grep error ; npx oxlint 2>&1 | grep -E "SettingsPage"`
Expected: all test files pass, no type errors, no lint warnings naming `SettingsPage`.

- [ ] **Step 5: Commit**

```bash
git add frontend
git commit -m "feat(settings): a planning style setting for how new weeks start"
```

---

### Task 8: Verify the whole change in a browser

**Files:**
- Modify: none (only commits if a fix is needed)

**Interfaces:**
- Consumes: everything above.

- [ ] **Step 1: Run every automated check**

Run (from `backend/`): `set -a && . ../.env && set +a && go build ./... && go vet ./... && go test -p 1 ./... 2>&1 | tail -15`
Expected: every package `ok`.

Run (from `frontend/`): `npx vitest run 2>&1 | sed -E 's/\x1b\[[0-9;]*m//g' | grep -E "×|FAIL|Test Files|Tests " ; npx tsc -b && echo "tsc clean" ; npx oxlint 2>&1 | tail -3`
Expected: all tests pass, `tsc clean`, and no oxlint warnings beyond the four that were already there before this work (`useMediaQuery.ts`, `ServingsInput.tsx`, `AuthContext.tsx`, `useBootOvenVisible.ts`).

- [ ] **Step 2: Start the app against the dev database**

From `backend/` (with `JUDGE_ENABLED=false` so no model calls are made): `set -a && . ../.env && set +a && JUDGE_ENABLED=false go run ./cmd/server` in one terminal, and from `frontend/`: `npm run dev` in another (port 5173, which the backend's CORS expects).

- [ ] **Step 3: Walk the manual checklist as `demo1@tablewise.com`**

Open `http://localhost:5173`, log in, and work through every item under **Planner list mode** in `docs/manual-test-checklist.md`, on a desktop-width window and on a window narrower than 768px. Use a fresh week (Next week →) so the seeded week of 2026-09-27 stays as test data. For the two-device items, use a second browser profile logged in as a partner invited into the same household.
Expected: every box ticked. Record any failure as a new failing test in the owning task's test file first, then fix it.

- [ ] **Step 4: Commit any fixes, then stop the servers**

```bash
git add -A
git commit -m "fix(planner): <what the manual pass found>"
```

Only if a fix was needed. Then stop both servers.
