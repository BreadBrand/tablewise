# Tablewise — Database Schema (MVP)

Target: PostgreSQL, normalized to 3NF. Types are Postgres-flavored; adjust to taste. Tables below get implemented as versioned migrations via golang-migrate rather than applied as one-off SQL.

## Normalization notes

- **Ingredients are extracted into their own table** rather than stored as free text per recipe line, so the grocery-list merge logic (FR19/FR20) has a stable identity to match on ("flour" in Recipe A and Recipe B both point to the same `ingredients` row).
- **Units are extracted into their own table** with a conversion factor to a base unit per `unit_type` (volume, weight, count), so merging quantities across recipes is real unit math, not string matching.
- **Meal-type tags use a join table**, not a column on `recipes`, since recipes can carry multiple tags (e.g. oatmeal = breakfast + snack).
- **Recipe ingredient lines are a join table** (`recipe_ingredients`) between `recipes` and `ingredients`, carrying the quantity/unit that's specific to that recipe.

## Tables

### users
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| email | text, unique, not null | always lowercase (enforced by a CHECK constraint); the app trims and lowercases on signup, login and invite. The migration that added the constraint stops with a message naming the addresses if two existing accounts differ only by case, instead of a bare unique violation, so check production for such pairs before deploying it |
| password_hash | text, not null | |
| preferred_plan_mode | text, not null, default 'grid' | 'grid' \| 'list'; the mode a week starts in when this person creates it |
| created_at | timestamptz, not null, default now() | |

### units
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| name | text, not null | e.g. "cup", "gram", "piece" |
| abbreviation | text | e.g. "c", "g" |
| unit_type | text, not null | enum-like: 'volume' \| 'weight' \| 'count' |
| conversion_to_base | numeric, not null | factor to convert 1 of this unit into the base unit for its `unit_type` |

*Only units of the same `unit_type` can be merged/converted against each other. Count-type units (e.g. "clove", "piece") generally shouldn't auto-merge across different ingredient names. "slice" is seeded as its own count unit because "piece" reads awkwardly for things counted in slices (bread, cheese, deli meat): the formatter drops "piece" but pluralizes other count units normally, so "2 slices bread" reads correctly where "2 piece bread" would not.*

### ingredient_densities
| column | type | notes |
|---|---|---|
| ingredient_id | uuid, PK, FK → ingredients.id | one density row per ingredient, only present for ingredients that need cross-type (volume↔weight) merging |
| grams_per_milliliter | numeric, not null | density factor: convert a volume quantity to base volume (ml) via `units.conversion_to_base`, multiply by this to get grams, then convert grams to the target weight unit via its own `conversion_to_base` |
| preferred_unit_id | uuid, FK → units.id, nullable | the unit a cross-type merge should target instead of always collapsing to grams; set when a user resolves a unit conflict (or left null to keep the grams default) |

This table is what allows "2 cups flour" and "240g flour" to merge into one grocery-list line despite being different `unit_type`s — without a row here for an ingredient, volume and weight quantities for it stay as separate line items (FR20's fallback), since there's no safe way to convert between them. Seeding densities matches by exact ingredient name and skips one whose ingredient does not exist yet (no recipe has referenced it); it never creates the ingredient, because a density row cannot point at nothing.

**Seeding**: users should never be expected to know or enter a density value themselves for common ingredients. This table ships pre-populated with common ingredients (flour, sugar, butter, milk, oil, etc.) alongside the starter recipe set. For anything not seeded, a user can supply a density themselves via a friendly "1 [volume unit] weighs ___ grams" prompt surfaced when their list has that FR20 split (see "Unit conflict resolution" in `api-contract.md`); the row this writes is global/shared (not per-user), same as the seeded rows, so it benefits every user from then on.

### ingredients
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| name | text, not null, unique | canonical ingredient name, e.g. "all-purpose flour" |

### recipes
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| owner_user_id | uuid, FK → users.id, nullable | null for pre-loaded starter recipes |
| title | text, not null | |
| instructions | text[], nullable | ordered list of steps; null when instructions_not_needed is true |
| instructions_not_needed | boolean, not null, default false | set when a recipe needs no prep steps (e.g. "heat nuggets", "make a sandwich") — bypasses the instructions-required validation |
| servings | integer, not null | |
| source_type | text, not null | enum-like: 'starter' \| 'manual' \| 'imported' |
| source_url | text, nullable | populated when source_type = 'imported' — where the recipe was fetched from, not the same thing as attribution (a cookbook has no URL at all) |
| attribution_name | text, nullable | display credit for where the recipe originally came from — a cookbook title or a website/publisher name (FR7b) |
| attribution_url | text, nullable | link to the source if one exists; null for physical cookbooks (FR7b) |
| created_at | timestamptz, not null, default now() | |

**`attribution_name` format by source kind** — it's free text, but keep it consistent within each kind when seeding starter recipes:
- **Published cookbooks**: `"<Book Title> by <Author>"` — e.g. `"Sip & Feast: Family Favorite Recipes by Dan Pelosi"`
- **Websites**: `"<Site/Publication Name>"`, or `"<Site Name> (<Author>)"` when the site itself credits a named author for the recipe — don't invent an author credit the source doesn't give
- **Family recipes**: `"<Person's Name>'s recipe"` (or however that person is naturally credited) — there's no "author" in the publishing sense here, so don't force book-style phrasing onto it

### recipe_meal_types
| column | type | notes |
|---|---|---|
| recipe_id | uuid, FK → recipes.id | |
| meal_type | text, not null | enum-like: 'breakfast' \| 'lunch' \| 'dinner' \| 'snack' |
| | | PK (recipe_id, meal_type) |

### recipe_ingredients
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| recipe_id | uuid, FK → recipes.id, not null | |
| ingredient_id | uuid, FK → ingredients.id, not null | |
| quantity | numeric, not null | |
| unit_id | uuid, FK → units.id, not null | |
| display_order | integer, not null | preserves ingredient list order in the UI |
| raw_text | text, not null | exactly what the recipe says for this line, e.g. "garlic cloves, roasted": what a recipe displays. Independent of `ingredients.name` (which grocery matching uses), and never rewritten by merge decisions or a later cleanup of ingredient names. For lines that existed before this column, seeded from `ingredients.name` (the as-typed text was never stored) |

### weekly_plans
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| user_id | uuid, FK → users.id, not null | |
| week_start_date | date, not null | |
| mode | text, not null, default 'grid' | 'grid' \| 'list'. A list week's slots have no day or meal; see docs/decisions.md |
| created_at | timestamptz, not null, default now() | |
| | | unique (user_id, week_start_date) |

### plan_slots
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| weekly_plan_id | uuid, FK → weekly_plans.id, not null | |
| day_of_week | integer, nullable | 0–6; null only in a list week |
| meal_type | text, nullable | 'breakfast' \| 'lunch' \| 'dinner' \| 'snack'; null exactly when day_of_week is null (check constraint plan_slots_day_and_meal_together) |
| slot_order | integer, not null, default 0 | supports multiple snack slots per day |
| recipe_id | uuid, FK → recipes.id, not null | no `ON DELETE CASCADE`, deliberately: deleting a recipe must not silently delete plan history, so a recipe still on a plan cannot be deleted until its slots are cleared |
| servings_multiplier | numeric, not null, default 1 | |

### grocery_lists
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| weekly_plan_id | uuid, FK → weekly_plans.id, not null, unique | one generated list per plan |
| generated_at | timestamptz, not null, default now() | |

### grocery_lists
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| weekly_plan_id | uuid, FK → weekly_plans.id, not null, unique | one generated list per plan |
| generated_at | timestamptz, not null, default now() | |
| status | text, not null, default 'unresolved' | enum-like: 'unresolved' \| 'approved' — see FR20a–FR20d |
| approved_at | timestamptz, nullable | set when the user approves the list (FR20d) |
| plan_hash | text, nullable | SHA-256 of the plan's ingredient requirements when the list was last generated; compared on read to report `stale`. NULL for lists created before it existed |

### ingredient_merge_decisions
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| user_id | uuid, FK → users.id, not null | decisions are per-user, not global |
| ingredient_a_id | uuid, FK → ingredients.id, not null | |
| ingredient_b_id | uuid, FK → ingredients.id, not null | |
| decision | text, not null | enum-like: 'merge' \| 'separate' |
| keep_ingredient_id | uuid, FK → ingredients.id, nullable | which of the pair's two names survives the merge (must equal ingredient_a_id or ingredient_b_id); required when decision = 'merge', unused for 'separate' |
| created_at | timestamptz, not null, default now() | |
| | | check (ingredient_a_id < ingredient_b_id) |
| | | check (keep_ingredient_id is null or keep_ingredient_id in (ingredient_a_id, ingredient_b_id)) |
| | | unique (user_id, ingredient_a_id, ingredient_b_id) |

The check constraint enforces canonical ordering (ingredient_a_id < ingredient_b_id) at the database level, so a pair can never be stored twice in reverse even if application code has a bug. This is what makes FR20a–FR20d work: when grocery-list generation finds two distinct ingredients that look like the same real-world item (e.g. via a similarity check — Postgres's pg_trgm trigram similarity is a reasonable MVP approach), it first sorts the pair into (lower id, higher id) order and checks this table for an existing decision. A stored 'merge' or 'separate' decision is applied automatically and silently. Only pairs with no stored decision yet get flagged as ambiguous for the user to resolve — once resolved, the decision is saved here and never asked again for that pair.

### ingredient_pair_verdicts
| column | type | notes |
|---|---|---|
| ingredient_a_id | uuid, FK → ingredients.id, not null | ordered: a < b, like `ingredient_merge_decisions` |
| ingredient_b_id | uuid, FK → ingredients.id, not null | |
| verdict | text, not null | 'same' \| 'different' \| 'unsure' |
| source | text, not null | 'rules' \| 'llm'. A 'rules' row is never overwritten by another source |
| reason | text, not null, default '' | the judge's reason (empty for rules) |
| model | text, not null, default '' | the model that judged it (empty for rules) |
| prompt_version | integer, not null, default 0 | which judge prompt produced it (0 for rules) |
| created_at | timestamptz, not null, default now() | |
| | | primary key (ingredient_a_id, ingredient_b_id) |
| | | check (ingredient_a_id < ingredient_b_id) |

Verdicts are global, not per user: a verdict about two names is a fact about the names, so each pair is settled once for everyone. Today the only source is the rules (`internal/identity.MatchKey`): a "same" row is written when a recipe save creates an ingredient whose key equals an existing one's. A person's own decision in `ingredient_merge_decisions` always overrides a verdict.

### grocery_list_auto_merges
| column | type | notes |
|---|---|---|
| grocery_list_id | uuid, FK → grocery_lists.id, not null | |
| folded_ingredient_id | uuid, FK → ingredients.id, not null | the ingredient that was combined into another |
| kept_ingredient_id | uuid, FK → ingredients.id, not null | the shorter-named ingredient that survived |
| source | text, not null | 'rules' \| 'llm' |
| | | primary key (grocery_list_id, folded_ingredient_id) |

Rebuilt on every generation; it exists so the list can say what it combined after the merged line is gone.

`keep_ingredient_id` lets the user pick which of the two ingredient *names* survives a merge (e.g. "olive oil" vs. "extra virgin olive oil") rather than the system arbitrarily keeping whichever has the lower uuid. It's remembered the same way `decision` is — set once, applied silently on every future list that contains this pair.

### refresh_tokens
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| user_id | uuid, FK → users.id, not null | |
| token_hash | text, not null, unique | store a hash of the token, never the raw value — same principle as password_hash |
| created_at | timestamptz, not null, default now() | |
| expires_at | timestamptz, not null | |
| revoked_at | timestamptz, nullable | set when the user logs out, or you force-revoke a session |
| user_agent | text, nullable | lets you show "logged in from Chrome on Mac" type session lists later |

**How this plays out in practice:**
- Login issues two things: a short-lived **access token** (JWT, e.g. 15 min, verified by signature only — never touches this table) and a long-lived **refresh token** (e.g. 30 days, hashed and stored here).
- The client uses the access token for normal requests. When it expires, the client silently exchanges the refresh token for a new access token — as long as the matching row here isn't revoked/expired.
- **Logout** = set `revoked_at` on that one row. The refresh token is now dead; once its access token expires shortly after, the session is fully gone.
- **"Log out everywhere"** = set `revoked_at` on every row for that `user_id`.
- This directly satisfies FR3, FR4, and NFR2 — without this table, "logout" can only mean "the client throws its token away," and the token itself would technically still work until it expired on its own.

### household_invites

`inviting_user_id` and `invited_user_id` do not cascade from `users`; account deletion removes a user's invites explicitly.

## Relationships summary

- `users` 1—N `recipes` (via owner_user_id, nullable)
- `users` 1—N `weekly_plans`
- `recipes` N—N `meal_type` values (via `recipe_meal_types`)
- `recipes` N—N `ingredients` (via `recipe_ingredients`, carrying qty/unit)
- `ingredients` 1—0/1 `ingredient_densities` (optional, only for ingredients needing volume↔weight merging)
- `weekly_plans` 1—N `plan_slots`
- `plan_slots` N—1 `recipes`
- `weekly_plans` 1—1 `grocery_lists`
- `grocery_lists` 1—N `grocery_list_items`
- `users` 1—N `refresh_tokens`
- `users` 1—N `ingredient_merge_decisions`
- `ingredients` N—N `ingredients` through `ingredient_pair_verdicts`
- `grocery_lists` 1—N `grocery_list_auto_merges`

## Suggested indexes

To keep the grocery-list generation query (see the API contract's query-strategy section) a single fast round-trip rather than a slow scan:

- `recipe_ingredients(recipe_id)`
- `plan_slots(weekly_plan_id)`
- `recipe_meal_types(recipe_id)`
- `refresh_tokens(user_id)`
- `grocery_list_items(grocery_list_id)`
- `grocery_list_items(ingredient_id)`: finding every list that holds an ingredient (`WHERE ingredient_id = ANY(...)`, used when a late identity verdict is reapplied); without it that reads every row of every list, and lists are never pruned
- `ingredient_merge_decisions(user_id)`

Most of these are foreign-key columns Postgres doesn't index automatically — worth adding explicitly rather than assuming the FK constraint alone covers it.

## Enforcing data isolation (NFR4)

Every query against `recipes` (owned ones), `weekly_plans`, `plan_slots`, `grocery_lists`, `grocery_list_items`, and `ingredient_merge_decisions` must be scoped by the requesting user's id — either via an application-layer `WHERE user_id = :current_user` on every query, or via Postgres Row-Level Security policies keyed on `owner_user_id` / `user_id`. Worth deciding which approach before writing the first query, since retrofitting RLS onto an app already relying on app-layer filtering is extra work later.
