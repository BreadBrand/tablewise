# Planner list mode: design

Status: agreed in conversation 2026-10-02, not yet implemented.

## Problem

The planner is a day-by-meal grid. Filling a recipe into every slot of every day is tiring for households that cook a few meals and eat leftovers, and who would rather pick about three dinners for the week and let breakfasts and lunches be simple. The grocery list that comes out of a half-filled grid is also harder to reason about than "these are the meals we are cooking".

## Goals

1. A week can be planned as a **list**: a single column of recipes with no days or meals, no minimum and no maximum.
2. A week is either a grid week or a list week, chosen per week. Only one view is shown at a time, through tabs, and the choice sticks.
3. A person can set a preferred style, which a new week starts in.
4. The grocery list is generated from a list week exactly as it is from a grid week.

## Non-goals

- Mixing modes in one week, or converting a grid week's recipes into a list.
- Leftover slots in a list week. A recipe's servings multiplier does that job there.
- Ordering controls (drag to reorder) in the list. Recipes show in the order they were added.
- Adding breakfast or lunch items without a recipe. Manual items on the grocery list already cover staples.
- A per-household preference. The preference is per person (see Decisions).

## Decisions

**Mode lives on the week.** `weekly_plans.mode` is `grid` or `list`, default `grid`, so every existing week is a grid week. Plans are shared by the household, so the mode is shared too and follows the person between devices.

**A week's mode locks once it has anything in it.** A week is locked when it has any plan slot or a grocery list. A locked week cannot change mode. Because a week never mixes modes, grocery generation needs no change: it never looks at day or meal, and the staleness fingerprint already leaves both out.

**Unlocking is clearing.** Switching a locked week removes every recipe and deletes the grocery list, in one confirmed step, so the new mode starts from nothing. This matches the existing rule that deleting a list is the way to start over. The server does this atomically in one request (`clear: true`), so a household member adding a recipe at the same moment cannot leave a week half cleared.

**Slots in a list week have no day or meal.** `plan_slots.day_of_week` and `meal_type` become nullable, together: both set or both null. The server enforces that a grid week's slots have both and a list week's slots have neither, and that a list week has no leftover slots and no moves.

**The preference decides a new week's starting mode.** `users.preferred_plan_mode` (default `grid`) is read when a week is first created. Weeks are created by whoever opens them first, so that person's preference decides, and either household member can change the mode while the week is empty.

**Concurrency.** Adding a slot reads the week's mode with a shared row lock and a mode change reads it with an exclusive one, so the two serialize: an add that commits first makes the change report "not empty", and a change that commits first makes the add fail validation.

## API

- `WeeklyPlan` gains `mode` (`"grid" | "list"`) and `modeLocked` (boolean, true when the week has slots or a grocery list).
- A slot's `dayOfWeek` and `mealType` are `null` in a list week.
- `POST /plans/:id/slots` accepts a slot with both `dayOfWeek` and `mealType` omitted or null for a list week. Giving only one of them is `400`.
- `PUT /plans/:id/mode` with `{ mode, clear }`. Changing to the mode the week already has is a no-op. Changing a locked week without `clear: true` is `409 plan_not_empty`. With `clear: true` it deletes the slots and the grocery list, sets the mode, and publishes `groceryList.deleted` if a list was removed.
- `GET /preferences` and `PUT /preferences` with `{ planMode }`.

## Interface

- **Tabs** above the plan: **Grid** and **List**, one panel at a time, the week's mode selected. The other tab is disabled while the week is locked, with the line "This week already has recipes or a grocery list. Clear them to switch." and a **Clear and switch** button that opens a confirmation. In an empty week both tabs work and choosing one changes the mode at once.
- **List view:** a single column, one row per recipe with its servings multiplier and a remove button, an empty-state line, and an **Add recipe** button that opens a picker. The same view is used on a phone and on desktop.
- **Settings:** a **Planning style** choice (Grid or List) that saves on selection.

## Risks

- The two preference writers: a household's two members can each have a different preference. The first to open a new week decides it. Acceptable because the mode can be changed while the week is empty.
- `plan_slots` rows with null day and meal exist only in list weeks. Anything that reads `day_of_week` as a number must go through the new `Scheduled` flag. Grocery generation and the staleness fingerprint do not read it.
- Rolling the migration back deletes list-week slots, since they cannot satisfy the old `NOT NULL` columns.
