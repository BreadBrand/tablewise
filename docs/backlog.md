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
- **Move a recipe between plan slots on mobile** — *(up next)* same intent as
  the desktop drag now shipped below, but touch-friendly (tap a placed
  recipe, then tap the destination slot), since drag-and-drop doesn't
  translate well to mobile.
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

## Ingredient identity (spec already written, implementation on hold)

- Separate recipe display text from grocery-matching name — see
  `docs/superpowers/specs/2026-09-11-ingredient-raw-text.md`. Recipes should
  show their own ingredient text as entered; only the grocery list should
  use the parsed/canonical name. Holding on implementation until the parser
  approach (rules-based / LLM / hybrid) is decided.
