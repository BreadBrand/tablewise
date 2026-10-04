# Tablewise — API Contract (MVP)

REST over JSON. Base path: `/api/v1`. Access token sent as `Authorization: Bearer <token>`; refresh token sent as an httpOnly cookie (not accessible to JS, reducing token-theft risk).

## Conventions

- All authenticated endpoints require a valid access token unless noted otherwise.
- Error responses: `{ "error": { "code": string, "message": string } }` with an appropriate HTTP status (400 validation, 401 unauthenticated, 403 forbidden, 404 not found, 409 conflict).
- An unexpected error returns a generic `500` body; the real error is logged together with the request that caused it, because clients never see it and the log line is the only record. A handler panic is likewise turned into a logged `500` JSON response instead of a dropped connection.
- Timestamps are ISO 8601. IDs are UUIDs.
- Every endpoint below that touches `recipes`, `weekly_plans`, `plan_slots`, `grocery_lists`, `grocery_list_items`, or `ingredient_merge_decisions` is scoped server-side to the requesting user (NFR4) — request bodies never include a user id, it's always taken from the access token.

## Auth

| Method | Path | Request body | Response | Covers |
|---|---|---|---|---|
| POST | /auth/signup | `{ email, password }` | `201` `{ accessToken, user }` + sets refresh token cookie | FR1 |
| POST | /auth/login | `{ email, password }` | `200` `{ accessToken, user }` + sets refresh token cookie | FR2 |
| POST | /auth/refresh | *(refresh cookie)* | `200` `{ accessToken }` | FR3 |
| POST | /auth/logout | *(refresh cookie)* | `204` — revokes that one refresh_tokens row | FR4 |
| POST | /auth/logout-all | *(refresh cookie)* | `204` — revokes every refresh_tokens row for the user | FR4 (extended) |
| DELETE | /account | `{ password }` | `204` — permanently deletes the caller's account and clears the refresh cookie. Plans, grocery lists and recipes the household still uses pass to the remaining member; a solo user's data is deleted. `403 invalid_password` on a wrong password (deliberately not 401, which the client treats as an expired session), `404` if the account is already gone | Account deletion |

Sign-in rules: an email is checked with a deliberately permissive pattern (the only real proof an address works is sending mail to it) and is trimmed and lowercased everywhere it is stored or looked up, so one mailbox cannot become two accounts. A password longer than 72 bytes (bcrypt's input limit) is refused with `400` instead of being truncated, and on account deletion any failure to verify, including one bcrypt cannot even hash, is just a wrong password. Refreshing does not rotate the refresh token: the client keeps using it until it expires or the person logs out. Logging out with an unrecognized token still succeeds, so a stale or already-cleared cookie lets the client finish a logout.

## Recipes

| Method | Path | Request body | Response | Covers |
|---|---|---|---|---|
| GET | /recipes?mealType=&search= | — | `200` `[Recipe]` — returns recipes where `owner_user_id = current_user OR source_type = 'starter'`, filtered by `mealType` against `recipe_meal_types` if provided | FR6, FR11, FR13a |
| GET | /recipes/:id | — | `200` `Recipe` (full detail incl. ingredients) | FR6 |
| GET | /ingredients/search?query= | — | `200` `[{ id, name }]` — matches for the "did you mean X?" prompt during ingredient entry: a case-insensitive substring match against existing ingredient names, so typing "flour" offers "all-purpose flour" to reuse instead of creating a near-duplicate. An empty query returns no results, not the whole ingredients table | FR7a |
| GET | /units | — | `200` `[{ id, name, abbreviation, unitType }]` — every unit the backend accepts; not user-scoped. Backs unit-picker dropdowns (density-resolution form, manual grocery items) so a user picks from an exact match instead of guessing free-text spelling | (BUG-1 fix, see `docs/bugs.md`) |
| POST | /recipes | `{ title, instructions, servings, mealTypes: string[], ingredients: [{ ingredientId?, ingredientName, quantity, unit }], attributionName?, attributionUrl? }` | `201` `Recipe` — if `ingredientId` is present (user confirmed a suggestion), reuse that ingredient; otherwise create a new `ingredients` row from `ingredientName` | FR7, FR7a, FR7b |
| PUT | /recipes/:id | same shape as POST | `200` `Recipe` — 403 if the recipe isn't owned by the caller (starter recipes are read-only) | FR8 |
| DELETE | /recipes/:id | — | `204` — 403 if not owned by caller; `409` (`recipe_in_use`) if a weekly plan still uses it, since plan history is never silently deleted | FR8 |
| POST | /recipes/import | `{ url }` | `201` `Recipe` (source_type = 'imported') or `422` `{ error }` if no parseable schema.org Recipe JSON-LD is found | FR9, FR10 |

`Recipe` shape (response):
```json
{
  "id": "uuid",
  "title": "string",
  "instructions": ["string", "..."],
  "servings": 4,
  "sourceType": "starter | manual | imported",
  "sourceUrl": "string | null",
  "attributionName": "string | null",
  "attributionUrl": "string | null",
  "mealTypes": ["breakfast", "snack"],
  "ingredients": [
    { "ingredientId": "uuid", "ingredientName": "flour", "quantity": 2, "unit": "cup" }
  ]
}
```

`ingredients[].ingredientName` is the recipe's **own text for that line**
(`recipe_ingredients.raw_text`), verbatim as it was entered or imported. It is
not the linked ingredient's canonical name (`ingredients.name`), which is what
grocery matching uses; today the two are equal for every line, and they may
diverge once ingredient names are cleaned up. On write, `ingredientName` is
stored as sent, even when `ingredientId` links an existing ingredient. If
`ingredientId` is sent with no `ingredientName`, the linked ingredient's name is
used, so a line's text is never empty.

`ingredients[].ingredientId` is the ingredient the line links to. The edit form
sends it back for every line whose text it did not change, so re-saving a recipe
keeps the link instead of re-resolving the line by its text (which, once names are
cleaned up, would create a new ingredient from the recipe's wording and undo the
cleanup). A line whose text is edited is sent without an id and is resolved by its
new text, as when creating.

## Weekly Planner

| Method | Path | Request body | Response | Covers |
|---|---|---|---|---|
| GET | /plans?weekStart=YYYY-MM-DD | — | `200` `WeeklyPlan` (creates an empty one if none exists for that week yet) | FR12, FR17 |
| GET | /plans | — | `200` `[WeeklyPlanSummary]` — list of the user's weeks, for navigating past/future | FR17 |
| POST | /plans/:id/slots | `{ dayOfWeek, mealType, slotOrder, recipeId, servingsMultiplier }`. In a list week send neither `dayOfWeek` nor `mealType` (omit them or send `null`); sending only one of the two is `400`. A grid week requires both and a list week refuses them (`400`) | `201` `PlanSlot` | FR13, FR14 |
| POST | /plans/:id/recipes | `{ recipeIds, servingsMultiplier }`. `recipeIds` is a non-empty list of at most 50 recipe ids, in the order the person picked them; `servingsMultiplier` defaults to 1. List weeks only: a grid week is `400` | `201` `[PlanSlot]` in the order given, each with no day or meal. All or nothing: if any recipe is not visible to the household, or the week is a grid week, nothing is added (`400`). The server numbers the slots after the week's highest `slotOrder`, so the client sends none. The same recipe twice is two slots. `403`/`404` as for other plan routes | List planning mode |
| PUT | /plans/:id/slots/:slotId | `{ servingsMultiplier }` | `200` `PlanSlot` | FR15 |
| PUT | /plans/:id/slots/:slotId/move | `{ dayOfWeek, mealType, slotOrder }` | `200` `PlanSlot` — relocates an already-placed slot to a different day/meal-type/position, e.g. dragging it between grid cells, instead of removing it and re-adding a fresh assignment. Deliberately separate from the `servingsMultiplier` update above | (feature backlog, see `docs/backlog.md`) A list week has nothing to move between: `400`. |
| DELETE | /plans/:id/slots/:slotId | — | `204` | FR16 |
| DELETE | /plans/:id/slots | — | `204` — clears every slot from the plan without deleting the plan itself ("reset plan") | (feature backlog, see `docs/backlog.md`) |
| PUT | /plans/:id/mode | `{ mode: "grid" \| "list", clear?: boolean }` | `200` `WeeklyPlan` — changes how the week is planned. Choosing the mode the week already has changes nothing. A week that has any slot, or a grocery list holding items built from recipes (not manual items), is locked: without `clear: true` it is `409 plan_not_empty`, and with `clear: true` the server deletes every slot and the grocery list, sets the mode, and publishes `groceryList.deleted` if a list was removed, all in one transaction. `400` for an unknown mode, `403`/`404` as for other plan routes | List planning mode |

`WeeklyPlan` shape (response):
```json
{
  "id": "uuid",
  "weekStartDate": "2026-09-07",
  "mode": "grid",
  "modeLocked": false,
  "hasGroceryList": false,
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

`mode` is `"grid"` or `"list"`. `modeLocked` is true when the week has any slot or a grocery list holding items built from recipes. A list with no such items, such as one made by opening the grocery list of an empty week or one holding only manual items, does not lock the week. `hasGroceryList` is true when a grocery list row exists for the week, even an empty one, so a client that is about to open the list knows whether to generate it straight away and skip a request that would only come back `404`. A client may hold this for a while, and acting on an out-of-date value is harmless: generating over a list that now exists is a regenerate, and asking for a list that was deleted still returns `404`. In a list week every slot's `dayOfWeek` and `mealType` are `null`, and slots are shown in `slotOrder`.

## Preferences

| Method | Path | Request body | Response | Covers |
|---|---|---|---|---|
| GET | /preferences | — | `200` `{ planMode: "grid" \| "list" }` — the caller's preferred planning style | List planning mode |
| PUT | /preferences | `{ planMode: "grid" \| "list" }` | `200` `{ planMode }`; `400` for an unknown mode | List planning mode |

`planMode` decides the mode a week starts in when it is first created (`GET /plans?weekStart=`). It never changes a week that already exists.

## Grocery List

| Method | Path | Request body | Response | Covers |
|---|---|---|---|---|
| POST | /plans/:id/grocery-list | — | `201` `GroceryList` — (re)generates from the plan's current slots, auto-merging only exact ingredient+unit matches, then merging into any existing list per the rules below rather than replacing it wholesale. Response includes any newly-flagged ambiguous pairs | FR18, FR19, FR20 |
| GET | /plans/:id/grocery-list | — | `200` `GroceryList` — 404 if not yet generated | FR18 |
| GET | /grocery-lists/:id/ambiguities | — | `200` `[AmbiguousPair]` — pairs of distinct ingredients on this list flagged as possibly-the-same, with no stored decision yet for this user | FR20a |
| POST | /grocery-lists/:id/ambiguities/:pairId/resolve | `{ decision: "merge" \| "separate", keepIngredientId?: uuid }` | `204` — writes a row to `ingredient_merge_decisions` for this user/pair; `keepIngredientId` is required when `decision = "merge"` and must be one of the pair's two ingredient ids (which name survives); the list's items are recombined accordingly | FR20b, FR20c |
| GET | /grocery-lists/:id/unit-conflicts | — | `200` `[UnitConflict]` — ingredients on this list currently split across a volume line and a weight line because no density is on file to merge them | FR20 (gap) |
| POST | /grocery-lists/:id/unit-conflicts/:ingredientId/resolve | `{ referenceUnit: string, referenceGrams: number, preferredUnit: string }` | `204` — a friendly density entry ("1 `referenceUnit` weighs `referenceGrams` grams"); `referenceUnit` must name a volume unit, `preferredUnit` a volume or weight unit (matched by name/abbreviation, same lookup as the manual-item form). Computes `grams_per_milliliter` and upserts `ingredient_densities` globally (shared across users, like seeded data), then immediately recombines this list's split lines for that ingredient into `preferredUnit` | FR20 (gap) |
| POST | /grocery-lists/:id/approve | — | `200` `GroceryList` — sets `status = 'approved'`, `approved_at = now()`; `409` if unresolved ambiguous pairs remain | FR20d |
| PATCH | /grocery-list-items/:id | `{ isChecked }` | `200` `GroceryListItem` | FR21 |
| POST | /grocery-lists/:id/items | `{ customName, quantity, unit }` | `201` `GroceryListItem` (is_manual = true) | FR22 |
| DELETE | /grocery-list-items/:id | — | `204` | FR22 (removing a manually-added item) |

**Implementation note for the resolve endpoint:** before inserting into `ingredient_merge_decisions`, the server must sort the pair so the lower UUID is `ingredient_a_id` and the higher is `ingredient_b_id`, matching the table's `check (ingredient_a_id < ingredient_b_id)` constraint. If the insert is attempted with the pair in the wrong order, Postgres rejects it outright rather than silently reordering — so the sort has to happen in application code before the write, not be treated as something the database handles for you.

`AmbiguousPair` shape:
```json
{
  "id": "uuid",
  "ingredientA": { "id": "uuid", "name": "olive oil" },
  "ingredientB": { "id": "uuid", "name": "extra virgin olive oil" }
}
```

`UnitConflict` shape:
```json
{
  "ingredientId": "uuid",
  "ingredientName": "milk"
}
```

`GroceryList` shape (response):
```json
{
  "id": "uuid",
  "generatedAt": "2026-09-06T12:00:00Z",
  "status": "unresolved | approved",
  "approvedAt": "2026-09-06T12:00:00Z | null",
  "stale": false,
  "autoRegenerate": false,
  "autoMerges": [{ "foldedIngredientId": "uuid", "foldedName": "large eggs", "keptName": "eggs", "source": "rules" }],
  "items": [
    {
      "id": "uuid",
      "ingredientName": "flour",
      "quantity": 3,
      "unit": "cup",
      "isChecked": false,
      "isManual": false,
      "quantityUpdatedSinceChecked": false
    }
  ]
}```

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

One round-trip regardless of how many slots/recipes are in the plan. Group the returned rows by `ingredient_id` (exact match only — this is the automatic merge, per FR19), convert quantities to a common base unit (via `conversion_to_base`, and via `grams_per_milliliter` for cross-type merges), sum, express the total in a unit a cook would recognise (weight in grams; volume in whichever of the ingredient's own volume units contributes most, or the user's preferred unit if one is set, never in milliliters unless a recipe used them), and only then apply the regenerate-merge rules below against existing `grocery_list_items` rows.

## Ambiguity detection

After the exact-match aggregation above produces the list's distinct ingredients, run a separate pass to catch likely-duplicate ingredients that *aren't* exact matches (e.g. "olive oil" vs. "extra virgin olive oil") — a name-similarity check (Postgres `pg_trgm` trigram similarity is a reasonable MVP approach) over the list's distinct ingredient names. For each candidate pair:

- Check `ingredient_merge_decisions` for an existing decision for this user and pair (sorted into (lower id, higher id) order to match the table's constraint before checking).
- If a decision exists, apply it silently — 'merge' recombines the two items' quantities into one line (converting units the same way exact matches do); 'separate' leaves them as-is and the pair is never surfaced again.
- If no decision exists yet, leave the items separate on the list but include the pair in the ambiguities response (`GET /grocery-lists/:id/ambiguities`) for the user to resolve.

This runs on every generate/regenerate, not just the first — new ingredients introduced by a plan edit get checked against existing merge decisions too, so a user who already said "yes, merge these" for a pair won't be asked again just because the plan changed.

**Choosing which name survives a merge:** unlike a stored 'separate' decision (nothing to combine), a 'merge' decision has to pick one of the two ingredient identities to keep going forward — `keepIngredientId` on the resolve request is that choice, stored on the decision row and reused silently on every future list containing the pair, the same way the decision itself is.

## Unit conflict resolution (the other half of FR20)

Ambiguity detection (above) catches two *distinct* ingredients that are probably the same thing. It doesn't catch the other FR20 case: *one* ingredient whose plan-derived lines split across a volume unit and a weight unit with no `ingredient_densities` row to convert between them (aggregateLines' separate-line fallback). Those lines sit on the list looking like two unrelated items with no ambiguity to resolve — until the user is offered a way to teach the app that ingredient's density.

`GET /grocery-lists/:id/unit-conflicts` surfaces exactly this: ingredients currently split across a volume line and a weight line on this list. The resolution (`POST .../unit-conflicts/:ingredientId/resolve`) asks for a density in the most approachable form available — "1 [volume unit] weighs [x] grams" — rather than a raw grams-per-milliliter figure, since no user should be expected to know or estimate that number directly. The server converts that into `grams_per_milliliter` and stores it (plus the chosen `preferredUnit`) in `ingredient_densities`, globally rather than per-user, matching the app's existing pattern of shared/seeded reference data — one user teaching the app "a cup of milk is about 240g" benefits every user's future lists, the same way a seeded density does. The current list's split lines for that ingredient are then immediately recombined into the chosen unit.

## Grocery list approval

A list starts `status = 'unresolved'`. It can only move to `'approved'` (via `POST /grocery-lists/:id/approve`) once `GET .../ambiguities` returns empty for that list — i.e. every flagged pair has been explicitly resolved as merge or separate. Editing the underlying plan and regenerating resets nothing by itself, but if regeneration introduces a *new* ambiguous pair with no stored decision, or a new unit conflict, an already-approved list's status reverts to `'unresolved'` until that new conflict is resolved too, because approval requires both kinds to be clear.

## Grocery list regeneration: merge strategy

`POST /plans/:id/grocery-list` never wholesale-replaces an existing list. It recomputes required quantities from the plan's current slots, then merges against the existing `grocery_list_items` rows as follows:

- **Manually-added items** (`is_manual = true`) are never touched by regeneration, checked or not — they aren't derived from the plan.
- **Plan-derived item still needed, quantity changed**: update `quantity` in place. `is_checked` is left as-is — a quantity change never un-checks something already checked. When an ingredient has a row in `ingredient_densities`, quantities in different unit types (e.g. cups and grams) are converted to a common unit before summing, rather than being treated as incompatible.
- **Newly-needed ingredient** (wasn't on the list before): insert a new row with `is_checked = false`.
- **Plan-derived item no longer needed by any recipe**:
  - if `is_checked = false` — delete the row (nothing was acted on, safe to remove).
  - if `is_checked = true` — do not delete it. Instead set `is_manual = true` on the existing row, leaving quantity/checked state untouched. It survives future regenerates as a detached, user-owned item.

Rule of thumb: a plan-derived row is only ever silently deleted if it's both no-longer-needed and unchecked. Anything the user has interacted with (checked it off, or added it manually) survives a regenerate.

## Automatic merging (verdicts)

`ingredient_pair_verdicts` records, per pair of ingredients, whether one grocery purchase satisfies both (`same`), not (`different`), or a person should decide (`unsure`). Today the only source is the rules: when a recipe save creates a new ingredient, every existing ingredient with the same `MatchKey` (lower-case, parentheses and a trailing prep clause removed, last word singular) gets a `same` verdict. `tablewise-api -backfill-identity` writes them for ingredients that already exist.

When a list is generated, after a person's own merge decisions are applied, the ingredients on the list that `same` verdicts connect are merged as whole groups, keeping the shorter name (fewer words, then fewer characters, then the lower id). A person's `keep separate` decision beats a verdict, and a group that contains a pair that must stay apart (a person's keep-separate or a `different` verdict) is left alone. Manual items are never merged. Each folded ingredient is recorded in `grocery_list_auto_merges` and returned as `autoMerges` (always an array; `source` is `rules` or `llm`, matching the verdict that caused the merge). Automatic merges never block approval.

`POST /grocery-lists/:id/auto-merges/:foldedIngredientId/undo` → `200` the regenerated list; `404` if that ingredient was not combined automatically on this list; `403` outside the household. It records `keep separate` for the two ingredients for every current member of the caller's household (decisions are stored per user), then regenerates. It does not cover a member who joins later.

## Grocery list staleness

`GET /plans/:planId/grocery-list` reports whether the list is out of date with its plan:

- `stale` — the plan needs something different from what the list was last generated for. Computed by comparing a fingerprint of the plan's ingredient requirements (recipe ingredient × slot, with units, servings, densities and preferred units) with the one stored when the list was generated. Moving a recipe to another day, or renaming an ingredient, does not change it; adding a recipe, changing servings, or editing a recipe's ingredients does.
- `autoRegenerate` — `stale`, the list was generated while the plan needed nothing, and it is not `approved`. Regenerating then cannot undo anything the user did, so the client calls `POST /plans/:planId/grocery-list` without asking. Manual items are kept, as for any regenerate.

`autoRegenerate` keys on the stored fingerprint of an empty plan and not on "the list has no plan items", because the latter cannot tell "nothing planned yet" from "the user removed every plan item on purpose". Both are `false` on the response to `POST`. For a list created before fingerprints existed, the first `GET` stores the current fingerprint and returns both `false` (treating a missing fingerprint as stale would put a banner on every existing list at deploy); this is the only write a `GET` performs and it publishes no event.

## URL import security (`POST /recipes/import`)

Fetching an arbitrary user-submitted URL from the server is an SSRF (server-side request forgery) risk, not just an abuse/cost concern — required before this endpoint is exposed publicly:

- **Block private/internal IP ranges** on the fetch target: loopback, link-local, and RFC1918 private ranges. Re-validate the resolved IP immediately before connecting, not only at initial input validation, to guard against DNS rebinding (a domain that resolves to a public IP at validation time but an internal one at fetch time).
- **Restrict to `http`/`https` schemes only** — reject `file://`, `ftp://`, and anything else.
- **Enforce a request timeout** (a few seconds) so a slow or hanging target can't tie up server resources.
- **Enforce a max response size** (a couple MB) before parsing, so an oversized page can't be used to exhaust memory.
- **One generic failure message for every fetch failure** (network error, timeout, non-2xx, disallowed scheme, blocked address, oversized response). If a blocked-address failure looked different from a timeout, comparing error messages would let a caller probe the server's internal network (an SSRF oracle). The one specific message, "no recipe found on that page", is safe because it only says the page loaded.
- **Blocked ranges** go beyond the standard library's classifiers: carrier-grade NAT (`100.64.0.0/10`, which some clouds use for instance metadata), "this network", IETF protocol assignments, benchmarking and reserved space (including the broadcast address). Link-local covers the `169.254.169.254` metadata endpoint, and IPv4-mapped IPv6 addresses are judged as their IPv4 form.
- **Per-user rate limit** (e.g. 20 imports/day) — this is the abuse/cost half, separate from the SSRF protections above and lower priority to implement first.

## Live events (household stream)

Server-Sent Events that tell a household's open clients "something changed, refetch." Events are invalidation signals only: they never carry list contents, and clients always refetch current state. Writes stay on the ordinary endpoints above.

| Method | Path | Body | Response | Notes |
|---|---|---|---|---|
| POST | /events/ticket | — | `200` `{ ticket: string }` | Authenticated. A random single-use ticket valid for 30 s. `EventSource` cannot send an `Authorization` header, so the stream authenticates with this instead |
| GET | /events?ticket=… | — | `200` `text/event-stream` | The ticket is the credential; `401` if it is unknown, already used, or expired. Scoped to the household the ticket's user belongs to when it is redeemed |

Every request may carry `X-Client-Id: <per-tab id, ≤ 64 bytes>`; it is echoed as `origin` on the events that request causes, so a tab can ignore the echo of its own edits.

Stream events (`event:` name → `data:` JSON):

| Event | Data | Meaning |
|---|---|---|
| `groceryList.changed` | `{ planId, origin }` | That plan's grocery list changed (item added/checked/removed, regenerated, approved, ambiguity or unit conflict resolved); refetch it |
| `groceryList.deleted` | `{ planId, origin }` | That plan's list was deleted; do **not** refetch (the load-or-generate path would recreate it) |
| `ping` | `{}` | Sent immediately on open (this flushes the response headers so the browser's `open` fires at once) and every 25 s. Lets the client detect a dead connection |

Streams close after about 30 minutes, when the user's household changes (`accept`/`leave`), or on disconnect; clients reconnect with a fresh ticket. Events to the same plan that arrive before a slow reader wakes are coalesced (the latest type wins; differing origins collapse to `""`).
