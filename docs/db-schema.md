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
| email | text, unique, not null | |
| password_hash | text, not null | |
| created_at | timestamptz, not null, default now() | |

### units
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| name | text, not null | e.g. "cup", "gram", "piece" |
| abbreviation | text | e.g. "c", "g" |
| unit_type | text, not null | enum-like: 'volume' \| 'weight' \| 'count' |
| conversion_to_base | numeric, not null | factor to convert 1 of this unit into the base unit for its `unit_type` |

*Only units of the same `unit_type` can be merged/converted against each other. Count-type units (e.g. "clove", "piece") generally shouldn't auto-merge across different ingredient names.*

### ingredient_densities
| column | type | notes |
|---|---|---|
| ingredient_id | uuid, PK, FK → ingredients.id | one density row per ingredient, only present for ingredients that need cross-type (volume↔weight) merging |
| grams_per_milliliter | numeric, not null | density factor: convert a volume quantity to base volume (ml) via `units.conversion_to_base`, multiply by this to get grams, then convert grams to the target weight unit via its own `conversion_to_base` |

This table is what allows "2 cups flour" and "240g flour" to merge into one grocery-list line despite being different `unit_type`s — without a row here for an ingredient, volume and weight quantities for it stay as separate line items (FR20's fallback), since there's no safe way to convert between them.

**Seeding**: users should never be expected to know or enter a density value themselves. This table needs to ship pre-populated with common ingredients (flour, sugar, butter, milk, oil, etc.) alongside the starter recipe set — any ingredient without a seeded row simply falls back to FR20's separate-line behavior until a density is added for it.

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
| instructions | text, not null | |
| servings | integer, not null | |
| source_type | text, not null | enum-like: 'starter' \| 'manual' \| 'imported' |
| source_url | text, nullable | populated when source_type = 'imported' |
| created_at | timestamptz, not null, default now() | |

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

### weekly_plans
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| user_id | uuid, FK → users.id, not null | |
| week_start_date | date, not null | |
| created_at | timestamptz, not null, default now() | |
| | | unique (user_id, week_start_date) |

### plan_slots
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| weekly_plan_id | uuid, FK → weekly_plans.id, not null | |
| day_of_week | integer, not null | 0–6 |
| meal_type | text, not null | 'breakfast' \| 'lunch' \| 'dinner' \| 'snack' |
| slot_order | integer, not null, default 0 | supports multiple snack slots per day |
| recipe_id | uuid, FK → recipes.id, not null | |
| servings_multiplier | numeric, not null, default 1 | |

### grocery_lists
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| weekly_plan_id | uuid, FK → weekly_plans.id, not null, unique | one generated list per plan |
| generated_at | timestamptz, not null, default now() | |

### grocery_list_items
| column | type | notes |
|---|---|---|
| id | uuid, PK | |
| grocery_list_id | uuid, FK → grocery_lists.id, not null | |
| ingredient_id | uuid, FK → ingredients.id, nullable | null for manually-added items |
| custom_name | text, nullable | used when ingredient_id is null (FR22) |
| quantity | numeric, not null | |
| unit_id | uuid, FK → units.id, nullable | nullable for manual items with no unit |
| is_checked | boolean, not null, default false | |
| is_manual | boolean, not null, default false | |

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

## Suggested indexes

To keep the grocery-list generation query (see the API contract's query-strategy section) a single fast round-trip rather than a slow scan:

- `recipe_ingredients(recipe_id)`
- `plan_slots(weekly_plan_id)`
- `recipe_meal_types(recipe_id)`
- `refresh_tokens(user_id)`
- `grocery_list_items(grocery_list_id)`

Most of these are foreign-key columns Postgres doesn't index automatically — worth adding explicitly rather than assuming the FK constraint alone covers it.

## Enforcing data isolation (NFR4)

Every query against `recipes` (owned ones), `weekly_plans`, `plan_slots`, `grocery_lists`, and `grocery_list_items` must be scoped by the requesting user's id — either via an application-layer `WHERE user_id = :current_user` on every query, or via Postgres Row-Level Security policies keyed on `owner_user_id` / `user_id`. Worth deciding which approach before writing the first query, since retrofitting RLS onto an app already relying on app-layer filtering is extra work later.
