# Decisions

The reasons behind how Tablewise works. Contract and data rules are in `api-contract.md` and `db-schema.md`; this log holds everything else. Each entry states the decision, why, and the feature it applies to.

## Auth and accounts

## Recipes

## Planner

## Grocery list

### Different count units never merge, and a count unit is part of a line's identity

Count units ("slice", "piece") share a unit type by coincidence, not because they convert into each other, so two count units of one ingredient stay two separate lines instead of being summed as if 1 slice were 1 piece. Because one ingredient can therefore have several count lines at once, a line's identity across regenerations includes its unit for count lines only. For volume and weight the identity is just the ingredient and unit type, so changing the preferred unit (grams to cups, say) revises the existing row in place and keeps a checked-off state, instead of deleting and recreating it.

Applies to: grocery list generation and regeneration (follow-up to BUG-5 in `docs/bugs.md`).

### A merged volume line is shown in the unit that contributes the most volume

When one ingredient appears in several volume units, the total is shown in the recipes' own unit that contributes the most, measured in base units (5 tsp is a bigger number than 1 cup but far less volume), never in milliliters, which no cook measures in. The choice is a total order: on equal contribution the larger unit wins, then the lower unit id, so a regenerate cannot flip a line between units because of map ordering. The same rule keeps results like 0.5 tsp plus 3 g of baking soda at exactly 1 tsp, and 10 tbsp plus 20 g of butter in tablespoons, instead of showing "4.93 milliliters" or "168.81 milliliters".

Applies to: grocery list generation, and merges that recombine lines (user merge decisions, automatic merges, unit-conflict resolution).

### A volume and a weight line merge into volume unless the person picked a unit

When an ingredient has a density, its volume and weight lines merge. With no preferred unit set the result is in the recipes' volume unit, because a home cook's usual units are cups and tablespoons and almost every seeded ingredient has a density but no preferred unit. A preferred unit chosen through unit-conflict resolution overrides that, including when it is a weight.

Applies to: grocery list generation.

### Ambiguous pairs and unit conflicts are recomputed, never stored

There is no table of ambiguous pairs or unit conflicts. Both are recomputed from the list's current items whenever they are needed (at generate time and whenever the endpoints are called), so the list cannot disagree with a cached copy. An ambiguous pair's id is therefore a deterministic value derived from the two ingredient ids (already sorted low then high) and not a row id. The similarity cutoff is 0.4, chosen to flag "olive oil" against "extra virgin olive oil" without flagging unrelated ingredients that merely share a common word.

Applies to: ambiguity detection and unit-conflict detection.

### A stored merge decision outranks the similarity check

Once a person has decided to merge a pair, it is recombined on every later list that contains both ingredients without re-checking similarity: the stored decision is the authority, and the similarity heuristic only discovers pairs to ask about. Decisions saved before a kept ingredient was recorded have no stored choice and fall back to the lower id.

Applies to: regenerating a grocery list.

### A checked item is flagged when its quantity changes, and never un-checked

Un-checking an item because the plan changed would erase checked-off progress during a shop on every routine plan edit. Instead, when a regenerate changes the quantity or unit of an already-checked row, the row is flagged (`quantityUpdatedSinceChecked`) so the page can say it changed since it was checked. Toggling the item in either direction clears the flag, because the person has now seen the current quantity.

Applies to: regenerating a grocery list, and checking items off.

### Deleting a list is the way to start over

A plan has at most one grocery list, so deleting it (items and any manually added items with it) lets the next generate start fresh. It is the escape hatch for a list that has drifted too far from what the person wants to fix by editing it in place, and it is why the page must not regenerate a list straight after a delete.

Applies to: the grocery list page.

### A late verdict re-runs the whole merge sequence

When a verdict arrives after a list already exists, every list containing one of the ingredients repeats the same four steps a generate does: rebuild the items from the plan, apply the person's own decisions, apply stored verdicts, then revert approval if a new conflict appeared. Running only the middle two is wrong: applying verdicts wipes and rebuilds the automatic-merge records from the list's current items, and folding deletes the folded ingredient's row, so a second unrelated verdict would lose the first fold's record and leave a merge that is neither visible nor undoable. The person's-decisions step needs someone's perspective, and a household list has no single owner once generated, so it uses the plan's original creator, the same limitation undo documents.

Applies to: automatic merging of grocery list items.

### The staleness fingerprint ignores everything that is not a plan change

The fingerprint is computed from the same raw lines generation aggregates, not from the stored list, because the list also holds manual items, checked state and removals, none of which are plan changes. Display names and the day and meal a recipe sits in are left out on purpose. Each line is encoded from its full field tuple and the encodings are sorted, so the result does not depend on query order and two lines sharing an ingredient name cannot swap places. Numbers use their shortest exact text form, so 1.5 and 1.50 cannot hash differently.

Applies to: grocery list staleness.

### Unit pickers offer the units the server accepts

Unit fields (the density form and the manual-item form) are dropdowns fed by the list of units, because the server matches a unit only by exact seeded name or abbreviation, case-insensitively, so free text such as "cups" or "tbsp." was rejected with no hint of the expected spelling (BUG-1 in `docs/bugs.md`). Units are shared seed data and not scoped to a user, like ingredients.

Applies to: the unit picker and density resolution forms.

## Live sync

### Publishing a live event never fails the change that caused it

Events are published only after the change has committed, and best effort: a publish failure, or a caller that already gave up, must not fail the request. The publish context is detached from cancellation but keeps its values, so the client origin tag still reaches the event. The household and plan an event is addressed to are resolved before a deleted list's row is gone.

Applies to: every grocery list change.

## Ingredient identity

### Grocery matching uses the canonical ingredient name, not a recipe's line text

A recipe that says "butter, melted" still puts "butter" on the list: grocery lines are matched on the canonical `ingredients.name`, and the recipe's own wording is display text only.

Applies to: grocery list generation.

## UI and loading

## Testing

### The grocery generation timing test allows twice the performance target

Generating a list for a full week of about 15 to 20 recipes should take under 1 second (NFR1). The test fails only at 2 seconds, so a slow or loaded runner does not turn a performance margin into flakiness, and it logs the elapsed time every run so a real regression toward the target stays visible.

Applies to: the grocery list generation load test.
