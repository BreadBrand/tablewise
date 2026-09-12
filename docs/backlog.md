# Tablewise — Near-Term Feature Backlog

Small, mostly-scoped feature requests raised during manual testing —
distinct from `docs/roadmap.md`, which holds bigger post-MVP ideas that
aren't scoped yet. Nothing here has an implementation plan yet; this is a
holding place so requests don't get lost before they're picked up.

## Open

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
- **Decide how recipe ingredient units should handle the unbounded cooking
  vocabulary** (surfaced by BUG-5, see `docs/bugs.md`) — every "unknown
  unit" error so far (cups/tbsp spelling in BUG-1, now "slice") has been
  fixed by either adding tolerance or seeding one more unit, but cooking
  vocabulary is open-ended (clove, can, stick, sprig, pinch, bunch, head,
  ...) and a new migration per term isn't sustainable. Two options worth
  deciding between: (a) auto-create a new count-type unit on the fly when
  `IngredientRow`'s free-text unit doesn't match anything, the same way an
  unrecognized *ingredient name* already auto-creates a new `ingredients`
  row instead of erroring; (b) keep units as a closed, curated list (a
  dropdown like BUG-1's, not free text) and accept that new terms require a
  deliberate add. Related: `aggregate.go`'s same-unit-type collapsing
  doesn't distinguish between different count units — two different count
  units for the same ingredient (e.g. "slice" and "piece") would
  incorrectly sum together 1:1 as if interchangeable, which never mattered
  while "piece" was the only count unit that existed.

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

## Ingredient identity (spec already written, implementation on hold)

- Separate recipe display text from grocery-matching name — see
  `docs/superpowers/specs/2026-09-11-ingredient-raw-text.md`. Recipes should
  show their own ingredient text as entered; only the grocery list should
  use the parsed/canonical name. Holding on implementation until the parser
  approach (rules-based / LLM / hybrid) is decided.
