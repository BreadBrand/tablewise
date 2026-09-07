# Tablewise — MVP Spec

A weekly meal-planning web app: select recipes for breakfast, lunch, dinner, and snacks across the week, then auto-generate a consolidated grocery list.

## Core Entities

### User
- Account with auth (multi-user)

### Recipe
- Title
- Ingredients (name, quantity, unit)
- Instructions
- Meal-type tags (breakfast / lunch / dinner / snack)
- Servings
- Source: starter set / manual entry / URL import
- Source URL (if imported)

### Weekly Plan
- Belongs to a user
- 7 days × meal-type slots (snacks can have multiple slots per day)
- Each slot references a recipe + a servings multiplier

### Grocery List
- Generated from a Weekly Plan
- Aggregated ingredients with checked-off state

## MVP Features

1. **Auth**
   - Email + password signup/login (OAuth deferred to later)

2. **Recipe library**
   - Pre-loaded starter set (~20–30 recipes spanning all four meal types)
   - Manual entry form (title, ingredients, instructions, meal type, servings)
   - URL import via schema.org Recipe JSON-LD parsing (covers most recipe sites without per-domain scrapers; unsupported sites are a known gap, not a blocker)

3. **Weekly planner**
   - 7-day × meal-type grid
   - Assign a recipe per slot, adjust servings per assignment

4. **Grocery list generation**
   - Aggregate ingredients across every recipe assigned that week
   - Normalize/combine units so quantities of the same ingredient merge correctly (e.g., "2 cups flour" + "1 cup flour" → "3 cups flour")
   - Category grouping (produce/dairy/pantry) — nice-to-have, not MVP-blocking
   - Checkbox state while shopping

5. **PWA shell**
   - Installable, responsive/mobile-first

## Explicit Non-Goals (v1)

- Nutrition tracking
- Plan sharing between users
- Pantry inventory
- Recipe ratings
- Barcode scanning
- Recipe recommendations

## Likely Stack

- Backend: Go + Postgres + JWT auth
- Frontend: React / Vite / TypeScript
- PWA tooling: vite-plugin-pwa

*(Not locked in — chosen for overlap with existing project experience.)*
