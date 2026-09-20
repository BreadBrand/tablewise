# Grocery list staleness: design

Status: agreed in conversation 2026-09-20, not yet implemented. Stacked on `live-sync` (it touches `Generate`, which live sync changed).

## Problem

A grocery list is generated once, when the page is first opened for a plan, and again only when the user presses **Regenerate**. If the list is opened while the plan is empty (typically to add staples such as ketchup or oregano), then the week is planned, reopening the list only reads the old list. The planned recipes never appear. Nothing tells the user the list is out of date. The only recovery found in practice was **Delete list**, which also deletes the manual items.

Regeneration itself is fine: `docs/api-contract.md` ("Grocery list regeneration: merge strategy") already says manual items are never touched by it.

## Goals

1. The server can say whether a list is out of date with its plan (`stale`).
2. In the flow "list made on an empty plan, plan filled in later", the list fills itself in on the next visit, and manual items stay.
3. In every other stale case the user is told, and chooses when to regenerate.

## Non-goals

- Soft-delete / dismissal of plan-derived items the user removed. Only needed if regeneration ever becomes automatic for lists that have plan items. Deferred.
- Household-level merge decisions (still per-user, see Risks).
- Pushing a "plan changed" event to the other phone.

## Decisions

**Fingerprint.** `grocery_lists.plan_hash` (text, nullable) stores a SHA-256 of what the plan asked for at the moment the list was last generated. Stale means the fingerprint of the plan now differs from the stored one.

- *Input:* the `rawLine` rows `fetchRawLines` already produces (recipe ingredient x slot, joined to units, densities and preferred units). Hashing these, not the displayed list, is deliberate: the displayed list also contains manual items, checked state and removals, none of which are plan changes.
- *Fields hashed:* ingredient id, unit id, unit type, quantity, servings multiplier, the unit's conversion to base, the ingredient's density, and the preferred unit (id, type, conversion). Density and preferred-unit changes therefore count as plan changes. Names and the day/meal a recipe sits in are excluded, so moving a recipe to another day is not a change, and adding then removing a recipe returns to fresh.
- *Determinism:* each line is encoded to a string from its full field tuple (never just the name), the strings are sorted, and floats are written with `strconv.FormatFloat(v, 'g', -1, 64)`. The alphabetical order of the displayed list plays no part.
- Recipe edits after planning are caught, because the hash follows recipe ingredients, not `plan_slots` rows.

**Empty-plan fingerprint.** `planFingerprint(nil)` is a fixed value. A list whose stored hash equals it was generated while the plan needed nothing.

**When the client regenerates on its own.** The server returns `autoRegenerate: true` only when all of these hold: the list is stale, its stored hash is the empty-plan fingerprint, and its status is not `approved`. In that state there are no plan-derived items to resurrect and no approval to revert, so regeneration cannot undo anything the user did. The test is the stored hash, not "the list has no plan-derived rows": the latter cannot tell "nothing planned yet" from "the user removed every plan item on purpose".

**Client-driven, GET stays a read.** The client calls `POST .../grocery-list` when it sees `autoRegenerate`. The server never writes while answering a `GET`, with one exception below.

**Banner otherwise.** Any other stale list shows a notice with an "Update from plan" button that runs the existing regenerate.

**Legacy lists.** Lists created before this change have a null `plan_hash`. On the first `GET`, the server stores the current fingerprint and reports the list as fresh (`UPDATE ... WHERE plan_hash IS NULL`, no event published). The alternative, treating null as stale, would put a banner on every existing list at deploy. Cost: a list that was already stale on deploy day is adopted as fresh.

## Risks accepted

- **Merge decisions are per-user** (`applyExistingMergeDecisions` filters by `user_id`). Whoever's phone triggers a regeneration determines which "same ingredient" answers are applied, and the other person's answers are not. Auto-regeneration makes this more visible. Fix is household-level decisions, tracked separately.
- **Broadcast.** `Generate` publishes `groceryList.changed`, so the other household member's open list highlights the newly added rows.
- **Two behaviours on one screen.** The first fill after planning is silent; later plan edits show the banner.
- **Concurrent generates** are serialised by the row lock taken by `INSERT ... ON CONFLICT (weekly_plan_id) DO UPDATE` in `Generate` (reasoned from the code; not exercised by a test here). Worst case is a duplicate change event.
