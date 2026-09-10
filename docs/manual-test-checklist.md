# Manual Test Checklist

Manual QA pass for catching bugs and UX issues, weighted toward the most
recently-touched areas (mobile planner, grocery-list error handling/quantity
drift, brand/contrast, keyboard accessibility). Test on both a desktop-width
browser window and a narrow one (or a real phone) — the planner has separate
desktop/mobile UIs that swap at 768px.

## Auth (Signup/Login)
- [ ] Sign up with a new email/password → lands in-app, session persists on refresh
- [ ] Signup with an already-used email → clear error message, not a raw API error
- [ ] Invalid input (empty password, malformed email) → validation fires before request
- [ ] Log out, hit a protected route (e.g. `/planner`) directly by URL → redirected to login
- [ ] Log in with wrong password → error shown, form not silently cleared

## Recipes
- [ ] Create a recipe with mixed-unit ingredients (volume + weight) and steps → saves, appears in list
- [ ] Edit an existing recipe's ingredient quantity → reflects in an already-planned week using it
- [ ] Save a recipe with no title / no ingredients → validation blocks it
- [ ] Delete a recipe assigned to a planner slot → check what happens to the slot
- [ ] Search/filter recipe list with no matches → clean "no results" state, not a stuck spinner

## Weekly Planner — Desktop (≥769px)
- [ ] Assign a recipe via drag-and-drop
- [ ] Assign a recipe via keyboard-only path (select recipe, Tab to slot's Add button, Enter) — no mouse
- [ ] Change servings multiplier (0, negative, decimal, very large) → sane clamping/validation
- [ ] Remove a slot, navigate Previous → Next → back → removal persisted
- [ ] Assign multiple recipes to same slot → ordering stays stable on reload

## Weekly Planner — Mobile (≤768px)
- [ ] Resize across 768px breakpoint mid-plan-load → no odd state reset/re-fetch
- [ ] Tap "+ Add" on a slot → bottom sheet scoped to correct day/meal, pick a recipe, sheet closes and slot updates
- [ ] Open bottom sheet, dismiss without picking → no slot accidentally assigned
- [ ] Open two different slots' sheets in quick succession → second sheet scoped to second slot, not stale
- [ ] Long recipe title → mobile slot row doesn't overflow/clip
- [ ] Test on a real iOS/Android browser → check safe-area/scroll-lock issues

## Grocery List — generation & recent fixes
- [ ] Generate list for a plan with overlapping ingredients (e.g. two recipes use "onion") → quantities merge correctly
- [ ] Quantity drift: check off an item, edit the recipe/plan so quantity changes, reload → "updated" badge appears; confirm unchecking/regenerating behaves sensibly
- [ ] Error surfacing: simulate a backend failure, try toggle/remove/add-manual/resolve-ambiguity/resolve-unit-conflict/approve → each shows a visible error, not a silent no-op
- [ ] Ambiguity prompt (similar ingredient names) → test merge as A, merge as B, keep separate; reload confirms it stuck
- [ ] Unit conflict form → edge values (0, negative, non-numeric, huge) blocked; good save resolves and removes from conflict list
- [ ] Approve while conflicts remain → blocked with clear message, button actually disabled
- [ ] Add then remove a manual item → gone, doesn't reappear via unrelated reloads
- [ ] Regenerate list after checking off items → confirm checked-state behavior (preserved/reset/merged) matches expectations

## Landing Page & Visual/Brand
- [ ] Landing page logged-out → CTA leads to signup
- [ ] Olive/moss brand color contrast in bright conditions / dark mode if present
- [ ] Landing page layout across mobile/tablet/desktop breakpoints

## Cross-cutting
- [ ] Refresh mid-flow (mid-bottom-sheet, mid-form) → no crash, reasonable recovery
- [ ] Browser back/forward through planner → grocery list → recipe detail → no stale state/duplicate requests
- [ ] Full keyboard-only pass through the whole app (Tab/Enter/Escape only)
- [ ] Throttle to slow network (3G) → every async action shows a loading state, not frozen
