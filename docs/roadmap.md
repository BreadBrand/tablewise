# Tablewise — Post-MVP Roadmap

Feature ideas captured for after the MVP ships. Not yet scoped, designed, or prioritized against each other — this is a holding place so ideas raised along the way don't get lost.

## Newly captured

- **Pantry stock recommendations** — based on the recipes in a user's library, suggest staple spices/oils/pantry items worth keeping on hand (distinct from tracking actual current stock — see "pantry inventory" below).
- **Sunday/Thursday food-prep guidance** — based on the week's planned recipes, tell the user what to prep on Sunday to cover Monday–Thursday, and what to prep on Thursday to cover Friday–Sunday. Possibly split the grocery list along the same lines (a Sunday shop vs. a Thursday shop).
- **Filter recipes by prep time or total time** — in the recipe library/picker. Alongside time, filter by meal "character" tags: seasonal, crock pot, sick-day meals, easy meals, and high-effort/high-payoff.
- **Randomize meal planning button, with an edit step** — auto-fill the week's plan from the recipe library, then let the user tweak individual slots before committing, rather than assigning every slot by hand.
- **Leftover planner** — account for leftovers from a previously-cooked recipe when building the week's plan/grocery list, instead of planning every slot as a fresh recipe. Design spec and implementation plan already written (`docs/superpowers/specs/2026-09-10-leftovers-and-sandwich-design.md`, `docs/superpowers/plans/2026-09-10-leftovers-and-sandwich.md`) but not yet implemented. The "leftover toggle" idea from the Obsidian note is the same feature — a per-slot mark of "leftovers of a recipe planned earlier this week."
- **Color-coded identity for household members** — give each member of a household a color so it's clear at a glance who added a grocery item or planned a slot. Deferred from the household-accounts v1 (see "Open questions" in `docs/superpowers/specs/2026-09-13-household-accounts-design.md`, which lists attribution as not required for v1).
- **Replace native browser `confirm()` dialogs with an in-app modal** — three destructive actions still use the default browser dialog: delete recipe (`RecipeDetailPane`), reset plan (`PlannerPage`), and delete grocery list (`GroceryListPage`). `components/Modal.tsx` already exists as the base to build a shared confirm dialog on.
- **Paid accounts, with early users grandfathered in** — don't monetize until there are users; when pricing does launch, everyone who signed up beforehand keeps free (or "founding") access rather than being switched to paying — charging existing users for something they joined for free reads as a bait-and-switch and risks the trust/word-of-mouth an early product depends on. The **beta tester flag** is the mechanism for this: flag every account created before monetization launches as beta/founding, and scope new paid tiers to bind only to accounts created after that point.
- **Public recipe pages with JSON-LD, so other apps can import from Tablewise** — the reciprocal of the URL-import feature (FR9/FR10): right now every recipe requires auth to view (`GET /recipes/:id`), so there's no public page for a `<script type="application/ld+json">` block to live on. Needs an unauthenticated recipe view plus schema.org `Recipe` markup on it. Deliberately after MVP, not part of FR9/10.

- **Live sync of shared grocery lists (socket/push)** — when one household member adds, checks off, or removes an item, the other member's open grocery list updates without a manual refresh. Follow-up to household accounts: the shared list is now live in the data model but not on screen, so someone standing in the store checking things off doesn't see what their partner just added from home. Transport (WebSocket vs. SSE vs. polling), auth, and scope (grocery list only vs. planner/recipes too) still to be designed.

## Carried over from earlier discussion

- **General-purpose (non-bread) recipe paste-and-parse importer** — [[proofr]]'s parser is committed to baker's-percentage structure, so it can't be pointed at arbitrary pasted recipes as-is; this would need to be a separate parser built for general recipe text.
- **Pantry inventory** — tracking what's actually currently on hand, distinct from the recommended-staples idea above; these two could eventually connect (e.g. don't recommend buying something already in inventory) but start as separate concerns.
- **Recipe ratings**
- **Recipe recommendations**
