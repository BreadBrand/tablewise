# Leftovers Plan-Slot + Sandwich Starter Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a weekly-plan slot be marked as "leftovers" of a recipe already planned elsewhere the same week (contributing zero grocery-list ingredients), and add a generic sandwich recipe to the starter set.

**Architecture:** One new boolean column (`plan_slots.is_leftover`) threaded through the existing `plans` service/handler and the `grocery` generator's ingredient query; a new small frontend picker component reused by both the desktop (`PlanSlotCell`) and mobile (`MobilePlannerView`) planner surfaces; a plain seed-data addition for the sandwich recipe.

**Tech Stack:** Go 1.x, pgx/v5, Postgres (golang-migrate migrations), React + TypeScript + Vite, Vitest + Testing Library.

**Spec:** `docs/superpowers/specs/2026-09-10-leftovers-and-sandwich-design.md`

## Global Constraints

- `plan_slots.recipe_id` stays `NOT NULL` — a leftovers slot copies whichever recipe was picked as its source into its own `recipe_id`. No new self-referencing FK column.
- A leftovers slot must never contribute ingredients to a generated grocery list, regardless of its `servings_multiplier`.
- The leftovers-source picker only offers recipes already assigned to a **non-leftover** slot somewhere in the current week — never leftovers-of-leftovers, never the full recipe library.
- Leftovers slots are created only through the new, explicit "Leftovers" action — the existing drag-and-drop and keyboard-select-then-Add paths keep creating ordinary slots.
- Frontend `PlanSlot.isLeftover` and `AddSlotInput.isLeftover` are `optional` TypeScript fields (not required) specifically so the many existing test fixtures across `PlannerPage.test.tsx`, `MobilePlannerView.test.tsx`, and `PlanSlotCell.test.tsx` do not need to be touched — `undefined` behaves as `false` everywhere it's checked.
- `handleAssign`'s existing `api.addSlot` call must NOT gain an `isLeftover` key — several existing tests assert its call arguments with exact-match `toHaveBeenCalledWith`, and adding a key there would break them. Only the new `handleAssignLeftover` sends `isLeftover: true`.

---

### Task 1: Migration — add `plan_slots.is_leftover`

**Files:**
- Create: `backend/migrations/000020_add_plan_slot_is_leftover.up.sql`
- Create: `backend/migrations/000020_add_plan_slot_is_leftover.down.sql`

**Interfaces:**
- Produces: a `plan_slots.is_leftover boolean NOT NULL DEFAULT false` column that every later backend task reads/writes.

- [ ] **Step 1: Write the up migration**

`backend/migrations/000020_add_plan_slot_is_leftover.up.sql`:
```sql
ALTER TABLE plan_slots ADD COLUMN is_leftover boolean NOT NULL DEFAULT false;
```

- [ ] **Step 2: Write the down migration**

`backend/migrations/000020_add_plan_slot_is_leftover.down.sql`:
```sql
ALTER TABLE plan_slots DROP COLUMN is_leftover;
```

- [ ] **Step 3: Apply it and verify**

Run (from `backend/`, with `DATABASE_URL` set or a repo-root `.env` present):
```bash
set -a && source ../.env && set +a
migrate -database "$DATABASE_URL" -path migrations up
psql "$DATABASE_URL" -c "\d plan_slots"
```
Expected: `migrate` reports the new version applied with no error, and `\d plan_slots` lists `is_leftover | boolean | not null default false`.

- [ ] **Step 4: Verify the down migration too, then re-apply**

```bash
migrate -database "$DATABASE_URL" -path migrations down 1
psql "$DATABASE_URL" -c "\d plan_slots"   # is_leftover should be gone
migrate -database "$DATABASE_URL" -path migrations up
psql "$DATABASE_URL" -c "\d plan_slots"   # is_leftover should be back
```

- [ ] **Step 5: Commit**

```bash
git add backend/migrations/000020_add_plan_slot_is_leftover.up.sql backend/migrations/000020_add_plan_slot_is_leftover.down.sql
git commit -m "Add plan_slots.is_leftover column"
```

---

### Task 2: `plans` service — `IsLeftover` on the domain types

**Files:**
- Modify: `backend/internal/plans/service.go`
- Test: `backend/internal/plans/service_test.go`

**Interfaces:**
- Consumes: the `is_leftover` column from Task 1.
- Produces: `PlanSlot.IsLeftover bool`, `AddSlotInput.IsLeftover bool` — read by Task 3 (handler) and by `internal/grocery` (Task 4 reads the column directly via SQL, not this struct, but the naming must stay consistent).

- [ ] **Step 1: Write the failing tests**

Add to `backend/internal/plans/service_test.go` (near the other `AddSlot` tests):
```go
func TestAddSlot_IsLeftoverPersistsAndDefaultsFalse(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	normal, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 1, MealType: "dinner", SlotOrder: 0, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot (normal) returned error: %v", err)
	}
	if normal.IsLeftover {
		t.Error("a slot created without IsLeftover set should default to false")
	}

	leftover, err := svc.AddSlot(context.Background(), userID, plan.ID, AddSlotInput{
		DayOfWeek: 3, MealType: "dinner", SlotOrder: 0, RecipeID: recipeID, ServingsMultiplier: 1, IsLeftover: true,
	})
	if err != nil {
		t.Fatalf("AddSlot (leftover) returned error: %v", err)
	}
	if !leftover.IsLeftover {
		t.Error("IsLeftover: true should persist as true")
	}

	reloaded, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek (reload) returned error: %v", err)
	}
	var foundLeftover bool
	for _, s := range reloaded.Slots {
		if s.ID == leftover.ID {
			foundLeftover = s.IsLeftover
		}
	}
	if !foundLeftover {
		t.Error("reloaded plan should still show the leftover slot as IsLeftover=true")
	}
}
```

- [ ] **Step 2: Run it to confirm it fails to compile (the field doesn't exist yet)**

```bash
cd backend && go test ./internal/plans/... -run TestAddSlot_IsLeftoverPersistsAndDefaultsFalse -v
```
Expected: build failure, `unknown field IsLeftover in struct literal of type AddSlotInput` (or similar).

- [ ] **Step 3: Add the field to the domain types**

In `backend/internal/plans/service.go`, modify the `PlanSlot` and `AddSlotInput` structs:
```go
type PlanSlot struct {
	ID                 uuid.UUID
	DayOfWeek          int
	MealType           string
	SlotOrder          int
	Recipe             SlotRecipe
	ServingsMultiplier float64
	IsLeftover         bool
}
```
```go
type AddSlotInput struct {
	DayOfWeek          int
	MealType           string
	SlotOrder          int
	RecipeID           uuid.UUID
	ServingsMultiplier float64
	IsLeftover         bool
}
```

- [ ] **Step 4: Thread it through `AddSlot`**

In `AddSlot` (same file), change the slot construction and the INSERT:
```go
	slot := PlanSlot{
		DayOfWeek:          input.DayOfWeek,
		MealType:           input.MealType,
		SlotOrder:          input.SlotOrder,
		ServingsMultiplier: input.ServingsMultiplier,
		Recipe:             SlotRecipe{ID: input.RecipeID, Title: recipeTitle},
		IsLeftover:         input.IsLeftover,
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id`,
		planID, input.DayOfWeek, input.MealType, input.SlotOrder, input.RecipeID, input.ServingsMultiplier, input.IsLeftover,
	).Scan(&slot.ID)
```

- [ ] **Step 5: Thread it through `UpdateSlotServings`**

In `UpdateSlotServings`, add `is_leftover` to the `RETURNING` clause and the `Scan`:
```go
	var slot PlanSlot
	var recipeID uuid.UUID
	err = tx.QueryRow(ctx,
		`UPDATE plan_slots SET servings_multiplier = $1
		 WHERE id = $2 AND weekly_plan_id = $3
		 RETURNING id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier, is_leftover`,
		multiplier, slotID, planID,
	).Scan(&slot.ID, &slot.DayOfWeek, &slot.MealType, &slot.SlotOrder, &recipeID, &slot.ServingsMultiplier, &slot.IsLeftover)
```

- [ ] **Step 6: Thread it through `loadSlots`**

In `loadSlots`, add `ps.is_leftover` to the `SELECT` and the `Scan`:
```go
func (s *Service) loadSlots(ctx context.Context, planID uuid.UUID) ([]PlanSlot, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT ps.id, ps.day_of_week, ps.meal_type, ps.slot_order, ps.servings_multiplier, ps.is_leftover,
		        r.id, r.title
		 FROM plan_slots ps
		 JOIN recipes r ON r.id = ps.recipe_id
		 WHERE ps.weekly_plan_id = $1
		 ORDER BY ps.day_of_week, ps.meal_type, ps.slot_order`,
		planID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	slots := []PlanSlot{}
	for rows.Next() {
		var s PlanSlot
		if err := rows.Scan(&s.ID, &s.DayOfWeek, &s.MealType, &s.SlotOrder, &s.ServingsMultiplier, &s.IsLeftover, &s.Recipe.ID, &s.Recipe.Title); err != nil {
			return nil, err
		}
		slots = append(slots, s)
	}
	return slots, rows.Err()
}
```

- [ ] **Step 7: Run the test to confirm it passes**

```bash
go test ./internal/plans/... -run TestAddSlot_IsLeftoverPersistsAndDefaultsFalse -v
```
Expected: `PASS`.

- [ ] **Step 8: Run the whole `plans` package to make sure nothing else broke**

```bash
go test ./internal/plans/... -v
```
Expected: all tests `PASS`.

- [ ] **Step 9: Commit**

```bash
git add backend/internal/plans/service.go backend/internal/plans/service_test.go
git commit -m "Thread IsLeftover through the plans service layer"
```

---

### Task 3: `plans` handler — request/response wiring

**Files:**
- Modify: `backend/internal/plans/handler.go`
- Test: `backend/internal/plans/handler_test.go`

**Interfaces:**
- Consumes: `PlanSlot.IsLeftover`, `AddSlotInput.IsLeftover` from Task 2.
- Produces: `POST /plans/:id/slots` accepts `"isLeftover": boolean` in its body; every slot JSON response (`slotResponse`) includes `"isLeftover": boolean`. This is what the frontend (`api.ts`, Task 5) reads and writes.

- [ ] **Step 1: Write the failing test**

Add to `backend/internal/plans/handler_test.go` (near `TestAddSlotHandler_ValidBodyReturns201`):
```go
func TestAddSlotHandler_IsLeftoverRoundTrips(t *testing.T) {
	handler, svc, userID := newTestHandler(t)
	pool := testPool(t)
	plan, err := svc.GetOrCreateWeek(context.Background(), userID, mustDate(t, "2026-09-06"))
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}
	recipeID := createTestRecipe(t, pool, &userID, "manual", "Chili")

	body, _ := json.Marshal(map[string]interface{}{
		"dayOfWeek": 1, "mealType": "dinner", "slotOrder": 0,
		"recipeId": recipeID.String(), "servingsMultiplier": 1, "isLeftover": true,
	})
	req := withPathValues(
		withUser(httptest.NewRequest(http.MethodPost, "/api/v1/plans/x/slots", bytes.NewReader(body)), userID),
		map[string]string{"id": plan.ID.String()},
	)
	rec := httptest.NewRecorder()
	handler.AddSlot(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	var resp slotResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !resp.IsLeftover {
		t.Error("response IsLeftover = false, want true")
	}
}
```

- [ ] **Step 2: Run it to confirm it fails to compile**

```bash
go test ./internal/plans/... -run TestAddSlotHandler_IsLeftoverRoundTrips -v
```
Expected: build failure, `unknown field IsLeftover in struct literal of type slotResponse` (or similar).

- [ ] **Step 3: Add the field to `slotResponse` and `toSlotResponse`**

In `backend/internal/plans/handler.go`:
```go
type slotResponse struct {
	ID                 string             `json:"id"`
	DayOfWeek          int                `json:"dayOfWeek"`
	MealType           string             `json:"mealType"`
	SlotOrder          int                `json:"slotOrder"`
	Recipe             slotRecipeResponse `json:"recipe"`
	ServingsMultiplier float64            `json:"servingsMultiplier"`
	IsLeftover         bool               `json:"isLeftover"`
}

func toSlotResponse(s PlanSlot) slotResponse {
	return slotResponse{
		ID:                 s.ID.String(),
		DayOfWeek:          s.DayOfWeek,
		MealType:           s.MealType,
		SlotOrder:          s.SlotOrder,
		Recipe:             slotRecipeResponse{ID: s.Recipe.ID.String(), Title: s.Recipe.Title},
		ServingsMultiplier: s.ServingsMultiplier,
		IsLeftover:         s.IsLeftover,
	}
}
```

- [ ] **Step 4: Accept it on the request and pass it through**

```go
type addSlotRequest struct {
	DayOfWeek          int     `json:"dayOfWeek"`
	MealType           string  `json:"mealType"`
	SlotOrder          int     `json:"slotOrder"`
	RecipeID           string  `json:"recipeId"`
	ServingsMultiplier float64 `json:"servingsMultiplier"`
	IsLeftover         bool    `json:"isLeftover"`
}
```
In `AddSlot`, add `IsLeftover: req.IsLeftover` to the `AddSlotInput` literal:
```go
	slot, err := h.svc.AddSlot(r.Context(), userID, planID, AddSlotInput{
		DayOfWeek:          req.DayOfWeek,
		MealType:           req.MealType,
		SlotOrder:          req.SlotOrder,
		RecipeID:           recipeID,
		ServingsMultiplier: multiplier,
		IsLeftover:         req.IsLeftover,
	})
```

- [ ] **Step 5: Run the test to confirm it passes**

```bash
go test ./internal/plans/... -run TestAddSlotHandler_IsLeftoverRoundTrips -v
```
Expected: `PASS`.

- [ ] **Step 6: Run the whole `plans` package**

```bash
go test ./internal/plans/... -v
```
Expected: all tests `PASS`.

- [ ] **Step 7: Commit**

```bash
git add backend/internal/plans/handler.go backend/internal/plans/handler_test.go
git commit -m "Accept and return isLeftover on the plan-slots API"
```

---

### Task 4: `grocery` generation — exclude leftovers from the shopping list

**Files:**
- Modify: `backend/internal/grocery/generate.go`
- Test: `backend/internal/grocery/generate_test.go`

**Interfaces:**
- Consumes: `plan_slots.is_leftover` (Task 1).
- Produces: `Generate` never includes a leftovers slot's ingredients in the returned `List`, regardless of its recipe's `recipe_ingredients` or `servings_multiplier`.

- [ ] **Step 1: Write the failing test**

Add to `backend/internal/grocery/generate_test.go`:
```go
func TestGenerate_LeftoverSlotContributesNoIngredients(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	ingredientID := createTestIngredient(t, pool, "flour-"+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, ingredientID, cupID, 2)
	slotID := addPlanSlot(t, pool, planID, recipe, 0, "dinner", 1)
	if _, err := pool.Exec(context.Background(), `UPDATE plan_slots SET is_leftover = true WHERE id = $1`, slotID); err != nil {
		t.Fatalf("marking slot as leftover: %v", err)
	}

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}

	if len(list.Items) != 0 {
		t.Errorf("Items = %+v, want 0 -- a leftovers slot must not contribute ingredients", list.Items)
	}
}
```

- [ ] **Step 2: Run it to confirm it currently fails**

```bash
cd backend && go test ./internal/grocery/... -run TestGenerate_LeftoverSlotContributesNoIngredients -v
```
Expected: `FAIL`, `Items = [...] , want 0` (the flour line is currently included).

- [ ] **Step 3: Exclude leftover slots from the aggregation query**

In `backend/internal/grocery/generate.go`, modify `fetchRawLines`'s `WHERE` clause:
```go
func fetchRawLines(ctx context.Context, q queryer, planID uuid.UUID) ([]rawLine, error) {
	rows, err := q.Query(ctx,
		`SELECT ri.ingredient_id, i.name, ri.quantity, ps.servings_multiplier,
		        ri.unit_id, u.name, u.unit_type, u.conversion_to_base,
		        idens.grams_per_milliliter,
		        pu.id, pu.name, pu.unit_type, pu.conversion_to_base
		 FROM plan_slots ps
		 JOIN recipe_ingredients ri ON ri.recipe_id = ps.recipe_id
		 JOIN ingredients i ON i.id = ri.ingredient_id
		 JOIN units u ON u.id = ri.unit_id
		 LEFT JOIN ingredient_densities idens ON idens.ingredient_id = ri.ingredient_id
		 LEFT JOIN units pu ON pu.id = idens.preferred_unit_id
		 WHERE ps.weekly_plan_id = $1 AND ps.is_leftover = false`,
		planID,
	)
```
(Only the `WHERE` line changes; the rest of the function is unchanged.)

- [ ] **Step 4: Run the test to confirm it passes**

```bash
go test ./internal/grocery/... -run TestGenerate_LeftoverSlotContributesNoIngredients -v
```
Expected: `PASS`.

- [ ] **Step 5: Run the whole `grocery` package to make sure normal aggregation still works**

```bash
go test ./internal/grocery/... -v
```
Expected: all tests `PASS` (in particular, every other `TestGenerate_*` and `TestRegenerate_*` test, which never sets `is_leftover`, is unaffected since the default is `false`).

- [ ] **Step 6: Commit**

```bash
git add backend/internal/grocery/generate.go backend/internal/grocery/generate_test.go
git commit -m "Exclude leftovers slots from grocery-list generation"
```

---

### Task 5: Frontend API types — `isLeftover` on `PlanSlot`/`AddSlotInput`

**Files:**
- Modify: `frontend/src/lib/api.ts`

**Interfaces:**
- Consumes: the `isLeftover` JSON field from Task 3.
- Produces: `PlanSlot.isLeftover?: boolean` and `AddSlotInput.isLeftover?: boolean`, read/written by every frontend task below.

- [ ] **Step 1: Add the optional field to both interfaces**

In `frontend/src/lib/api.ts`, modify:
```ts
export interface PlanSlot {
  id: string
  dayOfWeek: number
  mealType: string
  slotOrder: number
  recipe: { id: string; title: string }
  servingsMultiplier: number
  isLeftover?: boolean
}
```
```ts
export interface AddSlotInput {
  dayOfWeek: number
  mealType: string
  slotOrder: number
  recipeId: string
  servingsMultiplier: number
  isLeftover?: boolean
}
```
`addSlot` itself needs no change — it already forwards `input` as the request body verbatim.

- [ ] **Step 2: Verify the whole frontend still type-checks and the existing suite still passes**

```bash
cd frontend
npx tsc -b --noEmit
npx vitest run
```
Expected: no type errors; all existing tests still `PASS` (both fields are optional, so no existing literal needs updating).

- [ ] **Step 3: Commit**

```bash
git add frontend/src/lib/api.ts
git commit -m "Add optional isLeftover to the PlanSlot/AddSlotInput API types"
```

---

### Task 6: `LeftoversPicker` component

**Files:**
- Create: `frontend/src/components/LeftoversPicker.tsx`
- Create: `frontend/src/components/LeftoversPicker.module.css`
- Test: `frontend/src/components/LeftoversPicker.test.tsx`

**Interfaces:**
- Consumes: `SelectedRecipe` (`{ id: string; title: string }`) exported from `./RecipePicker`.
- Produces: `LeftoversPicker({ options: SelectedRecipe[], onPick: (recipeId: string) => void })` — a plain tap-to-pick list, no search, no API call. Consumed by Task 7 (desktop) and Task 8 (mobile).

- [ ] **Step 1: Write the failing test**

`frontend/src/components/LeftoversPicker.test.tsx`:
```tsx
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { LeftoversPicker } from './LeftoversPicker'

describe('LeftoversPicker', () => {
  it('renders each option and calls onPick with its id when tapped', async () => {
    const onPick = vi.fn()
    const user = userEvent.setup()
    render(
      <LeftoversPicker
        options={[
          { id: 'r1', title: 'Chili' },
          { id: 'r2', title: 'Lasagna' },
        ]}
        onPick={onPick}
      />,
    )

    expect(screen.getByText('Chili')).toBeInTheDocument()
    expect(screen.getByText('Lasagna')).toBeInTheDocument()

    await user.click(screen.getByText('Chili'))
    expect(onPick).toHaveBeenCalledWith('r1')
  })

  it('shows an empty message when there are no options', () => {
    render(<LeftoversPicker options={[]} onPick={vi.fn()} />)

    expect(screen.getByText('Nothing planned yet this week.')).toBeInTheDocument()
  })
})
```

- [ ] **Step 2: Run it to confirm it fails**

```bash
cd frontend && npx vitest run src/components/LeftoversPicker.test.tsx
```
Expected: `FAIL` — the module doesn't exist yet.

- [ ] **Step 3: Write the component**

`frontend/src/components/LeftoversPicker.tsx`:
```tsx
import type { SelectedRecipe } from './RecipePicker'
import styles from './LeftoversPicker.module.css'

interface Props {
  options: SelectedRecipe[]
  onPick: (recipeId: string) => void
}

// A plain tap-to-pick list of recipes already planned elsewhere this week
// -- no search, since the list is short by nature (it's this week's meals,
// not the whole library). Reused by both PlanSlotCell (desktop, rendered
// inline) and MobilePlannerView (mobile, rendered inside a BottomSheet) so
// "assign a leftovers slot" looks and behaves the same on both surfaces.
export function LeftoversPicker({ options, onPick }: Props) {
  if (options.length === 0) {
    return <p className={styles.empty}>Nothing planned yet this week.</p>
  }

  return (
    <div className={styles.list}>
      {options.map((option) => (
        <button key={option.id} type="button" className={styles.item} onClick={() => onPick(option.id)}>
          {option.title}
        </button>
      ))}
    </div>
  )
}
```

- [ ] **Step 4: Write the stylesheet**

`frontend/src/components/LeftoversPicker.module.css`:
```css
.list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.item {
  width: 100%;
  text-align: left;
  background: var(--color-oat-light);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: 0.7rem 0.9rem;
  font-weight: 600;
  color: var(--text);
  box-shadow: none;
}

.item:hover {
  border-color: var(--accent);
  box-shadow: none;
  background: var(--color-oat-light);
  transform: none;
}

.empty {
  color: var(--text-muted);
  font-size: 0.85rem;
}
```

- [ ] **Step 5: Run the test to confirm it passes**

```bash
npx vitest run src/components/LeftoversPicker.test.tsx
```
Expected: `PASS`.

- [ ] **Step 6: Commit**

```bash
git add frontend/src/components/LeftoversPicker.tsx frontend/src/components/LeftoversPicker.module.css frontend/src/components/LeftoversPicker.test.tsx
git commit -m "Add LeftoversPicker component"
```

---

### Task 7: `PlanSlotCell` — leftovers action (desktop)

**Files:**
- Modify: `frontend/src/components/PlanSlotCell.tsx`
- Modify: `frontend/src/components/PlanSlotCell.module.css`
- Test: `frontend/src/components/PlanSlotCell.test.tsx`

**Interfaces:**
- Consumes: `LeftoversPicker` (Task 6), `PlanSlot.isLeftover` (Task 5).
- Produces: two new optional props, `leftoverOptions?: SelectedRecipe[]` (default `[]`) and `onAssignLeftover?: (recipeId: string) => void` (default no-op) — read by Task 9 (`PlannerPage`).

- [ ] **Step 1: Write the failing tests**

Add to `frontend/src/components/PlanSlotCell.test.tsx` (the `slot()` helper and existing imports stay as-is):
```tsx
  it('has a disabled Leftovers button when no options are available', () => {
    render(<PlanSlotCell slots={[]} onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={vi.fn()} />)

    expect(screen.getByRole('button', { name: /leftovers/i })).toBeDisabled()
  })

  it('opens the leftovers picker and assigns the picked recipe', async () => {
    const onAssignLeftover = vi.fn()
    const user = userEvent.setup()
    render(
      <PlanSlotCell
        slots={[]}
        onAssign={vi.fn()}
        onUpdateServings={vi.fn()}
        onRemove={vi.fn()}
        leftoverOptions={[{ id: 'r1', title: 'Chili' }]}
        onAssignLeftover={onAssignLeftover}
      />,
    )

    const leftoverButton = screen.getByRole('button', { name: /leftovers/i })
    expect(leftoverButton).toBeEnabled()
    await user.click(leftoverButton)
    await user.click(screen.getByRole('button', { name: 'Chili' }))

    expect(onAssignLeftover).toHaveBeenCalledWith('r1')
    expect(screen.queryByRole('button', { name: 'Chili' })).not.toBeInTheDocument()
  })

  it('renders a Leftovers badge and omits the servings input for a leftover slot', () => {
    render(
      <PlanSlotCell
        slots={[slot({ isLeftover: true })]}
        onAssign={vi.fn()}
        onUpdateServings={vi.fn()}
        onRemove={vi.fn()}
      />,
    )

    expect(screen.getByText('Leftovers')).toBeInTheDocument()
    expect(screen.queryByLabelText('Servings multiplier for Oatmeal')).not.toBeInTheDocument()
  })
```

- [ ] **Step 2: Run the new tests to confirm they fail**

```bash
cd frontend && npx vitest run src/components/PlanSlotCell.test.tsx
```
Expected: `FAIL` — no "Leftovers" button exists yet, `leftoverOptions`/`onAssignLeftover` props don't exist.

- [ ] **Step 3: Rewrite the component**

Replace the full contents of `frontend/src/components/PlanSlotCell.tsx`:
```tsx
import { useState } from 'react'
import type { PlanSlot } from '../lib/api'
import { RECIPE_DRAG_MIME, type SelectedRecipe } from './RecipePicker'
import { ServingsInput } from './ServingsInput'
import { LeftoversPicker } from './LeftoversPicker'
import styles from './PlanSlotCell.module.css'

interface Props {
  slots: PlanSlot[]
  // Drag-and-drop (below) has no keyboard equivalent, so the Add button is
  // the keyboard-accessible path: pick a recipe in RecipePicker, then
  // activate this cell's Add button to assign it here. Optional so existing
  // callers without keyboard-selection wiring, and every prior test, still
  // work unmodified.
  selectedRecipe?: SelectedRecipe | null
  dayLabel?: string
  mealTypeLabel?: string
  onAssign: (recipeId: string) => void
  onUpdateServings: (slotId: string, multiplier: number) => void
  onRemove: (slotId: string) => void
  // Recipes already planned (non-leftover) elsewhere this week, offered as
  // leftovers sources. Optional/defaulted so every existing caller and
  // test, none of which wire leftovers, keeps working unmodified.
  leftoverOptions?: SelectedRecipe[]
  onAssignLeftover?: (recipeId: string) => void
}

// A single day/meal-type cell in the planner grid. It's a drop target for
// RecipePicker cards (FR13) and, since plan_slots isn't unique per
// day+mealType, can hold more than one assignment -- which is exactly what
// lets a day's snack cell hold multiple recipes (FR14) without special-
// casing "snack" anywhere in this component.
export function PlanSlotCell({
  slots,
  selectedRecipe = null,
  dayLabel = '',
  mealTypeLabel = '',
  onAssign,
  onUpdateServings,
  onRemove,
  leftoverOptions = [],
  onAssignLeftover = () => {},
}: Props) {
  const [isDragOver, setIsDragOver] = useState(false)
  const [showLeftoverPicker, setShowLeftoverPicker] = useState(false)
  const target = [dayLabel, mealTypeLabel].filter(Boolean).join(' ')

  return (
    <div
      onDragOver={(e) => {
        if (e.dataTransfer.types.includes(RECIPE_DRAG_MIME)) {
          e.preventDefault()
          setIsDragOver(true)
        }
      }}
      onDragLeave={() => setIsDragOver(false)}
      onDrop={(e) => {
        e.preventDefault()
        setIsDragOver(false)
        const recipeId = e.dataTransfer.getData(RECIPE_DRAG_MIME)
        if (recipeId) onAssign(recipeId)
      }}
      className={`${styles.cell} ${isDragOver ? styles.cellDragOver : ''}`}
    >
      {slots.map((slot) => (
        <div key={slot.id} className={styles.slot}>
          <div className={styles.slotTitle}>
            {slot.recipe.title}
            {slot.isLeftover && <span className={styles.leftoverBadge}>Leftovers</span>}
          </div>
          <div className={styles.slotControls}>
            {!slot.isLeftover && (
              <label className={styles.servingsLabel}>
                &times;
                <ServingsInput slot={slot} onUpdateServings={onUpdateServings} className={styles.servingsInput} />
              </label>
            )}
            <button
              type="button"
              className={styles.removeButton}
              onClick={() => onRemove(slot.id)}
              aria-label={`Remove ${slot.recipe.title}`}
            >
              &times;
            </button>
          </div>
        </div>
      ))}
      <div className={styles.actions}>
        <button
          type="button"
          className={styles.addButton}
          disabled={!selectedRecipe}
          onClick={() => selectedRecipe && onAssign(selectedRecipe.id)}
          aria-label={selectedRecipe ? `Add ${selectedRecipe.title} to ${target}` : `Select a recipe to add to ${target}`}
        >
          + Add
        </button>
        <button
          type="button"
          className={styles.leftoverButton}
          disabled={leftoverOptions.length === 0}
          onClick={() => setShowLeftoverPicker((v) => !v)}
          aria-label={`Leftovers for ${target}`}
        >
          + Leftovers
        </button>
      </div>
      {showLeftoverPicker && (
        <LeftoversPicker
          options={leftoverOptions}
          onPick={(recipeId) => {
            onAssignLeftover(recipeId)
            setShowLeftoverPicker(false)
          }}
        />
      )}
    </div>
  )
}
```

- [ ] **Step 4: Add the new styles**

In `frontend/src/components/PlanSlotCell.module.css`, change `.addButton`'s `align-self: flex-start;` line to sit inside a flex row, and add the new rules. Replace:
```css
.addButton {
  background: transparent;
  color: var(--secondary);
  box-shadow: inset 0 0 0 1.5px var(--border);
  font-size: 0.8rem;
  padding: 0.3rem 0.5rem;
  align-self: flex-start;
}
```
with:
```css
.actions {
  display: flex;
  gap: var(--space-2);
}

.addButton {
  background: transparent;
  color: var(--secondary);
  box-shadow: inset 0 0 0 1.5px var(--border);
  font-size: 0.8rem;
  padding: 0.3rem 0.5rem;
}

.leftoverButton {
  background: transparent;
  color: var(--color-moss-text);
  box-shadow: inset 0 0 0 1.5px var(--border);
  font-size: 0.8rem;
  padding: 0.3rem 0.5rem;
}

.leftoverButton:hover:not(:disabled) {
  background: var(--color-oat-light);
  box-shadow: inset 0 0 0 1.5px var(--color-moss-text);
  transform: none;
}

.leftoverButton:disabled {
  color: var(--text-muted);
}

.leftoverBadge {
  display: inline-block;
  font-size: 0.7rem;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.03em;
  color: var(--color-moss-text);
  margin-left: var(--space-2);
}
```
(Leave the existing `.addButton:hover:not(:disabled)` and `.addButton:disabled` rules further down the file exactly as they are.)

- [ ] **Step 5: Run the tests to confirm they pass**

```bash
npx vitest run src/components/PlanSlotCell.test.tsx
```
Expected: all tests `PASS`, including the 3 new ones and every pre-existing one (they don't pass `leftoverOptions`/`onAssignLeftover`, so both default and the Leftovers button is simply disabled and inert for them).

- [ ] **Step 6: Commit**

```bash
git add frontend/src/components/PlanSlotCell.tsx frontend/src/components/PlanSlotCell.module.css frontend/src/components/PlanSlotCell.test.tsx
git commit -m "Add a Leftovers action to the desktop planner cell"
```

---

### Task 8: `MobilePlannerView` — leftovers action (mobile)

**Files:**
- Modify: `frontend/src/components/MobilePlannerView.tsx`
- Modify: `frontend/src/components/MobilePlannerView.module.css`
- Test: `frontend/src/components/MobilePlannerView.test.tsx`

**Interfaces:**
- Consumes: `LeftoversPicker` (Task 6), `PlanSlot.isLeftover` (Task 5), `SelectedRecipe` (from `./RecipePicker`).
- Produces: two new optional props, `leftoverOptions?: SelectedRecipe[]` (default `[]`) and `onAssignLeftover?: (dayOfWeek: number, mealType: string, recipeId: string) => void` (default no-op) — read by Task 9 (`PlannerPage`).

- [ ] **Step 1: Write the failing tests**

Add to `frontend/src/components/MobilePlannerView.test.tsx`:
```tsx
  it('disables the Leftovers action when nothing is planned yet', () => {
    render(
      <MobilePlannerView plan={emptyPlan()} weekStart="2026-09-06" onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={vi.fn()} />,
    )

    const leftoverButtons = screen.getAllByRole('button', { name: '+ Leftovers' })
    expect(leftoverButtons[0]).toBeDisabled()
  })

  it('opens a leftovers picker scoped to the tapped slot and assigns the leftover recipe', async () => {
    const onAssignLeftover = vi.fn()
    const user = userEvent.setup()
    render(
      <MobilePlannerView
        plan={emptyPlan()}
        weekStart="2026-09-06"
        onAssign={vi.fn()}
        onUpdateServings={vi.fn()}
        onRemove={vi.fn()}
        leftoverOptions={[{ id: 'r1', title: 'Chili' }]}
        onAssignLeftover={onAssignLeftover}
      />,
    )

    const leftoverButtons = screen.getAllByRole('button', { name: '+ Leftovers' })
    await user.click(leftoverButtons[0])

    expect(await screen.findByText('Leftovers for Sunday, Sep 6 – breakfast')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Chili' }))

    expect(onAssignLeftover).toHaveBeenCalledWith(0, 'breakfast', 'r1')
    expect(screen.queryByText('Leftovers for Sunday, Sep 6 – breakfast')).not.toBeInTheDocument()
  })

  it('shows a Leftovers badge and hides the servings input for a leftover slot', () => {
    const plan: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06',
      slots: [
        {
          id: 's1',
          dayOfWeek: 0,
          mealType: 'dinner',
          slotOrder: 0,
          recipe: { id: 'r1', title: 'Chili' },
          servingsMultiplier: 1,
          isLeftover: true,
        },
      ],
    }
    render(<MobilePlannerView plan={plan} weekStart="2026-09-06" onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={vi.fn()} />)

    expect(screen.getByText('Leftovers')).toBeInTheDocument()
    expect(screen.queryByLabelText('Servings multiplier for Chili')).not.toBeInTheDocument()
  })
```

- [ ] **Step 2: Run the new tests to confirm they fail**

```bash
cd frontend && npx vitest run src/components/MobilePlannerView.test.tsx
```
Expected: `FAIL` — no "+ Leftovers" button exists yet.

- [ ] **Step 3: Rewrite the component**

Replace the full contents of `frontend/src/components/MobilePlannerView.tsx`:
```tsx
import { useState } from 'react'
import type { PlanSlot, WeeklyPlan } from '../lib/api'
import { formatDayLabel } from '../lib/week'
import { ServingsInput } from './ServingsInput'
import { BottomSheet } from './BottomSheet'
import { RecipeSearchPicker } from './RecipeSearchPicker'
import { LeftoversPicker } from './LeftoversPicker'
import type { SelectedRecipe } from './RecipePicker'
import styles from './MobilePlannerView.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']
const DAYS_OF_WEEK = [0, 1, 2, 3, 4, 5, 6]

function slotsFor(plan: WeeklyPlan | null, dayOfWeek: number, mealType: string): PlanSlot[] {
  if (!plan) return []
  return plan.slots
    .filter((s) => s.dayOfWeek === dayOfWeek && s.mealType === mealType)
    .sort((a, b) => a.slotOrder - b.slotOrder)
}

interface OpenSlot {
  dayOfWeek: number
  mealType: string
  kind: 'assign' | 'leftover'
}

interface Props {
  plan: WeeklyPlan | null
  weekStart: string
  onAssign: (dayOfWeek: number, mealType: string, recipeId: string) => void
  onUpdateServings: (slotId: string, multiplier: number) => void
  onRemove: (slotId: string) => void
  // Recipes already planned (non-leftover) elsewhere this week, offered as
  // leftovers sources. Optional/defaulted so every existing caller and
  // test, none of which wire leftovers, keeps working unmodified.
  leftoverOptions?: SelectedRecipe[]
  onAssignLeftover?: (dayOfWeek: number, mealType: string, recipeId: string) => void
}

// Mobile/narrow-viewport planner: the desktop 7x4 table doesn't fit a phone
// screen (see PlannerPage), so this replaces it with the week as 7 stacked
// day sections. Assigning a recipe is tap "+ Add" on a slot -> a bottom
// sheet scoped to exactly that slot opens with a search/pick list -> tap a
// recipe to assign it and close the sheet. No drag-and-drop, no separate
// "select a recipe first" step -- each sheet already knows which slot it's
// for. "+ Leftovers" follows the same shape, but its sheet lists only
// recipes already planned elsewhere this week instead of the full library.
export function MobilePlannerView({
  plan,
  weekStart,
  onAssign,
  onUpdateServings,
  onRemove,
  leftoverOptions = [],
  onAssignLeftover = () => {},
}: Props) {
  const [openSlot, setOpenSlot] = useState<OpenSlot | null>(null)

  function handlePick(recipeId: string) {
    if (!openSlot) return
    if (openSlot.kind === 'leftover') {
      onAssignLeftover(openSlot.dayOfWeek, openSlot.mealType, recipeId)
    } else {
      onAssign(openSlot.dayOfWeek, openSlot.mealType, recipeId)
    }
    setOpenSlot(null)
  }

  return (
    <div>
      {DAYS_OF_WEEK.map((dayOfWeek) => (
        <div key={dayOfWeek} className={styles.day}>
          <h2 className={styles.dayLabel}>{formatDayLabel(weekStart, dayOfWeek)}</h2>
          {MEAL_TYPES.map((mealType) => {
            const slots = slotsFor(plan, dayOfWeek, mealType)
            return (
              <div key={mealType} className={styles.meal}>
                <div className={styles.mealLabel}>{mealType}</div>
                {slots.length > 0 && (
                  <div className={styles.slotList}>
                    {slots.map((slot) => (
                      <div key={slot.id} className={styles.slot}>
                        <span className={styles.slotTitle}>
                          {slot.recipe.title}
                          {slot.isLeftover && <span className={styles.leftoverBadge}>Leftovers</span>}
                        </span>
                        {!slot.isLeftover && (
                          <label className={styles.servingsLabel}>
                            &times;
                            <ServingsInput slot={slot} onUpdateServings={onUpdateServings} className={styles.servingsInput} />
                          </label>
                        )}
                        <button
                          type="button"
                          className={styles.removeButton}
                          onClick={() => onRemove(slot.id)}
                          aria-label={`Remove ${slot.recipe.title}`}
                        >
                          &times;
                        </button>
                      </div>
                    ))}
                  </div>
                )}
                <div className={styles.actions}>
                  <button
                    type="button"
                    className={styles.addButton}
                    onClick={() => setOpenSlot({ dayOfWeek, mealType, kind: 'assign' })}
                  >
                    + Add
                  </button>
                  <button
                    type="button"
                    className={styles.leftoverButton}
                    disabled={leftoverOptions.length === 0}
                    onClick={() => setOpenSlot({ dayOfWeek, mealType, kind: 'leftover' })}
                  >
                    + Leftovers
                  </button>
                </div>
              </div>
            )
          })}
        </div>
      ))}

      <BottomSheet
        isOpen={openSlot !== null}
        onClose={() => setOpenSlot(null)}
        title={
          openSlot
            ? openSlot.kind === 'leftover'
              ? `Leftovers for ${formatDayLabel(weekStart, openSlot.dayOfWeek)} – ${openSlot.mealType}`
              : `Add to ${formatDayLabel(weekStart, openSlot.dayOfWeek)} – ${openSlot.mealType}`
            : ''
        }
      >
        {openSlot?.kind === 'leftover' ? (
          <LeftoversPicker options={leftoverOptions} onPick={handlePick} />
        ) : (
          <RecipeSearchPicker onPick={handlePick} />
        )}
      </BottomSheet>
    </div>
  )
}
```

- [ ] **Step 4: Add the new styles**

In `frontend/src/components/MobilePlannerView.module.css`, replace:
```css
.addButton {
  width: 100%;
  background: transparent;
  color: var(--color-olive-text);
  box-shadow: inset 0 0 0 1.5px var(--border);
  font-size: 0.85rem;
  padding: 0.5rem;
}

.addButton:hover {
  background: var(--color-oat-light);
  box-shadow: inset 0 0 0 1.5px var(--color-olive-text);
}
```
with:
```css
.actions {
  display: flex;
  gap: var(--space-2);
}

.addButton {
  flex: 1;
  background: transparent;
  color: var(--color-olive-text);
  box-shadow: inset 0 0 0 1.5px var(--border);
  font-size: 0.85rem;
  padding: 0.5rem;
}

.addButton:hover {
  background: var(--color-oat-light);
  box-shadow: inset 0 0 0 1.5px var(--color-olive-text);
}

.leftoverButton {
  flex: 1;
  background: transparent;
  color: var(--color-moss-text);
  box-shadow: inset 0 0 0 1.5px var(--border);
  font-size: 0.85rem;
  padding: 0.5rem;
}

.leftoverButton:hover:not(:disabled) {
  background: var(--color-oat-light);
  box-shadow: inset 0 0 0 1.5px var(--color-moss-text);
}

.leftoverButton:disabled {
  color: var(--text-muted);
}

.leftoverBadge {
  display: inline-block;
  font-size: 0.7rem;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.03em;
  color: var(--color-moss-text);
  margin-left: var(--space-2);
}
```

- [ ] **Step 5: Run the tests to confirm they pass**

```bash
npx vitest run src/components/MobilePlannerView.test.tsx
```
Expected: all tests `PASS`, including the 3 new ones and every pre-existing one.

- [ ] **Step 6: Commit**

```bash
git add frontend/src/components/MobilePlannerView.tsx frontend/src/components/MobilePlannerView.module.css frontend/src/components/MobilePlannerView.test.tsx
git commit -m "Add a Leftovers action to the mobile planner view"
```

---

### Task 9: `PlannerPage` — wire it all together

**Files:**
- Modify: `frontend/src/pages/PlannerPage.tsx`
- Test: `frontend/src/pages/PlannerPage.test.tsx`

**Interfaces:**
- Consumes: `leftoverOptions`/`onAssignLeftover` props on `PlanSlotCell` (Task 7) and `MobilePlannerView` (Task 8); `AddSlotInput.isLeftover` (Task 5).
- Produces: the finished feature — a user can tap/click "+ Leftovers" anywhere in the planner and assign a leftovers slot.

- [ ] **Step 1: Write the failing test**

Add to `frontend/src/pages/PlannerPage.test.tsx`. First, add `within` to the existing `@testing-library/react` import at the top of the file:
```tsx
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
```
Then add the test itself (near the other `AddSlot`-related tests):
```tsx
  it("offers this week's distinct planned recipes as leftovers options, deduplicated, and assigns one via the desktop grid", async () => {
    mockedGetWeekPlan.mockResolvedValue({
      id: 'p1',
      weekStartDate: '2026-09-06',
      slots: [
        { id: 's1', dayOfWeek: 0, mealType: 'dinner', slotOrder: 0, recipe: { id: 'r1', title: 'Chili' }, servingsMultiplier: 1 },
        { id: 's2', dayOfWeek: 3, mealType: 'dinner', slotOrder: 0, recipe: { id: 'r1', title: 'Chili' }, servingsMultiplier: 2 },
      ],
    })
    mockedAddSlot.mockResolvedValue({
      id: 's3',
      dayOfWeek: 1,
      mealType: 'lunch',
      slotOrder: 0,
      recipe: { id: 'r1', title: 'Chili' },
      servingsMultiplier: 1,
      isLeftover: true,
    })

    const user = userEvent.setup()
    render(<MemoryRouter><PlannerPage /></MemoryRouter>)
    await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledTimes(1))

    // Rows: header(0), breakfast(1), lunch(2). Columns: Sunday(0), Monday(1).
    const lunchRow = screen.getAllByRole('row')[2]
    const mondayCell = lunchRow.querySelectorAll('td')[1]
    const leftoverButton = within(mondayCell as HTMLElement).getByRole('button', { name: /leftovers/i })
    expect(leftoverButton).toBeEnabled()
    await user.click(leftoverButton)
    await user.click(screen.getByRole('button', { name: 'Chili' }))

    await waitFor(() =>
      expect(mockedAddSlot).toHaveBeenCalledWith('p1', {
        dayOfWeek: 1,
        mealType: 'lunch',
        slotOrder: 0,
        recipeId: 'r1',
        servingsMultiplier: 1,
        isLeftover: true,
      }),
    )
  })
```

- [ ] **Step 2: Run it to confirm it fails**

```bash
cd frontend && npx vitest run src/pages/PlannerPage.test.tsx
```
Expected: `FAIL` — no "Leftovers" button is rendered yet (props aren't wired), and/or `mockedAddSlot` is never called.

- [ ] **Step 3: Add the dedupe helper and the leftover-assign handler**

In `frontend/src/pages/PlannerPage.tsx`, add near the top-level `slotsFor` function:
```ts
// Recipes already planned (non-leftover) somewhere in the current week,
// deduplicated by recipe id -- offered as the leftovers-source list.
// Excludes leftovers themselves so a leftovers slot can never itself be
// picked as the source of another leftovers slot.
function distinctPlannedRecipes(plan: api.WeeklyPlan | null): SelectedRecipe[] {
  if (!plan) return []
  const seen = new Map<string, SelectedRecipe>()
  for (const slot of plan.slots) {
    if (slot.isLeftover) continue
    if (!seen.has(slot.recipe.id)) {
      seen.set(slot.recipe.id, { id: slot.recipe.id, title: slot.recipe.title })
    }
  }
  return [...seen.values()]
}
```
Add the handler next to `handleAssign`:
```ts
  async function handleAssignLeftover(dayOfWeek: number, mealType: string, recipeId: string) {
    if (!plan) return
    const slotOrder = slotsFor(plan, dayOfWeek, mealType).length
    try {
      await api.addSlot(plan.id, { dayOfWeek, mealType, slotOrder, recipeId, servingsMultiplier: 1, isLeftover: true })
      reload()
    } catch {
      setError('Could not assign that leftover.')
    }
  }
```

- [ ] **Step 4: Compute the options once and thread them through both surfaces**

Still in `PlannerPage.tsx`, inside the component body (any point before the `return`), add:
```ts
  const leftoverOptions = distinctPlannedRecipes(plan)
```
Wire it into `MobilePlannerView`:
```tsx
        <MobilePlannerView
          plan={plan}
          weekStart={weekStart}
          onAssign={handleAssign}
          onUpdateServings={handleUpdateServings}
          onRemove={handleRemove}
          leftoverOptions={leftoverOptions}
          onAssignLeftover={handleAssignLeftover}
        />
```
And into each `PlanSlotCell`:
```tsx
                          <PlanSlotCell
                            slots={slotsFor(plan, dayOfWeek, mealType)}
                            selectedRecipe={selectedRecipe}
                            dayLabel={dayName}
                            mealTypeLabel={mealType}
                            onAssign={(recipeId) => handleAssign(dayOfWeek, mealType, recipeId)}
                            onUpdateServings={handleUpdateServings}
                            onRemove={handleRemove}
                            leftoverOptions={leftoverOptions}
                            onAssignLeftover={(recipeId) => handleAssignLeftover(dayOfWeek, mealType, recipeId)}
                          />
```

- [ ] **Step 5: Run the test to confirm it passes**

```bash
npx vitest run src/pages/PlannerPage.test.tsx
```
Expected: `PASS`, including every pre-existing test in the file (`handleAssign`'s call to `api.addSlot` is untouched, so the exact-match assertions on it still hold).

- [ ] **Step 6: Run the full frontend suite**

```bash
npx vitest run
npx tsc -b --noEmit
```
Expected: all tests `PASS`, no type errors.

- [ ] **Step 7: Commit**

```bash
git add frontend/src/pages/PlannerPage.tsx frontend/src/pages/PlannerPage.test.tsx
git commit -m "Wire the Leftovers action into PlannerPage"
```

---

### Task 10: Sandwich starter recipe

**Files:**
- Modify: `docs/starter-recipes-seed.json`

**Interfaces:**
- Produces: a new starter recipe titled "Basic Sandwich", picked up by the existing `go run ./cmd/seed` upsert flow.

- [ ] **Step 1: Add the recipe entry**

In `docs/starter-recipes-seed.json`, add a new object to the `recipes` array (after the last existing entry, "Yogurt Parfait" — add a comma after that entry's closing `}` and insert this one before the array's closing `]`):
```json
    {
      "title": "Basic Sandwich",
      "instructions": "Spread mayonnaise on one slice of bread. Layer the deli turkey and cheese on top, then close the sandwich with the second slice of bread. Cut in half and serve.",
      "servings": 1,
      "mealTypes": ["lunch"],
      "sourceType": "starter",
      "attributionName": null,
      "attributionUrl": null,
      "ingredients": [
        { "ingredientName": "sandwich bread", "quantity": 2, "unit": "piece" },
        { "ingredientName": "deli turkey", "quantity": 3, "unit": "piece" },
        { "ingredientName": "cheddar cheese slice", "quantity": 1, "unit": "piece" },
        { "ingredientName": "mayonnaise", "quantity": 1, "unit": "tablespoon" }
      ]
    }
```
All four units (`piece`, `tablespoon`) already exist in the `units` table (migration `000014_seed_units.up.sql`), so no schema change is needed.

- [ ] **Step 2: Validate the JSON is well-formed**

```bash
python3 -c "import json; json.load(open('docs/starter-recipes-seed.json'))"
```
Expected: no output (no parse error).

- [ ] **Step 3: Run the seed script and verify**

```bash
cd backend
set -a && source ../.env && set +a
go run ./cmd/seed
psql "$DATABASE_URL" -c "SELECT title, servings FROM recipes WHERE title = 'Basic Sandwich';"
```
Expected: seed output includes `Basic Sandwich` as newly created (or `skip (already seeded)` on a re-run), and the `psql` query returns one row.

- [ ] **Step 4: Re-run the seed script to confirm it's idempotent**

```bash
go run ./cmd/seed
psql "$DATABASE_URL" -c "SELECT count(*) FROM recipes WHERE title = 'Basic Sandwich';"
```
Expected: seed output shows `skip (already seeded): Basic Sandwich`; the count is `1` (not duplicated).

- [ ] **Step 5: Commit**

```bash
git add docs/starter-recipes-seed.json
git commit -m "Add a generic Basic Sandwich starter recipe"
```

---

## Self-Review Notes

- **Spec coverage:** data model (Task 1, 2), backend behavior / `addSlot` `isLeftover` + `Generate` exclusion (Tasks 2-4), frontend UX / picker + badge + disabled-when-empty + no-servings-input (Tasks 6-9), sandwich starter (Task 10) — every spec section has a task.
- **No leftover-of-a-leftover:** enforced in `distinctPlannedRecipes` (Task 9, `if (slot.isLeftover) continue`).
- **Existing test/type safety:** `isLeftover` kept optional on both frontend interfaces (Task 5) specifically so Tasks 7-9 require zero changes to pre-existing test fixtures; `handleAssign`'s `addSlot` call is explicitly left untouched (Task 9) so its existing exact-match assertions keep passing.
- **Type/name consistency check:** `IsLeftover` (Go, Tasks 2-4) / `isLeftover` (JSON wire + TS, Tasks 3, 5-9) used consistently throughout; `SelectedRecipe { id, title }` (from `RecipePicker`) is the one shape used for `leftoverOptions` everywhere (Tasks 6-9) rather than a second, redundant type.
