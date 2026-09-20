# Tablewise — Tracked Bugs

Confirmed bugs found during manual testing, with root cause and the agreed
fix direction. Once fixed, move an entry's status to Fixed rather than
deleting it, so there's a record of what broke and why.

## Open

_(none open)_

## Fixed

### BUG-5: Recipe creation rejects "slices" with "unknown unit"

**Status:** fixed 2026-09-11
**Found:** 2026-09-11, manual testing (adding a PB & J recipe, sandwich
bread measured in slices)

Same root pattern as BUG-1, in a different form: `resolveUnit`
(`backend/internal/recipes/service.go:515-529`) validates a recipe
ingredient's unit against an exact match in the seeded `units` table.
"slice" was never seeded — the only count-type unit was "piece" — so
`POST /recipes` 400'd with `unknown unit "slice"`. `IngredientRow.tsx`'s
unit field is free text with only a placeholder hint ("e.g. cup, tbsp,
g"), same as BUG-1's now-fixed density inputs, and hits this for any real
cooking term that was never anticipated.

**Fix, part 1 (immediate unblock):** seeded `slice` as a new count-type unit
(`backend/migrations/000021_add_slice_unit.{up,down}.sql`, conversion_to_base
1, same as `piece`). Unlike `piece`, `formatIngredientLine` doesn't special-
case `slice` away, so it pluralizes normally ("2 slices bread").

**Fix, part 2 (the actual decision, Option A chosen):** cooking vocabulary
is open-ended, so seeding one term at a time doesn't scale. `resolveUnit`
(`backend/internal/recipes/service.go`) now auto-creates an unrecognized
unit as a new count-type unit (conversion_to_base 1) instead of erroring —
the same reasoning `resolveIngredient` already applies to an unrecognized
*ingredient* name. Considered and rejected: converting `IngredientRow`'s
unit field to a closed dropdown (right fit for BUG-1's density-resolution
case, where the choice really is closed, but wrong for recipe entry, where
forcing a fixed list would fight users over words they use naturally).

**Fix, part 3 (the gap part 2 opened up):** auto-creating units makes it
far more likely two different count units coexist for one ingredient (e.g.
"slice" and "piece" of bread) — `aggregate.go`'s same-unit-type collapsing
previously didn't distinguish between them and would have summed them 1:1
as if interchangeable, and `lineKey` (their persisted-row identity) wasn't
unique enough to keep two such lines from colliding onto the same
`grocery_list_items` row across a regenerate. `lineKey` gained a `UnitID`
field (populated only for `count`, since volume/weight deliberately keep
`(IngredientID, UnitType)` alone as their identity — it must stay stable
across a preferred-unit change so a checked-off row gets revised in place
rather than deleted and recreated); count buckets are no longer collapsed
across different units at all. Regression-tested at both the unit level
(`TestAggregateLines_DifferentCountUnitsStaySeparate`) and the full
`Generate`/regenerate path
(`TestGenerate_DifferentCountUnitsPersistAsSeparateItemsAcrossRegenerate`,
which checks an item off, regenerates, and confirms it's still the same
checked row afterward); confirmed both fail against the pre-fix code.

### BUG-4: Planner grid's "+ Add" buttons showed through the "New recipe" modal

**Status:** fixed 2026-09-11
**Found:** 2026-09-11, manual testing (add-recipe modal, just shipped)

Root cause: `RecipePicker`'s `.root` has `position: sticky` (for the sidebar
layout), and `position: sticky` always establishes a new CSS stacking
context — regardless of its `z-index` value. The `Modal` component was
rendered in place as a DOM child inside that sticky div, so its
`position: fixed` backdrop, despite covering the full viewport for
*layout* purposes, got its *stacking order* confined within that stacking
context. `.tableWrap` (the planner grid), a later DOM sibling of
`RecipePicker` at the outer `.layout` level, therefore painted over the
entire stacking context box — modal included — no matter how high the
modal's own z-index was set (confirmed: raising it to 100 had no effect,
since z-index on a trapped descendant only reorders it *within* the
context it's trapped in, not against the sibling that's trapping it).

Confirmed live in the browser: `getComputedStyle` on the dialog showed
`position: static` (so its z-index was inert anyway), and the backdrop's
own `getBoundingClientRect()` did span the full viewport — the buttons
bleeding through were real DOM elements from the grid table painting
above it, at their normal on-page coordinates.

**Fix:** `Modal` now renders via `ReactDOM.createPortal` into
`document.body`, so it's always a direct DOM child of `body` — immune to
any ancestor's stacking context, not just this one instance of it.
Regression-tested in `Modal.test.tsx` by rendering into a `position:
sticky` container and asserting the backdrop still lands as a direct child
of `document.body`; confirmed the test fails (backdrop nested under the
sticky container instead) against the pre-fix in-place-render version.

**Related, not fixed here:** `BottomSheet` (the mobile equivalent) has the
same latent risk — it renders in place, not via a portal — but isn't
currently used anywhere nested under a stacking-context-creating ancestor,
so it isn't exhibiting the bug. Worth portal-izing it too if that ever
changes, for the same reason `Modal` was.

## Fixed

### BUG-1: Density-conflict unit inputs only accept exact singular unit names

**Status:** fixed 2026-09-11
**Found:** 2026-09-11, manual testing (density form)

Resolving a unit conflict (`GET/POST /grocery-lists/:id/unit-conflicts`) asked
for a reference unit and a preferred unit as free text. `resolveUnitByName`
(`backend/internal/grocery/unit_conflict.go`) does an exact, case-insensitive
match against `units.name`/`units.abbreviation` — which are seeded
singular-only (`cup`, `tablespoon`, ...). Typing "cups" (or any
plural/synonym) 400s with `unknown preferred unit "cups"`; only the exact
seeded spelling worked, and the UI gave no hint what that spelling was.

Confirmed directly: `preferredUnit: "cups"` → 400; `preferredUnit: "cup"` →
204 and merges correctly. So the merge/conversion logic itself was fine —
this was purely an input-validation/UX problem.

**Fix:** added `GET /units` (`backend/internal/grocery/unit_conflict.go`'s
`ListUnits`, wired in `router.go`), and replaced both free-text inputs
(`referenceUnit`, `preferredUnit` in `GroceryListPage.tsx`'s density form)
with `<select>` dropdowns populated from it — reference unit restricted to
`volume` (matches `ResolveUnitConflict`'s validation), unit-to-keep to
`volume`/`weight` (excludes `count`, same as the backend). Users now pick
from what the backend accepts instead of guessing spelling.

### BUG-2: Grocery-list checkboxes fail silently ("Could not update that item")

**Status:** fixed 2026-09-11
**Found:** 2026-09-11, manual testing (grocery list)

Root cause: `withCORS` (`backend/internal/httpapi/cors.go`) set
`Access-Control-Allow-Methods: "GET, POST, PUT, DELETE, OPTIONS"` — **PATCH
was missing**. `SetGroceryItemChecked` is the only `PATCH` route in the API
(`PATCH /api/v1/grocery-list-items/{id}`), so it was the only endpoint this
broke. The browser's CORS preflight succeeded (OPTIONS returns 204), but
since PATCH wasn't in the allowed list, the browser blocked the actual PATCH
request from ever completing — `fetch()` rejected, React Query's `onError`
fired "Could not update that item. Try again.", and nothing reached the
server at all. This is why direct `curl`/API testing didn't reproduce it
(curl doesn't enforce CORS) while the browser reliably failed every time,
before and after approval alike — the bug had nothing to do with list status.

Evidence: user's screenshot showed the request firing (payload `{isChecked:
true}`) with no response ever coming back; DB confirmed the target item's
`is_checked` stayed `false`, i.e. the request never reached the handler.

**Fix:** added `PATCH` to `cors.go`'s `Access-Control-Allow-Methods` list,
and extended `cors_test.go`'s preflight test to assert `PATCH` is present so
this can't silently regress again. Verified post-fix: a real CORS preflight
(`OPTIONS` with `Access-Control-Request-Method: PATCH`) now returns
`Access-Control-Allow-Methods: GET, POST, PUT, PATCH, DELETE, OPTIONS`.

### BUG-3: Mixed volume/weight ingredients default to grams instead of the user's usual unit

**Status:** fixed 2026-09-11
**Found:** 2026-09-11, manual testing (grocery list)

`backend/cmd/seed/main.go` inserts `ingredient_densities` rows with only
`(ingredient_id, grams_per_milliliter)` — `preferred_unit_id` is left NULL
for every pre-seeded common ingredient (flour, sugar, butter, milk, oil,
...). In `aggregate.go`, when an ingredient has both a volume and a weight
line and a known density but `preferredUnit` is nil, the code fell back to
the weight base unit (grams). Since essentially every seeded ingredient has
no `preferred_unit_id`, any plan mixing volume and weight usage of one
collapsed to grams by default — confirmed in the reporter's own grocery list
screenshot ("430.19399999999996 grams baby spinach", "335.44... grams
butter") on ingredients never explicitly marked as grams.

**Fix (Option B, as agreed):** flipped `aggregate.go`'s nil-`preferredUnit`
fallback to target the **volume** base unit instead of weight, so mixed
ingredients default to cups/tbsp/etc. unless a user has explicitly picked
grams via unit-conflict resolution. Chosen over seeding `preferred_unit_id`
per-ingredient (Option A) because it fixes the default for *any* ingredient
gaining a density later, not just the currently-seeded set. Covered by
`TestAggregateLines_CrossTypeMergesViaDensity_DefaultsToVolume` and
`TestGenerate_CrossTypeMergesViaDensity_DefaultsToVolume`; the two existing
tests that explicitly set a preferred unit (weight and volume) were
untouched — the fix only changes the no-preference case.

**Related fix, same screenshot:** merged quantities were rendering with
excessive floating-point noise ("430.19399999999996 grams",
"1.9999999999999998 cup"). `formatIngredientLine`
(`frontend/src/lib/formatIngredient.ts`) now rounds to 2 decimal places for
display (the underlying stored/summed value is untouched) — also fixed the
singular/plural check to use the rounded value, so e.g. `0.9999999999999998`
now correctly reads "1 cup" rather than "1 cups".

### BUG-4: Merged volume quantities are shown in milliliters, a unit no recipe uses

**Status:** fixed 2026-09-20
**Found:** 2026-09-20, manual testing on a generated list ("4.93 milliliters baking soda", "168.81 milliliters butter")

BUG-3's fix meant to stop mixed volume/weight ingredients defaulting to
grams so that they would read in "cups/tbsp/etc.", but it targeted the volume
*base* unit, which is milliliters. So the fix moved "335 grams butter" to
"335 milliliters butter", not to a unit anyone measures butter in. Two paths
in `aggregateLines` ended in milliliters:

- a volume line plus a weight line for an ingredient with a density and no
  preferred unit (0.5 tsp + 3 g baking soda showed as 4.93 ml; that is exactly
  one teaspoon);
- several volume units for one ingredient (cup + tbsp), which were collapsed
  into the base unit.

The same function also recombines lines when a stored merge decision folds one
ingredient into another, so it hit lists that way too: 10 tbsp "butter" plus 20
g "butter, melted" showed as 168.81 ml.

There was no way to pick a better unit. The preferred-unit choice only surfaces
for ingredients that stay split across a volume and a weight line, which means
ingredients with no density; these had one, so they merged silently.

**Fix (option 1, as agreed):** a merged volume line is shown in the volume unit
the recipes themselves used the most of, measured in base units (5 tsp is a
bigger number than 1 cup but far less volume). Ties go to the larger unit, then
the lower unit id, so a regenerate cannot flip a line between units. A
preferred unit set by the user still wins, and weight still collapses to grams.
The two examples above become "1 teaspoon baking soda" and "11.42 tbls butter".
Covered in `aggregate_test.go` (both reported cases, the base-unit comparison,
determinism), `generate_test.go`, and `merge_units_test.go` (the merge-decision
path).

**Not changed:** lists already generated keep their milliliter lines until
Regenerate is pressed. The staleness fingerprint tracks what the plan needs, not
which unit it is shown in, so no "plan changed" notice appears for this.

