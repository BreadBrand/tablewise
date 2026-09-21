# Ingredient Identity: How Duplicate/Similar Ingredients Get Resolved

Two separate places in the app let a user establish that two ingredient entries refer to the same (or a related) real-world item. Neither one ever rewrites or "cleans up" a recipe's own ingredient list — a recipe always displays exactly what it says. Both mechanisms operate one layer above the recipe data, not on it.

## 1. At recipe entry time — ingredient autocomplete (FR7a)

While creating or editing a recipe, typing an ingredient name triggers a check against existing ingredients. If a close match exists, the app suggests it ("did you mean flour?"):

- **Confirm** → the new ingredient line reuses the existing `ingredients` row
- **Decline** → a new `ingredients` row is created using the name as typed

This is proactive, and only prevents *new* duplicates from being created going forward. It has no effect on ingredient rows that already exist — from prior manual entries, from a URL import (which never passes through this flow at all, since nothing is "typed"), or from bulk-seeded starter recipes.

## 2. At grocery-list time — ambiguity resolution (FR20a–FR20d)

When a grocery list is generated, the system automatically merges only exact matches — same `ingredient_id`, compatible units. Separately, it scans the list's distinct ingredients for pairs that look like they're probably the same real-world item (e.g. by name similarity) but aren't exact matches — "olive oil" and "extra virgin olive oil" being the canonical example — and flags them for the user to resolve:

- **Merge** — combine the two into a single grocery-list line, under whichever of the two names the user picks (`keepIngredientId`) — not an arbitrary choice
- **Keep separate** — leave them as distinct lines

The decision is saved per user, per ingredient pair (`ingredient_merge_decisions`), so the same pair is never surfaced again once resolved. This only ever changes how the *grocery list* aggregates — it never touches or overwrites what any individual recipe says its ingredients are.

## 3. At grocery-list time — unit conflict resolution (FR20's other gap)

A related but distinct situation: not two *different* ingredients that might be the same thing, but *one* ingredient whose quantities show up in both a volume unit (e.g. cups) and a weight unit (e.g. grams) with no known density to convert between them. Left alone, that ingredient just sits on the list as two separate, unlabeled lines with no indication anything needs resolving.

`GET /grocery-lists/:id/unit-conflicts` surfaces these. Resolving one asks for a density the way a person actually thinks about it — "1 cup weighs how many grams?" — rather than a raw conversion factor, then lets the user pick which unit the combined line should be shown in. Like a seeded density, what gets stored (`ingredient_densities`) is global rather than per-user: once someone answers "a cup of milk is about 240g," every user's future lists benefit, not just theirs.

## Why all three exist

FR7a reduces how often duplicates get created in the first place, but can't do anything about ingredients that already exist by the time it would matter — bulk-seeded data and imported recipes both bypass it entirely. FR20a–FR20d and unit conflict resolution are the safety net that catches whatever slips through — same-ingredient identity in one case, same-ingredient units in the other — without ever requiring, or permitting, a recipe's actual content to be altered.

## Cleaning the matching name (part B)

How `ingredients.name` should be cleaned so that "garlic cloves, minced" and "garlic cloves, roasted" stop
being separate ingredients was compared offline on the dev data; the results, the decision (simple rules plus
an LLM pairwise judge, no Python service) and the prompts are in `docs/ingredient-identity-experiment.md`.
