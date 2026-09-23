# Ingredient identity part B: rules and an LLM pairwise judge

Status: phase 1 implemented and deployed; phase 2 (the judge) design settled 2026-09-22, implementation plan next
Date: 2026-09-21
Evidence: `docs/ingredient-identity-experiment.md` (results, corrected key, prompts)
Builds on: part A (`recipe_ingredients.raw_text`) and the ingredient-id round trip, both shipped.

## Goal

Stop asking people "are these the same ingredient?" about pairs the app can settle safely, without
ever silently hiding an ingredient someone would forget to buy. Prep-clause variants ("garlic cloves,
minced" and "…, roasted") are settled by deterministic rules; the remaining similar pairs are judged
by an LLM asking "would one grocery purchase satisfy both lines?"; a person is asked only when the
model is unsure. Every automatic merge is visible and undoable, and a person's answer always wins.

## What the experiment showed (on the dev data)

- Cutting a prep clause at the comma recovered all 21 prep-clause merges with no model.
- As a pairwise judge, Claude Sonnet 5 settled 61 of 73 recorded pairs and returned "unsure" on 12
  (kosher versus table salt, low-sodium stock, alternatives). Its 6 disagreements with the recorded
  answers were all recorded mistakes, since corrected. Partly circular; 73 pairs, one household.
- A naive comma cut misfires on names where a comma is part of the name ("boneless, skinless
  chicken breasts" becomes "boneless").

## Decisions made

1. **When the judge runs:** in the background when a new ingredient is created, with a fallback at list
   time (a pair without a verdict asks a person, as today).
2. **What a verdict does:** "same" and "different" are applied automatically; every automatic merge
   is shown with an Undo; "unsure" asks a person.
3. **Data model:** one table of pair verdicts written by rules and the LLM; a person's decision (the
   existing `ingredient_merge_decisions`) always overrides. No existing data is rewritten.
4. **No Python service.** Rules in Go; the judge is an API call.

## Data model

Two new tables (migration adds only these; nothing existing changes).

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
  CHECK (ingredient_a_id < ingredient_b_id)          -- same ordering rule as ingredient_merge_decisions
);

CREATE TABLE grocery_list_auto_merges (
  grocery_list_id      uuid NOT NULL REFERENCES grocery_lists(id) ON DELETE CASCADE,
  folded_ingredient_id uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  kept_ingredient_id   uuid NOT NULL REFERENCES ingredients(id) ON DELETE CASCADE,
  source               text NOT NULL CHECK (source IN ('rules', 'llm')),
  PRIMARY KEY (grocery_list_id, folded_ingredient_id)
);
```

- **Verdicts are global**, not per person or household: a verdict about two names is a fact about the
  names, like a density, so each pair is judged once for everyone.
- A row from `rules` is never overwritten by the LLM. An `llm` row may be replaced when re-judged
  (a newer `prompt_version` or model). "unsure" is stored so the pair is not re-judged needlessly,
  and it means "ask a person".
- `grocery_list_auto_merges` exists only so a list can say what it combined after the merged line is
  gone. It is rebuilt on every generation.

**Settling a pair on a list, in order:** (1) a person's decision in `ingredient_merge_decisions` for
this user; (2) a stored `same` or `different` verdict; (3) otherwise, or on `unsure`, a prompt.

## Rules

A pure Go function `matchKey(name) string`. Two names with the same key get a `same` verdict from
source `rules`.

1. Lowercase, collapse whitespace, remove parenthetical text.
2. Cut a trailing prep clause **only if every word after the first comma is an ordinary prep or filler
   word** ("minced", "divided, as needed", "plus more for serving", "grated or minced"). If any word is
   not on the list, leave the name whole and let the judge see it. This is what keeps "boneless,
   skinless chicken breasts" intact.
3. Singularize the last word, conservatively (an exceptions list for words like "hummus", "molasses").
4. Names containing " or " are alternatives ("butter or oil"). Their key keeps the "or", so they equal
   only each other and are never auto-merged with a single ingredient.

Deterministic, idempotent, no network. The exact word lists are fixed in the implementation plan and
tested against a fixture of representative real names.

## Producing verdicts (background)

**Trigger.** After a recipe save or import commits, every ingredient that was newly created (not
reused) is queued for judging. (In phase 1 the rules step runs inline in the recipe-save transaction,
since it is cheap and deterministic; the queue arrives with the judge in phase 2.) All new ingredients from one save are one job.

**For each new ingredient N:**
1. *Rules:* compute N's key and compare it with the key of every existing ingredient (a full pass over
   the catalogue, not limited to lookalikes). Equal key: store `same` (source `rules`).
2. *Judge:* the candidates are existing ingredients with `pg_trgm` similarity to N above 0.4 (the same
   cutoff as today's prompts) that have no verdict with N yet. One API call carries all of N's
   candidate pairs (at most 40 per call); each returned verdict is stored (source `llm`). No
   candidates, no call.

**Execution.** In-process, on a small in-memory queue with one worker, a timeout and one retry. It
never blocks the request. If a job fails or the server restarts, no verdict is stored and the pair
falls back to a person, as today. There is no automatic re-queue when a list is built -- an operator
re-runs `tablewise-api -backfill-identity` periodically to judge any pairs that were missed (a queue
failure, a restart mid-batch, a `401` pause, or a tripped daily cap). This is a known, accepted gap:
the fallback is always safe (a person is asked), just not self-healing without that manual step.

**Backfill.** A one-time flag on the server binary (`tablewise-api -backfill-identity` for the rules; the judge is added to it in phase 2) applies the rules to the existing
catalogue and judges the existing similar pairs (about 160 today, a handful of calls). It also
re-judges `llm` rows with an older `prompt_version`. Run deliberately, once, after deploy.

**A verdict that arrives after a list exists.** After storing verdicts, the job applies them to every
list that already contains both ingredients (the same merge step generation uses), rebuilds that
list's auto-merge record, and publishes the existing `groceryList.changed` event, so an open list
updates by itself.

## On a grocery list

**Generation.** `applyExistingMergeDecisions` is extended. The candidate pairs are the non-manual
ingredient pairs on the list that have a stored verdict or whose names are similar (trigram above
0.4, as today); each is settled in the order above. Pairs settled by a verdict no longer appear as
prompts. `same` pairs form groups (connected components) that are
merged as a whole with `mergeItemsForIngredients` (which already takes a list of ingredients), so the
result does not depend on pair order. A group that contains a `different` (a person's or a verdict)
is not merged automatically and a person is asked about it.

**Which name survives:** the ingredient with the shorter name (fewer words, then fewer characters,
then the lower id): "eggs" over "large eggs", "garlic cloves" over "garlic cloves, minced". Units and
densities merge exactly as they do for a person's merge today.

**Showing it.** The list response gains `autoMerges: [{foldedIngredientId, foldedName, keptName,
source}]`. The page shows a "Combined automatically" section, one line per folded name, with an Undo.
`GET .../ambiguities` items gain an optional `hint` (the judge's reason) shown under the question.

**Undo.** `POST /grocery-lists/:id/auto-merges/:foldedIngredientId/undo` records a person's `separate`
decision for the (folded, kept) pair, for the user and for every other current member of their
household (see "Known limitation"), then regenerates the list. Manual and checked items are handled
by the existing regenerate rules.

**Approve.** Only unresolved prompts block Approve, as now. Automatic merges do not.

## LLM integration

- **Package `internal/judge`** with one interface, `JudgePairs(ctx, []Pair) ([]Verdict, error)`. The
  real implementation calls the Anthropic Messages API. Tests use a fake.
- **Prompt:** the pairwise-judge prompt from the experiment (`docs/ingredient-identity-experiment.md`,
  Appendix B), as a constant with `PromptVersion = 1`. The two sides of each pair are shuffled per
  call.
- **Reply handling is strict:** a list with one entry per pair, each verdict in the fixed set.
  Anything malformed, missing or unrecognized is "no verdict" for that pair (the fallback is a
  person). Nothing crashes.
- **Model:** Claude Sonnet 5, pinned, overridable by `JUDGE_MODEL`.
- **Configuration (environment, loaded in `config.Load`):** `ANTHROPIC_API_KEY` (turns the judge on),
  `JUDGE_ENABLED=false` (kill switch, wins over a key), `JUDGE_MODEL`, `JUDGE_DAILY_CALL_LIMIT`.
- **Failures** (each falls back to a person being asked):
  - no key or disabled: rules still run, prompts as today;
  - `401`: log one plain error, pause calls for an hour, and show "Automatic merging: off (key
    rejected)" on the Settings page via `GET /api/v1/judge/status` (`{enabled, healthy, message}`);
  - `429`, `5xx` or timeout: one retry with a delay, then give up on that batch (the pair stays
    unjudged and falls back to a person, healed later by a manual `-backfill-identity` run, not by
    an automatic re-queue -- see "Producing verdicts (background)");
  - daily limit reached: log, stop until the next day.
- **Privacy:** only ingredient names are sent, never recipes, people or accounts.
- **Cost:** the experiment needed 2 calls for 73 pairs; a typical recipe save is at most about one
  call. The daily limit bounds the worst case.
- **Logging:** each batch logs its size, model, prompt version, duration and verdict counts.

## Testing

- **Rules:** table-driven over a fixture of representative names (the garlic variants, "boneless,
  skinless chicken breasts" and "butter or oil" unchanged, plural handling); idempotence.
- **Store and precedence** (real database): person beats verdict beats prompt; group merging; a group
  containing a `different` is left for a person; the shorter-name rule; the auto-merge record is
  rebuilt; undo overrides and regenerates; the approve gate ignores automatic merges.
- **Judge client** (local stand-in server): malformed replies, `401` pause, retry, daily cap.
- **Pipeline** (fake judge): a new ingredient runs the rules and calls the judge only for similar
  unjudged candidates; failures store nothing; a late verdict reaches an open list and publishes the
  event.
- **Frontend:** "Combined automatically" with Undo, the hint under a prompt, the Settings status line.
- **Model quality cannot be unit-tested.** Tests check wiring with canned replies; the automatic merges
  are reviewed by hand a few weeks after launch (73 pairs from one household is thin evidence).
- Add sections to `docs/manual-test-checklist.md`.

## Phases and rollout

Each phase gets its own implementation plan; phase 1 ships and is useful on its own.

1. **Phase 1, no API key needed:** the tables, `matchKey`, list-time application of rules verdicts,
   "Combined automatically" with Undo, and a rules backfill. Removes all prep-clause prompts by
   itself.
2. **Phase 2, needs the key:** `internal/judge`, the background pipeline, applying late verdicts,
   prompt hints, the Settings status line, and the judge backfill command.
3. **Rollout:** deploy phase 1; then deploy phase 2 with the production key already in gizmo's `.env`,
   run the backfill once, and watch the first automatic merges. The kill switch is there if anything
   looks wrong. The migration only adds tables.

## Known limitation

A person's decisions are stored per user today. So an Undo by one member is ignored when the other
regenerates unless it is also recorded for them. For now Undo writes the `separate` decision for every
current member of the household, which needs no schema change but does not cover a member who joins
later. The backlog item "household-level merge decisions" fixes this properly and is unaffected by this
design.

## Out of scope

Household-level person decisions; renaming or merging ingredient rows; any change to what a recipe
displays; a screen for reviewing verdicts (a query is enough); USDA matching.

## Phase 2 decisions (settled 2026-09-22)

The prep/filler word lists and singularization exceptions were already settled in phase 1
(`internal/identity/matchkey.go`). What remained for phase 2:

- **HTTP client, not the official SDK.** A plain `net/http` + `encoding/json` client, matching the
  project's current dependency-light `go.mod` (no HTTP/SDK library today). One JSON request/response
  is little enough surface that a hand-rolled client is simpler than adding a dependency. Tests use a
  fake `Judge` interface plus an `httptest.Server` stand-in for the HTTP client itself.
- **`JUDGE_DAILY_CALL_LIMIT` defaults to 200.** The experiment needed ~2 calls for 73 pairs and a
  typical recipe save is about one call; 200/day covers heavy single-household use (a big backfill
  re-run, an unusually active day) while still bounding a runaway loop or bug.
- **Undo stays scoped to one folded line per call.** No new endpoint shape or `groupId`. If a verdict
  auto-merges several ingredients into one group, undoing one line leaves the rest merged; a person
  can undo each line individually. Keeps the existing `POST .../auto-merges/:foldedIngredientId/undo`
  shape unchanged from phase 1.
- **Backfill stays one flag.** `-backfill-identity` gains the judge step (existing similar pairs with
  no verdict, and re-judging `llm` rows with an older `prompt_version`) rather than a second flag.
- **Settings status line reuses the existing Settings page pattern**, not a new screen: "Automatic
  merging: on" / "off (key rejected)" / "off (disabled)", sourced from `GET /api/v1/judge/status`.
- **Hint wording:** the `unsure` verdict's own `reason` (a few words from the model, e.g. "often
  swapped; a person should decide"), shown as small italic text under the existing prompt question.
  No separate copywriting — the model's reason is user-facing as-is.
