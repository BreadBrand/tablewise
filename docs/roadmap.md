# Tablewise — Post-MVP Roadmap

Feature ideas captured for after the MVP ships. Items under "High priority" are needed before public launch; everything else is not yet scoped, designed, or prioritized against each other — this is a holding place so ideas raised along the way don't get lost.

## High priority

- **Terms of use (before public launch)** — no ToS exists yet. Needs, at minimum: a license for user-submitted recipes (users keep ownership, grant Tablewise permission to store and display them, and warrant they have the right to post them); a copyright/DMCA takedown policy (register a DMCA agent with the Copyright Office for safe-harbor protection); acceptable use and termination; disclaimers (allergens, food safety, "as is", limitation of liability). A privacy policy ships alongside it, written for what Tablewise actually collects. Have an attorney review, or use a generator as a starting point.
- **Starter recipe licensing** — 35 `source_type = 'starter'` recipes are seeded. The 7 adapted from *Sip & Feast: Family Favorite Recipes* (James Delmage & Tara Boerum, Sip and Feast, Inc.) must not ship as-is: either get written permission from the publisher, rewrite the steps in our own words, or replace them. The 5 EatingWell/Cooking Light/Diabetic Living recipes and the 1 Tastes Better From Scratch recipe should be spot-checked too. Fix the seed/migration source, not just the dev DB, and keep `attribution_name`/`attribution_url` populated.

## Newly captured

- **Pantry stock recommendations** — based on the recipes in a user's library, suggest staple spices/oils/pantry items worth keeping on hand (distinct from tracking actual current stock — see "pantry inventory" below).
- **Sunday/Thursday food-prep guidance** — based on the week's planned recipes, tell the user what to prep on Sunday to cover Monday–Thursday, and what to prep on Thursday to cover Friday–Sunday. Possibly split the grocery list along the same lines (a Sunday shop vs. a Thursday shop).
- **Filter recipes by prep time or total time** — in the recipe library/picker. Alongside time, filter by meal "character" tags: seasonal, crock pot, sick-day meals, easy meals, and high-effort/high-payoff.
- **Randomize meal planning button, with an edit step** — auto-fill the week's plan from the recipe library, then let the user tweak individual slots before committing, rather than assigning every slot by hand.
- **Color-coded identity for household members** — give each member of a household a color so it's clear at a glance who added a grocery item or planned a slot. Deferred from the household-accounts v1 (see "Open questions" in `docs/superpowers/specs/2026-09-13-household-accounts-design.md`, which lists attribution as not required for v1).
- **Paid accounts, with early users grandfathered in** — don't monetize until there are users; when pricing does launch, everyone who signed up beforehand keeps free (or "founding") access rather than being switched to paying — charging existing users for something they joined for free reads as a bait-and-switch and risks the trust/word-of-mouth an early product depends on. The **beta tester flag** is the mechanism for this: flag every account created before monetization launches as beta/founding, and scope new paid tiers to bind only to accounts created after that point.
- **Public recipe pages with JSON-LD, so other apps can import from Tablewise** — the reciprocal of the URL-import feature (FR9/FR10): right now every recipe requires auth to view (`GET /recipes/:id`), so there's no public page for a `<script type="application/ld+json">` block to live on. Needs an unauthenticated recipe view plus schema.org `Recipe` markup on it. Deliberately after MVP, not part of FR9/10.

## Carried over from earlier discussion

- **General-purpose (non-bread) recipe paste-and-parse importer** — [[proofr]]'s parser is committed to baker's-percentage structure, so it can't be pointed at arbitrary pasted recipes as-is; this would need to be a separate parser built for general recipe text.
- **Pantry inventory** — tracking what's actually currently on hand, distinct from the recommended-staples idea above; these two could eventually connect (e.g. don't recommend buying something already in inventory) but start as separate concerns.
- **Recipe ratings**
- **Recipe recommendations**
