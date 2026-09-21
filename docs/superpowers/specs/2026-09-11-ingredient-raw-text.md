# Ingredient identity: separate recipe display text from grocery-matching name

Status: implemented 2026-09-20 (this schema seam only; the normalization follow-up below is still undecided)
Date: 2026-09-11

## Problem

`ingredients.name` currently serves two incompatible purposes at once: it's
documented as the "canonical ingredient name" used for grocery-list matching
(`docs/db-schema.md:48`), but in practice it's populated verbatim from
whatever a user types or a recipe import supplies (`POST /recipes` — "if
`ingredientId` is present ... reuse that ingredient; otherwise create a new
`ingredients` row from `ingredientName`", `docs/api-contract.md:29`).

`recipe_ingredients` has no free-text column of its own
(`docs/db-schema.md:76-84` — just `ingredient_id`, `quantity`, `unit_id`,
`display_order`). So a recipe's displayed ingredient line isn't independent
text at all; it's the joined `ingredients.name`. Whatever phrasing a recipe
uses *becomes* the canonical name.

This is why manual QA turned up pairs like "garlic clove" / "garlic cloves,
roasted" / "garlic cloves, sliced" / "garlic cloves, minced" as five separate
`ingredients` rows: each is recipe-specific prep text, not a distinct
grocery-store item, but nothing today distinguishes "what this recipe says"
from "what to match on." FR20a's similarity-flagging (`pg_trgm` over
`ingredients.name`) has to work around this by fuzzy-comparing full strings
including prep clauses, which is exactly the failure mode in the issue list —
some pairs are genuinely ambiguous (buttermilk/butter, olive oil variants)
and belong in that review queue; the garlic/pepper/salt-with-a-prep-clause
pairs aren't ambiguous at all, they're the same ingredient with recipe noise
attached, and should never have been distinct rows to begin with.

`ingredient-identity.md:3` already asserts "a recipe always displays exactly
what it says" — the schema doesn't yet support that claim, since there's
nothing for a recipe to display except the (unnormalized) ingredient name.

## Goals

- Give `recipe_ingredients` its own raw display text, independent of
  whatever `ingredients.name` ends up being, so a recipe's ingredient list
  always renders exactly as entered/imported — permanently, even if the
  linked `ingredients` row's canonical name later changes (e.g. via a merge
  decision, or future re-normalization).
- Keep `ingredients.name` as the single field FR20a's similarity check and
  exact-match grocery-list aggregation match on, so it can become a genuinely
  clean, grocery-facing name over time without touching recipe data.
- Preserve today's exact-match aggregation (FR19) and ambiguity-flagging
  (FR20a–FR20d) behavior unchanged — this is a data-model correction, not a
  matching-logic change.

## Non-goals

- **No normalization/parsing implementation here.** How a clean
  `ingredients.name` gets produced from raw input — rule-based stripping, an
  LLM call, a hybrid, or (for now) nothing at all — is an explicit follow-up
  decision, tracked separately. This change only creates the schema seam that
  makes that decision safe to defer: until a parser exists, `ingredients.name`
  keeps being set verbatim from the raw text, exactly as it works today, and
  nothing gets worse.
- **No backend job to re-normalize existing `ingredients` rows.** The
  ~17 pairs already flagged stay as they are until a parser exists and a
  backfill is run against them; this change doesn't touch existing data
  beyond the migration's own backfill (below).
- **No change to FR20a's similarity/merge logic itself** (`pg_trgm`, the
  `ingredient_merge_decisions` table, `keepIngredientId` resolution) — it
  keeps running exactly as documented in `api-contract.md`'s "Ambiguity
  detection" section.

## Schema change

Add a `raw_text` column to `recipe_ingredients`:

| column | type | notes |
|---|---|---|
| raw_text | text, not null | exactly what the recipe says for this line, e.g. "garlic cloves, roasted" — never rewritten by merge decisions or future re-normalization |

**Migration** (new golang-migrate pair in `backend/migrations/`):

```sql
-- up
ALTER TABLE recipe_ingredients ADD COLUMN raw_text text;

UPDATE recipe_ingredients ri
SET raw_text = i.name
FROM ingredients i
WHERE i.id = ri.ingredient_id;

ALTER TABLE recipe_ingredients ALTER COLUMN raw_text SET NOT NULL;
```

```sql
-- down
ALTER TABLE recipe_ingredients DROP COLUMN raw_text;
```

The backfill is a best-effort approximation, not a recovery of lost data —
the original as-typed text for existing rows was never stored anywhere, so
the current `ingredients.name` (whatever phrasing happened to win when that
row was first created) is the only thing available to seed it with. New
rows going forward get the real raw text at write time (below), so this
approximation only affects data that already exists at migration time.

## API contract change

`docs/api-contract.md:29`'s `POST /recipes` / `PUT /recipes/:id` request
shape is unchanged — `ingredients: [{ ingredientId?, ingredientName,
quantity, unit }]` still exists. What changes is what each field is used
for:

- `ingredientName` is now explicitly *raw display text* — stored verbatim
  into `recipe_ingredients.raw_text` on every write, regardless of whether
  `ingredientId` was supplied.
- If `ingredientId` is present (autocomplete-confirmed), it's used as-is; no
  change here.
- If `ingredientId` is absent, a new `ingredients` row is still created from
  `ingredientName` (unchanged for now, per Non-goals — this is where a
  parser would eventually intervene, but doesn't yet).

The `Recipe` response shape (`docs/api-contract.md:34-50`) changes what
`ingredients[].ingredientName` is sourced from: today it's the joined
`ingredients.name`; after this change it's `recipe_ingredients.raw_text`.
This is the part that actually delivers the goal — a recipe now always
renders what it says, even after `ingredients.name` diverges from it (via a
merge decision picking the other pair member's name, or a future
normalization pass).

Grocery-list generation (`docs/api-contract.md:133-149`) is unaffected — its
join query already selects `i.name` (`ingredients.name`), not any
recipe-line text, and continues to.

## Backend changes

- `backend/internal/.../recipes` handler (create/update): write
  `ingredientName` into `recipe_ingredients.raw_text` in addition to its
  existing `ingredients` lookup-or-create logic.
- Recipe read path (single recipe GET, and wherever `ingredients` arrays are
  assembled for the list/detail response): select `recipe_ingredients.raw_text`
  instead of `ingredients.name` for the `ingredientName` field.
- No change to the grocery-list generation query or FR20a ambiguity-detection
  query — both already operate on `ingredients.name` directly.

## Testing plan

- Migration test: apply up, confirm `raw_text` backfilled and NOT NULL;
  apply down, confirm column removed cleanly.
- Handler test: create a recipe with `ingredientName: "garlic cloves,
  roasted"` and no `ingredientId` — assert the response's
  `ingredients[0].ingredientName` is exactly that string, and that the
  underlying `ingredients` row created for it also currently has that same
  string as `name` (today's unchanged fallback behavior, per Non-goals).
- Handler test: create a recipe reusing an existing `ingredientId` whose
  canonical `ingredients.name` differs from the typed text (simulating a
  future post-normalization state) — assert the response still shows the
  raw text, not the canonical name, proving the two are now independent.
- Existing FR19/FR20a grocery-list generation and ambiguity-detection tests
  should require no changes — confirm they still pass unmodified.

## Follow-up (tracked separately, not this change)

Deciding how `ingredients.name` gets cleaned up at write time — rule-based
prep-word stripping, an LLM call (self-hosted or API), a hybrid of the two,
or continuing to do nothing until it matters more — is deferred. This spec
only makes that decision safe to defer by ensuring recipe display text and
grocery-matching identity are no longer the same field.

## Implementation notes (2026-09-20)

- Shipped as migration `000029_recipe_ingredients_raw_text`, exactly as written
  above (add nullable, backfill from `ingredients.name`, set `NOT NULL`). All 374
  dev lines backfilled and matched their ingredient names; the down migration
  was checked to remove the column cleanly.
- **A case the spec missed:** `ingredientId` may be sent with no
  `ingredientName`. The stored text then falls back to the linked ingredient's
  name, so `raw_text` is never empty.
- Only `insertIngredientLines` writes the column and only `loadIngredients`
  reads it; imports and updates go through the same path. Three grocery test
  helpers that insert `recipe_ingredients` directly now supply `raw_text`.
- Nothing visible changes today: the "did you mean X?" confirmation replaces the
  typed text with the canonical name, and a new ingredient is named from the
  typed text, so `raw_text` equals `ingredients.name` on every line.
- The migration is `NOT NULL`, so between the migration running and the new
  binary starting during a deploy, a recipe save by the old binary would fail
  (seconds). Accepted for a two-person deployment.

## Prerequisite for the normalization follow-up

**Done 2026-09-21:** the recipe response now returns each line's `ingredientId` (`recipe_ingredients.ingredient_id`) and the edit form sends it back for unedited lines; the "Using existing ingredient" note is shown only for a link confirmed in the current session, not for lines loaded with a saved id. What follows is the reasoning that made it necessary.

The recipe response does not return each line's `ingredientId`, and the edit
form reseeds its rows from that response, so saving an edited recipe re-resolves
every line **by its text**. That is harmless while text equals the canonical
name. Once canonical names are cleaned ("garlic cloves, minced" becomes
"garlic"), the line's text no longer matches the ingredient row, so an edit would
create a new noisy ingredient from the text and undo the cleanup. Before any
normalization ships: return `ingredientId` per line, and have the form send it
back for lines whose text was not edited (the ingredient row already shows a
"Using existing ingredient" note when an id is set, so that display needs a look).
