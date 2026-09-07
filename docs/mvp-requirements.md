# Tablewise — MVP Requirements

Derived from `tablewise-mvp-spec.md`. Functional requirements are grouped by feature area; each is written as a testable statement. Non-functional requirements and a suggested build order follow.

**Status:** `[x]` = done end-to-end (backend + frontend). A note like `(backend)` means the API is implemented and tested but there's no UI for it yet — don't read the checkbox alone as "usable in the app."

## Functional Requirements

### Auth
- [x] FR1: A user can sign up with an email and password (backend)
- [x] FR2: A user can log in with existing credentials (backend)
- [ ] FR3: A user's session persists across page reloads until logout or expiry (backend refresh/access token flow is in place; needs the frontend to actually persist and silently refresh)
- [x] FR4: A user can log out, invalidating their session (backend — includes logout-all)
- [x] FR5: Passwords are never stored or transmitted in plaintext (backend — bcrypt hashed, never returned in responses)

### Recipe Library
- [ ] FR6: A user can view a pre-loaded starter set of recipes on first login (backend serves `source_type = 'starter'` recipes, but no starter recipes have been seeded yet, and no UI)
- [x] FR7: A user can create a recipe manually (title, ingredients with qty/unit, instructions, meal-type tag(s), servings) (backend)
- [ ] FR7a: When entering an ingredient name, the system suggests an existing matching ingredient (e.g. typing "flour" suggests the existing "flour" ingredient) with a yes/no confirmation; confirming reuses the existing ingredient, declining creates a new one (backend supports confirming a specific `ingredientId`; the `GET /ingredients/search` suggestion lookup and the UI prompt aren't built yet)
- [x] FR8: A user can edit or delete a recipe they created (backend — 403 on non-owned/starter recipes)
- [ ] FR9: A user can import a recipe by pasting a URL; the system extracts title, ingredients, instructions, and servings from schema.org Recipe JSON-LD when present
- [ ] FR10: If a URL has no parseable recipe schema, the system tells the user the import failed rather than silently producing an empty/broken recipe
- [x] FR11: A user can browse/filter their recipe library by meal type (backend)

### Weekly Planner
- [ ] FR12: A user can view a 7-day grid with slots for breakfast, lunch, dinner, and snacks
- [ ] FR13: A user can assign a recipe to any day/meal-type slot via a single recipe picker (showing all of the user's recipes by default) and dragging the chosen recipe into the target slot
- [ ] FR13a: The recipe picker supports filtering by meal-type tag; a user can apply, change, or clear the filter at any point without leaving the picker
- [ ] FR14: A day's snack slot supports more than one assignment
- [ ] FR15: A user can adjust the servings multiplier for a given slot assignment
- [ ] FR16: A user can remove a recipe from a slot
- [ ] FR17: A user can view/manage multiple weeks (past and future), not just the current one

### Grocery List
- [ ] FR18: A user can generate a grocery list from the current week's plan
- [ ] FR19: Ingredients with matching name and compatible units are merged into a single combined quantity (e.g. 2 cups + 1 cup flour → 3 cups flour); ingredients with a known density are also merged across volume and weight units (e.g. 2 cups flour + 240g flour → one combined quantity)
- [ ] FR20: Ingredients with incompatible units and no available density conversion are listed separately rather than dropped or merged incorrectly
- [ ] FR21: A user can check off items on the grocery list, and checked state persists across page reloads
- [ ] FR22: A user can manually add an item to the grocery list that wasn't part of any recipe

### PWA
- [x] FR23: The app is installable on mobile and desktop (manifest + service worker) (vite-plugin-pwa configured: manifest, icons, theme colors, service worker generation)
- [ ] FR24: The layout is usable on a mobile-width viewport for all MVP features above (no real UI built yet beyond the Vite scaffold)

## Non-Functional Requirements

- [ ] NFR1: Grocery list generation for a full week completes without noticeable lag (target: under 1s for a typical week of ~15-20 recipes) (not applicable yet — grocery list generation isn't built)
- [x] NFR2: Auth sessions use secure, expiring tokens (JWT with reasonable expiry + refresh, or equivalent) (backend)
- [ ] NFR3: The app is usable on the latest two versions of major browsers (Chrome, Safari, Firefox) (not evaluated yet — no real UI)
- [x] NFR4: User data (recipes, plans) is isolated per account — no user can read or modify another user's data (backend — enforced on every recipe query; extend as weekly_plans/grocery_lists are built)
- [x] NFR5: The database schema supports adding nutrition data, sharing, and pantry tracking later without a full redesign (even though those features are out of scope for v1) (schema as designed and migrated)

## Suggested Build Order

1. Auth (FR1–FR5) — everything else depends on a logged-in user
2. Recipe CRUD: manual entry + starter set (FR6–FR8, FR11) — needed before there's anything to plan with
3. Weekly planner grid + slot assignment (FR12–FR17) — the core planning loop
4. Grocery list generation + unit merging + checkboxes (FR18–FR22) — the payoff feature, but depends on 2 and 3 existing first
5. URL import (FR9–FR10) — valuable but self-contained; can slot in anytime after recipe CRUD exists
6. PWA shell (FR23–FR24) — wrap once the core flows are stable, so you're not fighting service-worker caching during active development
