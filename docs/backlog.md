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
- **Add-recipe button on the planner's recipe picker** — while planning
  meals, let the user create a new recipe without leaving the planner
  (currently requires navigating away to `/recipes/new`).
- **Grams ↔ cups toggle on grocery list items** — a per-item, per-viewing
  display toggle to flip a merged line between its weight and volume form
  (using the ingredient's known density), without changing the stored
  `preferred_unit_id` from BUG-3/`ResolveUnitConflict`. Distinct from that
  one-time "which unit to keep" decision — this is "let me glance at it the
  other way for this trip" rather than a permanent default change. On hold
  until the user decides where it should live in the UI.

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

## Ingredient identity (spec already written, implementation on hold)

- Separate recipe display text from grocery-matching name — see
  `docs/superpowers/specs/2026-09-11-ingredient-raw-text.md`. Recipes should
  show their own ingredient text as entered; only the grocery list should
  use the parsed/canonical name. Holding on implementation until the parser
  approach (rules-based / LLM / hybrid) is decided.
