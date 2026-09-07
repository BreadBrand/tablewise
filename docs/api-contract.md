# Tablewise — API Contract (MVP)

REST over JSON. Base path: `/api/v1`. Access token sent as `Authorization: Bearer <token>`; refresh token sent as an httpOnly cookie (not accessible to JS, reducing token-theft risk).

## Conventions

- All authenticated endpoints require a valid access token unless noted otherwise.
- Error responses: `{ "error": { "code": string, "message": string } }` with an appropriate HTTP status (400 validation, 401 unauthenticated, 403 forbidden, 404 not found, 409 conflict).
- Timestamps are ISO 8601. IDs are UUIDs.
- Every endpoint below that touches `recipes`, `weekly_plans`, `plan_slots`, `grocery_lists`, or `grocery_list_items` is scoped server-side to the requesting user (NFR4) — request bodies never include a user id, it's always taken from the access token.

## Auth

| Method | Path | Request body | Response | Covers |
|---|---|---|---|---|
| POST | /auth/signup | `{ email, password }` | `201` `{ accessToken, user }` + sets refresh token cookie | FR1 |
| POST | /auth/login | `{ email, password }` | `200` `{ accessToken, user }` + sets refresh token cookie | FR2 |
| POST | /auth/refresh | *(refresh cookie)* | `200` `{ accessToken }` | FR3 |
| POST | /auth/logout | *(refresh cookie)* | `204` — revokes that one refresh_tokens row | FR4 |
| POST | /auth/logout-all | *(refresh cookie)* | `204` — revokes every refresh_tokens row for the user | FR4 (extended) |

## Recipes

| Method | Path | Request body | Response | Covers |
|---|---|---|---|---|
| GET | /recipes?mealType=&search= | — | `200` `[Recipe]` — returns recipes where `owner_user_id = current_user OR source_type = 'starter'`, filtered by `mealType` against `recipe_meal_types` if provided | FR6, FR11, FR13a |
| GET | /recipes/:id | — | `200` `Recipe` (full detail incl. ingredients) | FR6 |
| GET | /ingredients/search?query= | — | `200` `[{ id, name }]` — matches for the "did you mean X?" prompt during ingredient entry | FR7a |
| POST | /recipes | `{ title, instructions, servings, mealTypes: string[], ingredients: [{ ingredientId?, ingredientName, quantity, unit }] }` | `201` `Recipe` — if `ingredientId` is present (user confirmed a suggestion), reuse that ingredient; otherwise create a new `ingredients` row from `ingredientName` | FR7, FR7a |
| PUT | /recipes/:id | same shape as POST | `200` `Recipe` — 403 if the recipe isn't owned by the caller (starter recipes are read-only) | FR8 |
| DELETE | /recipes/:id | — | `204` — 403 if not owned by caller | FR8 |
| POST | /recipes/import | `{ url }` | `201` `Recipe` (source_type = 'imported') or `422` `{ error }` if no parseable schema.org Recipe JSON-LD is found | FR9, FR10 |

`Recipe` shape (response):
```json
{
  "id": "uuid",
  "title": "string",
  "instructions": "string",
  "servings": 4,
  "sourceType": "starter | manual | imported",
  "sourceUrl": "string | null",
  "mealTypes": ["breakfast", "snack"],
  "ingredients": [
    { "ingredientName": "flour", "quantity": 2, "unit": "cup" }
  ]
}
```

## Weekly Planner

| Method | Path | Request body | Response | Covers |
|---|---|---|---|---|
| GET | /plans?weekStart=YYYY-MM-DD | — | `200` `WeeklyPlan` (creates an empty one if none exists for that week yet) | FR12, FR17 |
| GET | /plans | — | `200` `[WeeklyPlanSummary]` — list of the user's weeks, for navigating past/future | FR17 |
| POST | /plans/:id/slots | `{ dayOfWeek, mealType, slotOrder, recipeId, servingsMultiplier }` | `201` `PlanSlot` | FR13, FR14 |
| PUT | /plans/:id/slots/:slotId | `{ servingsMultiplier }` | `200` `PlanSlot` | FR15 |
| DELETE | /plans/:id/slots/:slotId | — | `204` | FR16 |

`WeeklyPlan` shape (response):
```json
{
  "id": "uuid",
  "weekStartDate": "2026-09-07",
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

## Grocery List

| Method | Path | Request body | Response | Covers |
|---|---|---|---|---|
| POST | /plans/:id/grocery-list | — | `201` `GroceryList` — (re)generates from the plan's current slots, merging into any existing list per the rules below rather than replacing it wholesale | FR18, FR19, FR20 |
| GET | /plans/:id/grocery-list | — | `200` `GroceryList` — 404 if not yet generated | FR18 |
| PATCH | /grocery-list-items/:id | `{ isChecked }` | `200` `GroceryListItem` | FR21 |
| POST | /grocery-lists/:id/items | `{ customName, quantity, unit }` | `201` `GroceryListItem` (is_manual = true) | FR22 |
| DELETE | /grocery-list-items/:id | — | `204` | FR22 (removing a manually-added item) |

`GroceryList` shape (response):
```json
{
  "id": "uuid",
  "generatedAt": "2026-09-06T12:00:00Z",
  "items": [
    {
      "id": "uuid",
      "ingredientName": "flour",
      "quantity": 3,
      "unit": "cup",
      "isChecked": false,
      "isManual": false
    }
  ]
}
```

## Grocery list generation: query strategy

Generating a list must not loop per-slot or per-recipe fetching related rows one at a time (an N+1 query pattern) — a week with 15 meal slots would otherwise cost 30+ round-trips for a single generation. Instead, pull everything in one join query and aggregate in application code:

```sql
SELECT ri.ingredient_id, i.name, ri.quantity, ps.servings_multiplier,
       ri.unit_id, u.unit_type, u.conversion_to_base,
       idens.grams_per_milliliter
FROM plan_slots ps
JOIN recipe_ingredients ri ON ri.recipe_id = ps.recipe_id
JOIN ingredients i ON i.id = ri.ingredient_id
JOIN units u ON u.id = ri.unit_id
LEFT JOIN ingredient_densities idens ON idens.ingredient_id = ri.ingredient_id
WHERE ps.weekly_plan_id = :planId
```

One round-trip regardless of how many slots/recipes are in the plan. Group the returned rows by `ingredient_id`, convert quantities to a common base unit (via `conversion_to_base`, and via `grams_per_milliliter` for cross-type merges), sum, and only then apply the regenerate-merge rules above against existing `grocery_list_items` rows.

## Grocery list regeneration: merge strategy

`POST /plans/:id/grocery-list` never wholesale-replaces an existing list. It recomputes required quantities from the plan's current slots, then merges against the existing `grocery_list_items` rows as follows:

- **Manually-added items** (`is_manual = true`) are never touched by regeneration, checked or not — they aren't derived from the plan.
- **Plan-derived item still needed, quantity changed**: update `quantity` in place. `is_checked` is left as-is — a quantity change never un-checks something already checked. When an ingredient has a row in `ingredient_densities`, quantities in different unit types (e.g. cups and grams) are converted to a common unit before summing, rather than being treated as incompatible.
- **Newly-needed ingredient** (wasn't on the list before): insert a new row with `is_checked = false`.
- **Plan-derived item no longer needed by any recipe**:
  - if `is_checked = false` — delete the row (nothing was acted on, safe to remove).
  - if `is_checked = true` — do not delete it. Instead set `is_manual = true` on the existing row, leaving quantity/checked state untouched. It survives future regenerates as a detached, user-owned item.

Rule of thumb: a plan-derived row is only ever silently deleted if it's both no-longer-needed and unchecked. Anything the user has interacted with (checked it off, or added it manually) survives a regenerate.

## URL import security (`POST /recipes/import`)

Fetching an arbitrary user-submitted URL from the server is an SSRF (server-side request forgery) risk, not just an abuse/cost concern — required before this endpoint is exposed publicly:

- **Block private/internal IP ranges** on the fetch target: loopback, link-local, and RFC1918 private ranges. Re-validate the resolved IP immediately before connecting, not only at initial input validation, to guard against DNS rebinding (a domain that resolves to a public IP at validation time but an internal one at fetch time).
- **Restrict to `http`/`https` schemes only** — reject `file://`, `ftp://`, and anything else.
- **Enforce a request timeout** (a few seconds) so a slow or hanging target can't tie up server resources.
- **Enforce a max response size** (a couple MB) before parsing, so an oversized page can't be used to exhaust memory.
- **Per-user rate limit** (e.g. 20 imports/day) — this is the abuse/cost half, separate from the SSRF protections above and lower priority to implement first.
