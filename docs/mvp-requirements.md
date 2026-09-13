# Tablewise — MVP Requirements

Derived from `tablewise-mvp-spec.md`. Functional requirements are grouped by feature area; each is written as a testable statement. Non-functional requirements and a suggested build order follow.

**Status:** `[x]` = done end-to-end (backend + frontend). A note like `(backend)` means the API is implemented and tested but there's no UI for it yet — don't read the checkbox alone as "usable in the app."

## Functional Requirements

### Auth
- [x] FR1: A user can sign up with an email and password
- [x] FR2: A user can log in with existing credentials
- [x] FR3: A user's session persists across page reloads until logout or expiry (frontend silently calls `POST /auth/refresh` via the httpOnly cookie on boot)
- [x] FR4: A user can log out, invalidating their session (`logout-all` exists on the backend but has no dedicated UI — not needed yet)
- [x] FR5: Passwords are never stored or transmitted in plaintext (bcrypt hashed, never returned in responses)

### Recipe Library
- [x] FR6: A user can view a pre-loaded starter set of recipes on first login (34 seeded via `go run ./cmd/seed`, visible to any user in the recipe list)
- [x] FR7: A user can create a recipe manually (title, ingredients with qty/unit, instructions, meal-type tag(s), servings)
- [x] FR7a: When entering an ingredient name, the system suggests an existing matching ingredient (e.g. typing "flour" suggests the existing "flour" ingredient) with a yes/no confirmation; confirming reuses the existing ingredient, declining creates a new one (debounced search-as-you-type against `GET /ingredients/search`, explicit "yes, use this" / "no, this is a new ingredient" choice — not a silent autocomplete)
- [x] FR7b: A recipe can store attribution credit (a source name and, optionally, a link) for where it originally came from — a cookbook title or a website; when present, this is shown on the recipe's detail view
- [x] FR8: A user can edit or delete a recipe they created (403 on non-owned/starter recipes; starter recipes show no edit/delete controls)
- [x] FR9: A user can import a recipe by pasting a URL; the system extracts title, ingredients, instructions, and servings from schema.org Recipe JSON-LD when present (`POST /recipes/import`, `backend/internal/recipes/import.go`; SSRF-guarded fetch — private/loopback IPs blocked, re-checked at dial time against DNS rebinding, http/https only, size and timeout limits; ingredient-line quantity/unit/name splitting is a lightweight heuristic, not a general recipe-text parser — the user can fix any mis-split line via the normal edit flow, FR8). Per-user rate limiting on imports (noted in `docs/api-contract.md`) is intentionally deferred, not part of this pass.
- [x] FR10: If a URL has no parseable recipe schema, the system tells the user the import failed rather than silently producing an empty/broken recipe (two distinct messages: a generic "couldn't reach that page" for any fetch-level failure — deliberately not distinguishing *why*, so a blocked-private-IP response can't be told apart from a timeout — and a specific "couldn't find a recipe on that page" when the page loaded but had no Recipe JSON-LD)
- [x] FR11: A user can browse/filter their recipe library by meal type (plus title search, ahead of spec — doubles as the foundation for the FR13 planner picker)

### Weekly Planner
- [x] FR12: A user can view a 7-day grid with slots for breakfast, lunch, dinner, and snacks
- [x] FR13: A user can assign a recipe to any day/meal-type slot via a single recipe picker (showing all of the user's recipes by default) and dragging the chosen recipe into the target slot (native HTML5 drag-and-drop; the picker is the recipe-list search+filter UI reused as designed)
- [x] FR13a: The recipe picker supports filtering by meal-type tag; a user can apply, change, or clear the filter at any point without leaving the picker
- [x] FR14: A day's snack slot supports more than one assignment (no special-casing needed — plan_slots already supports multiple rows per day+mealType via slot_order)
- [x] FR15: A user can adjust the servings multiplier for a given slot assignment (commits on blur, not per-keystroke — avoids a race against the server round-trip)
- [x] FR16: A user can remove a recipe from a slot
- [x] FR17: A user can view/manage multiple weeks (past and future), not just the current one (prev/next navigation; `GET /plans` without `weekStart` also lists every week for a future "jump to week" UI if needed)

### Grocery List
- [x] FR18: A user can generate a grocery list from the current week's plan
- [x] FR19: Grocery list generation automatically merges items only when they reference the exact same ingredient and compatible units (directly, or via a known density conversion for volume↔weight). Items are never automatically merged based on name similarity alone (e.g. "olive oil" and "extra virgin olive oil" are treated as distinct ingredients by default) (density merge verified live end-to-end with real seeded density data via `go run ./cmd/seed`, not just test fixtures)
- [x] FR20: Ingredients with different `ingredient_id`s, incompatible units, and no available density conversion are listed as separate line items — and now surfaced, not silent: `GET /grocery-lists/:id/unit-conflicts` flags any ingredient split this way, and a user can resolve one by entering a friendly density reference ("1 [volume unit] weighs ___ grams") plus a unit to keep; the resulting density is stored globally in `ingredient_densities` (same as seeded data) and the split lines recombine immediately
- [x] FR20a: After generation, the system detects pairs of distinct ingredients on the list that are likely the same real-world item (e.g. via name similarity) and flags them as ambiguous for user review (pg_trgm similarity scan, recomputed fresh each call rather than persisted)
- [x] FR20b: A user can resolve a flagged ambiguous pair by choosing to merge them into one line (picking which of the two ingredient names survives, via `keepIngredientId`) or keep them separate
- [x] FR20c: A user's merge/keep-separate decision for an ingredient pair, including which name was chosen to keep, is remembered per user and applied automatically to future grocery lists, without prompting again for that same pair
- [x] FR20d: A grocery list has a status of unresolved (has pending ambiguous pairs) or approved; a user can approve a list once no ambiguous pairs remain unresolved (also reverts an approved list to unresolved if a regenerate introduces a new ambiguity)
- [x] FR21: A user can check off items on the grocery list, and checked state persists across page reloads
- [x] FR22: A user can manually add an item to the grocery list that wasn't part of any recipe

### PWA
- [x] FR23: The app is installable on mobile and desktop (manifest + service worker) (vite-plugin-pwa configured: manifest, icons, theme colors, service worker generation)
- [x] FR24: The layout is usable on a mobile-width viewport for all MVP features above

## Non-Functional Requirements

- [x] NFR1: Grocery list generation for a full week completes without noticeable lag (target: under 1s for a typical week of ~15-20 recipes) (load-tested in `TestGenerate_FullWeekCompletesWithinNFR1Target`, `backend/internal/grocery/load_test.go`: 18 recipes/8 ingredients each across 21 plan slots — 8.7ms, well under target)
- [x] NFR2: Auth sessions use secure, expiring tokens (JWT with reasonable expiry + refresh, or equivalent) (backend)
- [ ] NFR3: The app is usable on the latest two versions of major browsers (Chrome, Safari, Firefox) (not evaluated yet — no real UI)
- [x] NFR4: User data (recipes, plans) is isolated per account — no user can read or modify another user's data (backend — enforced on every recipe query; extend as weekly_plans/grocery_lists are built)
- [x] NFR5: The database schema supports adding nutrition data, sharing, and pantry tracking later without a full redesign (even though those features are out of scope for v1) (schema as designed and migrated)

## Suggested Build Order

1. Auth (FR1–FR5) — everything else depends on a logged-in user
2. Recipe CRUD: manual entry + starter set (FR6–FR8, FR7b, FR11) — needed before there's anything to plan with
3. Weekly planner grid + slot assignment (FR12–FR17) — the core planning loop
4. Grocery list generation + unit merging + ambiguity resolution + checkboxes (FR18–FR22) — the payoff feature, but depends on 2 and 3 existing first
5. URL import (FR9–FR10) — valuable but self-contained; can slot in anytime after recipe CRUD exists
6. PWA shell (FR23–FR24) — wrap once the core flows are stable, so you're not fighting service-worker caching during active development
