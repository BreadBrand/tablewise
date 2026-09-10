# Leftovers slot + generic sandwich starter recipe

Status: approved, ready for implementation planning
Date: 2026-09-10

## Problem

Planning a week today requires every slot to point at a real recipe. If
you deliberately cook extra of something (e.g. a big batch of chili on
Monday) so you can eat it again later in the week, there's no way to
represent that on the plan without either re-adding the same recipe to
another slot (which double-counts its ingredients on the grocery list)
or leaving the slot empty (which loses the information that the meal is
already accounted for).

Separately, there's no simple, no-frills starter recipe for "just make a
sandwich" — a common enough lunch that it's worth having in the starter
set.

## Goals

- Let a plan slot be marked as "leftovers" of a recipe already planned
  elsewhere in the same week, without contributing any additional
  ingredient demand to the grocery list.
- Add a generic sandwich recipe to the starter set.

## Non-goals

- Leftovers do not remember which specific slot/day they came from —
  only which recipe. ("Leftovers: Chili", not "Leftovers from Monday's
  Chili".)
- No server-side enforcement that a leftovers slot's recipe is actually
  planned elsewhere this week — that restriction is a frontend picker
  convenience only.
- No servings tracking for leftovers slots.
- No cross-week leftovers (only recipes already planned in the *same*
  week are selectable as a leftovers source).

## Data model

Add two columns to `plan_slots` via a new migration:

```sql
ALTER TABLE plan_slots ADD COLUMN is_leftover boolean NOT NULL DEFAULT false;
```

`recipe_id` is unchanged (still `NOT NULL`) — a leftovers slot just
copies whichever recipe you picked as the source into its own
`recipe_id`, so it displays through the exact same recipe-join every
other slot already uses. `servings_multiplier` is also unchanged
(stays at its default) but is functionally inert for leftovers slots —
see below.

No new tables, no self-referencing FK to another slot.

## Backend behavior

- `POST /plans/:id/slots` (`addSlot`): request body gains an optional
  `isLeftover` boolean, defaulting to `false`. When `true`, `recipeId`
  is still required and stored normally; `is_leftover` is persisted as
  given. No new validation ties `isLeftover` to "recipe must already be
  planned this week" — that's a UI-only restriction (see Frontend UX).
- `GET` week plan / list endpoints: `PlanSlot` response gains
  `isLeftover: boolean`.
- `Generate` (grocery-list generation), specifically `fetchRawLines` in
  `internal/grocery/generate.go`: add `AND ps.is_leftover = false` to
  the query joining `plan_slots` → `recipe_ingredients`, so a leftovers
  slot contributes zero lines to the aggregated grocery list regardless
  of what its (unused) `servings_multiplier` says.
- `UpdateSlotServings`, `RemoveSlot`: unchanged — they still work on a
  leftovers row, since the frontend simply won't expose the control
  that would call `UpdateSlotServings` for one.

## Frontend UX

- `PlanSlotCell` (desktop) and `MobilePlannerView` (mobile): each empty
  slot gets a second, secondary action next to the existing "+ Add" —
  **"Leftovers"**.
- Clicking it opens a picker listing the distinct recipes already
  assigned to a *non-leftover* slot in the current week (deduplicated
  client-side from the already-loaded `plan.slots`, filtering out slots
  where `isLeftover` is already true — no new API call). This keeps a
  leftovers slot from being pickable as the source of another leftovers
  slot, matching the real case: you only have extra of something you
  actually cooked. Desktop uses
  a small popover/inline list consistent with the existing
  `RecipePicker` interaction pattern; mobile reuses the existing
  `BottomSheet`.
- If the current week has no slots assigned yet, the "Leftovers" action
  is disabled (nothing to be leftover of yet) rather than opening an
  empty picker.
- An assigned leftovers slot renders the recipe title with a small
  "Leftovers" badge and the existing remove control — no servings
  input, since changing it would have no effect on the grocery list and
  showing it anyway would be misleading.
- Both existing assignment paths — drag-and-drop and the
  keyboard-accessible select-then-Add flow — continue to only create
  ordinary (non-leftover) slots. Leftovers are created exclusively
  through the new explicit action.

## Sandwich starter recipe

Bounded addition, no design needed: a new entry in
`docs/starter-recipes-seed.json` (`sourceType: "starter"`,
`mealTypes: ["lunch"]`) with a short, generic ingredient list (bread,
deli meat, cheese, a condiment) and brief instructions. Picked up
automatically by the existing `go run ./cmd/seed` upsert flow, the same
way the other 34 starters are — no code change beyond the seed file.

## Testing plan

Backend:
- Migration applies cleanly; `is_leftover` defaults to `false` for
  existing rows.
- `addSlot` with `isLeftover: true` persists it and it round-trips
  through `getWeekPlan`.
- `Generate`: a leftovers slot whose recipe has real
  `recipe_ingredients` contributes zero lines to the generated grocery
  list; a normal slot for the same recipe elsewhere in the week still
  contributes its lines.

Frontend:
- `PlanSlotCell` / `MobilePlannerView`: "Leftovers" action disabled
  when the week has no slots yet; picker lists only distinct
  already-planned recipes; picking one assigns a leftovers slot;
  leftovers slot renders the badge and omits the servings input.
