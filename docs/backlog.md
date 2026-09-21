# Tablewise — Near-Term Feature Backlog

Small, mostly-scoped feature requests raised during manual testing —
distinct from `docs/roadmap.md`, which holds bigger post-MVP ideas that
aren't scoped yet. Nothing here has an implementation plan yet; this is a
holding place so requests don't get lost before they're picked up.

## Open

- **Rate limit on recipe URL import** — a per-user limit (e.g. 20/day) on
  `POST /recipes/import`, per `docs/api-contract.md`'s "URL import
  security" section. Distinct from that section's SSRF protections (which
  are mandatory and already shipped with FR9/FR10) — this is the
  abuse/cost half: without it, nothing stops a user (or bot) from
  hammering the endpoint and running up outbound-fetch load/cost. Low risk
  during the beta/founding-user phase; pick up once registration opens
  more broadly.
- **Grams ↔ cups toggle on grocery list items** — a per-item, per-viewing
  display toggle to flip a merged line between its weight and volume form
  (using the ingredient's known density), without changing the stored
  `preferred_unit_id` from BUG-3/`ResolveUnitConflict`. Distinct from that
  one-time "which unit to keep" decision — this is "let me glance at it the
  other way for this trip" rather than a permanent default change. On hold
  until the user decides where it should live in the UI.
- **Favorites section on the planner's recipe picker** — a pinned
  subsection that doesn't scroll away with the rest of the list, for
  recipes a user reaches for often. The user moves a recipe there (drag, or
  some other explicit action) and it stays until removed, rather than
  having to search/scroll for it every time. Needs a design decision before
  implementation: favoriting is inherently per-user (unlike a recipe's
  `owner_user_id`/`source_type`, which don't distinguish "whose favorite
  list is this"), so it likely needs its own table (e.g.
  `recipe_favorites(user_id, recipe_id)`) rather than a column on
  `recipes` — a starter recipe or another user's recipe should be
  favoritable too, without implying ownership. Also needs the
  add-to-favorites interaction defined (drag onto the section, a star
  toggle, both) and how it composes with the picker's existing
  search/meal-type filters (do favorites stay pinned above filtered
  results, or only show unfiltered?).
- **Household-level merge decisions** — `ingredient_merge_decisions` are
  stored per user (`applyExistingMergeDecisions` filters on `user_id`), so in
  a two-person household whoever's device triggers a regeneration decides
  which "same ingredient" answers apply, and the other member's answers are
  ignored. Key them to the household instead. Needs a migration and a rule
  for existing per-user rows where the two members decided differently.
  **Priority: low** *(assessed 2026-09-20)*. The visible effect is smaller than
  it sounds: a merge or split applies to the shared list at once, and it only
  changes back if the *other* member regenerates while holding a different
  answer for that pair, which needs a disagreement (rare) and costs at most an
  extra line. The everyday effect is asymmetry, where whoever has not answered
  a pair sees it unmerged and is asked again, and that barely shows while one
  person does nearly all the planning. Revisit when both members regularly
  regenerate lists, or before registration opens to other households (couples
  and families will hit it). Options weighed: (A) household-owned decisions, a
  `household_id` column with `user_id` kept as "decided by", one row per
  household per pair (recommended: one source of truth, easiest to test;
  needs a migration and backfill); (B) read decisions across all current
  members and let the newest per pair win, with no migration (safest rollout,
  subtler rule); (C) global decisions like densities (biggest cut in prompts,
  but some choices are subjective, and it may be throwaway work if the
  ingredient-identity parser lands). Decisions still to make: which answer
  wins when members disagree while converting existing data (suggested:
  "separate", since a wrong merge hides an ingredient and a wrong split only
  adds a line), and whether decisions stay with the household when someone
  leaves or joins (suggested: yes). *Note (2026-09-21):* the planned LLM judge (see
  Ingredient identity below) should store its verdicts per household from the start,
  which would settle option A for those decisions.
- **Remember plan items the user removed on purpose** — regenerating a list
  brings back plan-derived items the user deleted from it. That is why the
  automatic fill-in (see Done: list staleness) is limited to lists made on an
  empty plan. A soft-delete, or a per-list dismissals table, would let
  regenerate skip them, and would allow automatic regeneration for every
  stale list.
- **Separate database for `go test`** — tests run against the same database
  as the dev server and leave throwaway users behind (about 900 in the dev
  database at last count, next to the one real account). Point tests at their
  own database, or roll each test back, so real dev data can never be
  touched.
- **Resetting a week's plan should clear its grocery list too** — *(raised
  2026-09-20; revises the choice recorded under Done, "Reset plan button")*.
  Today "Reset plan" clears the plan's slots and leaves the grocery list
  alone, so the recipes' ingredients stay on the list until Regenerate is
  pressed (the list only shows the "plan changed" banner). The intent is that
  a reset clears the list as well. **Open question, decide later: do the items
  added by hand survive?** The current lean is to keep them: someone who wants
  the whole list gone can already use Delete list, so a reset, which is about
  the plan, should not also throw away staples they typed in. Options:
  1. Delete the whole list (manual items included).
  2. Clear only the plan-derived items and keep the manual ones. The existing
     regenerate rules already do exactly this against an emptied plan:
     unchecked plan items are removed, and checked ones are detached and kept
     as manual. It would also leave the list ready for the automatic fill-in
     when the week is planned again, since its stored fingerprint would be the
     empty plan's (unless the list had been approved).
  3. Leave it as it is now.
  Whichever is chosen, the reset dialog should say what happens to the list;
  its current text only mentions the recipes. See `PlannerPage`
  (`handleResetWeek`, `handleConfirmReset`) and `Service.ResetWeek`.
- **The edit-recipe flow has no way back** — *(raised 2026-09-20)*. Clicking
  Edit on a recipe opens the form as a separate page
  (`/recipes/:id/edit`, `RecipeFormPage`) with no link back to the recipe, so
  the only way out is the browser's back button. Two directions, undecided:
  - **Breadcrumb** (Recipes › Chicken Francese › Edit): small, keeps a URL for
    each view, behaves the same on a phone and on desktop.
  - **Edit form in a modal on the recipe page:** you never leave the recipe,
    and the pieces exist (`RecipeForm` is shared, and `Modal` is how "+ New
    recipe" already works from the planner). A long form in a dialog needs
    thought on a phone (a full-height sheet?) and for what happens to unsaved
    changes when it is closed.
  They could also be combined. Either way, Save and Cancel should return to
  the recipe.

## Done

- **Delete grocery list button** on the grocery list view. Added
  `DELETE /grocery-lists/:id` (`Service.DeleteList`, cascades to
  `grocery_list_items`) and a "Delete list" button next to Regenerate;
  confirms before deleting, then navigates back to `/planner` so
  `loadOrGenerateGroceryList` doesn't immediately regenerate a fresh list on
  the same route.
- **Reset plan button** on the planner. Added `DELETE /plans/:id/slots`
  (`Service.ResetWeek`, clears every `plan_slots` row for the plan without
  deleting the `weekly_plans` row itself) and a "Reset plan" button next to
  the grocery-list link, shown only when the plan has slots; confirms before
  clearing. A grocery list already generated for that plan is left alone —
  the next Generate/regenerate naturally clears or detaches its lines via
  the existing regenerate-diff rules, so no special handling was needed.
- **Drag a recipe from one plan slot to another (desktop)** — e.g. move a
  recipe already placed on Monday to Saturday by dragging it directly,
  instead of deleting it from Monday and re-dragging it from the picker.
  Added `PUT /plans/:id/slots/:slotId/move` (`Service.MoveSlot`, deliberately
  separate from `UpdateSlotServings`/FR15's contract since they're different
  user actions) and a `SLOT_DRAG_MIME` drag payload distinct from
  `RECIPE_DRAG_MIME` (a fresh assignment from the picker) so `PlanSlotCell`'s
  existing drop target can tell the two apart. Each placed slot is now
  `draggable`; dropping it on a different cell moves it there, appending to
  the end of that cell's slots.
- **Add-recipe button on the planner's recipe picker**, opening an in-page
  modal rather than navigating away (chosen over a new-tab or plain-link
  approach so the planner grid is never left). Extracted the form itself
  into `components/RecipeForm.tsx` (used by both `RecipeFormPage` and this
  modal) and added a generic `components/Modal.tsx` — the desktop
  counterpart to `BottomSheet`, same backdrop/Escape/close-button
  interaction logic, centered instead of bottom-anchored. On save, the
  modal closes and the new recipe is auto-selected in the picker
  (`onSelect`), ready to drag/assign immediately — no need to search for it
  afterward.
- **Recipe ingredient units now auto-create instead of hard-erroring**
  (BUG-5, see `docs/bugs.md`) — cooking vocabulary is open-ended, so an
  unrecognized unit on `IngredientRow` now creates a new count-type unit on
  the fly, the same way an unrecognized ingredient name already does,
  rather than requiring every term to be pre-seeded. Paired with a fix to
  `aggregate.go` so two different count units for the same ingredient
  (e.g. "slice" and "piece") stay separate lines instead of incorrectly
  summing together.

- **Live grocery-list sync between household members** (PR #1, deployed and
  verified on two phones and through Cloudflare Tunnel + Caddy) — a change on
  one phone appears on the other within a second or two, highlighted, with an
  "added" / "removed" toast; deleting a list sends the other device back to
  the planner. Server-sent events (`GET /api/v1/events`, single-use ticket
  from `POST /api/v1/events/ticket`) fed by an in-memory hub, so the backend
  must stay a single process. Design:
  `docs/superpowers/specs/2026-09-19-grocery-live-sync-design.md`. Shipped
  with a permissions fix: the list-level endpoints (add item, delete,
  approve, ambiguities, unit conflicts) compared against the plan's creator,
  so a household member who did not create the plan got a 403; they now check
  the household.
- **Grocery list stays in step with the plan** (PR #2) — a list made while the
  week was empty (to add staples) used to ignore recipes planned afterwards
  until Regenerate was pressed, and Delete list was the only other way out
  (which also deleted the manual items). `grocery_lists.plan_hash` stores a
  fingerprint of what the plan needed; `GET` reports `stale` and
  `autoRegenerate`. A list made on an empty plan fills itself in on the next
  visit and keeps its manual items; any other stale list shows an "Update
  from plan" banner. Design:
  `docs/superpowers/specs/2026-09-20-grocery-list-staleness-design.md`.
- **Planner pinned to the window on desktop** (PR #3) — only the recipe list
  and the week grid scroll, each inside its own panel; the page itself no
  longer does. The mobile planner is unchanged.
- **Merged volume quantities in the recipes' own unit** (PR #4, BUG-4 in
  `docs/bugs.md`) — mixed volume/weight and multi-volume ingredients showed in
  milliliters ("4.93 milliliters baking soda"); they now show in the volume
  unit the recipes used most ("1 teaspoon"). Lists generated earlier keep
  their milliliter lines until Regenerate is pressed.
- **Ingredient-line pluralization** (PR #5) — "tblss", "eachs" and "pinchs"
  came from adding an "s" to every unit. Now a suffix rule; the compact
  `tbls` unit name was kept on purpose.
- **Move a recipe between plan slots on mobile** — each placed recipe on the
  phone planner has a "Move" button that opens a bottom sheet (same pattern as
  "+ Add") showing the week as a 7-day x 4-meal grid. The recipe's current cell
  is disabled and every cell shows how many recipes are already there; one tap
  moves the recipe (appended to the end of the destination cell, as on desktop)
  and a toast says where it went, e.g. "Moved Chili to Tue lunch", shown only
  once the server has accepted the move. Chosen over tapping "Move here" on
  each of 28 meal groups, which means scrolling the whole week on a phone.
  Frontend only: `SlotMoveGrid`, reusing `PUT /plans/:id/slots/:slotId/move`.
  A move does not change the grocery-list staleness fingerprint, so it raises
  no banner.
- **In-app confirmation dialog instead of the browser's `confirm()`** — delete
  recipe, reset plan and delete grocery list now ask through a shared
  `ConfirmDialog` (built on `Modal`, with a new `narrow` width) rather than the
  native browser dialog. The confirm button names the action ("Delete recipe",
  "Clear plan", "Delete list"), focus starts on Cancel so a stray Enter cannot
  destroy anything, and Escape, the backdrop and the × all cancel. The
  delete-list dialog warns that items added by hand are deleted with the list,
  which the old one-line prompt did not say. Frontend only; no native
  `confirm()` calls remain in the app.
- **Recipe lines keep their own text** (ingredient identity, part A) —
  `recipe_ingredients.raw_text` stores exactly what a recipe says for each
  ingredient line, independent of `ingredients.name`, which grocery matching
  uses. Nothing changes on screen today (the two are equal on every line), but
  a later cleanup of ingredient names can no longer change what a recipe
  displays. Migration 29 backfilled all lines; a linked ingredient sent with no
  typed text falls back to the ingredient's name so the text is never empty.
  Spec: `docs/superpowers/specs/2026-09-11-ingredient-raw-text.md`.
- **Recipe lines carry their ingredient link through an edit** (ingredient
  identity, prerequisite for cleaning ingredient names) — the recipe response now
  returns each line's `ingredientId` and the edit form sends it back for lines whose
  text was not changed, so re-saving a recipe no longer re-resolves each line by its
  text. Invisible today (the text equals the canonical name); it is what stops a
  later cleanup of ingredient names from being undone by editing a recipe. The
  "Using existing ingredient" note is now shown only for a link confirmed in the
  current session.

## Ingredient identity

- **Part A, the schema seam: done** (see Done). A recipe now keeps its own line
  text, independent of the ingredient name grocery matching uses.
- **Part B, cleaning the matching name: direction chosen 2026-09-21** (evidence,
  numbers and the exact prompts are in
  `docs/ingredient-identity-experiment.md`). Simple rules for prep clauses in Go
  (cut at the first comma, with a guard for commas inside names), then an LLM
  **pairwise judge** on the pairs that remain ("would one grocery purchase satisfy
  both lines?": same, different, or unsure), cached per pair, with a person only on
  "unsure" and every automatic merge shown with an undo. **No Python service.** On
  the dev data the judge settled 61 of 73 recorded pairs and handed back 12 (kosher
  versus table salt, low-sodium stock, alternatives) for a person; prep clauses
  need no model at all. **Not yet specced or built.** Needs: an Anthropic API key
  with its own billing (a subscription cannot power a deployed app); each recipe
  line's `ingredientId` returned and sent back by the edit form (see the spec's
  "Prerequisite for the normalization follow-up"); a decision on where and when the
  judge runs (at list generation, for the pairs flagged on that list) and what the
  list shows while waiting; and per-household storage of its verdicts (see
  "Household-level merge decisions" above). Guardrails: never auto-merge lines that
  offer alternatives, record whether a model or a person decided, and let a person's
  decision always override.
