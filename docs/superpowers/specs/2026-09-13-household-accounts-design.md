# Household accounts (joint account sharing)

## Problem

Today every user's recipes, weekly plans, and grocery lists are strictly
isolated by `owner_user_id`/`user_id`. This is correct and intentional
(confirmed by audit — no cross-user leakage bug exists), but it means two
people who cook together (e.g. a couple) can't share one plan or grocery
list; each maintains a separate copy.

This spec designs a "household" feature: a user can invite another
existing user by email to connect accounts. Once accepted, the two
accounts share one live weekly plan, one live grocery list, and one
combined recipe library, editable by both.

Already flagged (unscoped) in `docs/roadmap.md` under "Family account
feature" / "Plan sharing between users" — this spec reconciles those into
one concrete design.

## Goals

- Two users can request to connect; the target must already have an
  account (identified by email).
- Once connected, both users see and edit the exact same weekly plan,
  grocery list, and recipe library — live, not a one-time copy.
- A user can leave a household at any time, returning to a fresh empty
  solo state; the remaining member(s) keep the shared data.
- Login/auth stays entirely per-individual-account. Household membership
  is a data-sharing relationship, not a merged identity.
- Built so that raising the household size cap from 2 to N later requires
  no schema change — only removing a business-rule check.

## Non-goals (v1)

- No household size > 2 (enforced as an application rule, not a schema
  constraint — see above).
- No per-resource granular sharing controls (e.g. "share this recipe but
  not that one"). Sharing is all-or-nothing at the household level.
- No account/password merging. Each person keeps their own login.
- No UI for household admin roles — both members have equal permissions.

## Data model

### New tables

```sql
CREATE TABLE households (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE household_members (
  household_id uuid NOT NULL REFERENCES households(id) ON DELETE CASCADE,
  user_id uuid NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
  joined_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (household_id, user_id)
);

CREATE TABLE household_invites (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id uuid NOT NULL REFERENCES households(id) ON DELETE CASCADE,
  inviting_user_id uuid NOT NULL REFERENCES users(id),
  invited_user_id uuid NOT NULL REFERENCES users(id),
  status text NOT NULL CHECK (status IN ('pending', 'accepted', 'declined', 'canceled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  responded_at timestamptz
);
```

`household_members.user_id` is `UNIQUE`, so a user belongs to at most one
household — this is the "cap at 2" enforcement point plus the mechanism
that makes raising the cap later trivial (see below).

### Backfill

Every existing user gets a new solo household (one `households` row + one
`household_members` row) via migration. Going forward, `Signup` creates a
solo household for every new user in the same transaction as the `users`
insert — so "not connected to anyone" is always represented as "household
of 1," never a null/missing household. No code path needs to special-case
"no household."

### Changed tables

- **`weekly_plans`**: add `household_id uuid NOT NULL REFERENCES households(id)`,
  backfilled from each row's current owner's solo household. Drop
  `UNIQUE (user_id, week_start_date)`, add
  `UNIQUE (household_id, week_start_date)`. Keep the existing `user_id`
  column as "who created this plan" for audit/display, but it stops being
  the ownership/visibility boundary.
- **`grocery_lists`**: no direct schema change — it already scopes through
  `weekly_plan_id`, so once `weekly_plans` is household-scoped, grocery
  lists inherit that for free.
- **`recipes`**: no schema change. `owner_user_id` keeps meaning "who
  created it"; visibility/edit/delete checks broaden from
  `owner_user_id = $me` to `owner_user_id IN (SELECT user_id FROM
  household_members WHERE household_id = $myHouseholdID)`.

## Backend changes

### Recipes (`backend/internal/recipes/service.go`)

- `List`/`Get`: broaden the `owner_user_id = $1` clause to a household-member
  subquery (still `OR source_type = 'starter'`).
- `Update`/`Delete` ownership check (`checkOwnership`): same broadening —
  any household member can edit/delete any household member's recipes,
  consistent with "recipes become shared too."

### Plans (`backend/internal/plans/service.go`)

- Add a `householdIDForUser(ctx, tx, userID)` helper, used everywhere
  `user_id` is currently used as the scoping/ownership key.
- `GetOrCreateWeek`: upsert on `(household_id, week_start_date)` instead of
  `(user_id, week_start_date)`.
- `ListWeeks`, `checkPlanOwnership`, and slot mutations: compare against
  the caller's household_id instead of user_id.
- The plan-slot recipe-reference check
  (`owner_user_id = $2 OR source_type = 'starter'`) broadens the same way
  as recipes' own ownership check.

### Grocery (`backend/internal/grocery/`)

- `checkPlanOwnership`/`checkItemOwnership`: same household-based
  broadening, since both already route through `weekly_plans`.

### Household service (new package, e.g. `backend/internal/household/`)

Endpoints:
- `POST /household/invites {email}` — validates: target email has an
  account (clear error if not — "ask them to sign up first"); caller's
  household has room (< 2 members); target isn't already in a household
  of 2 (reject with a clear error, per your answer — no auto-replace).
  Creates a `pending` invite.
- `GET /household/invites` — lists the caller's pending sent and received
  invites.
- `POST /household/invites/:id/accept` — moves the invited user's
  membership row to the inviting household; the invitee's own prior
  household (their old solo one) is left behind, empty, and will be
  garbage-collected or simply orphaned (no members) — harmless to leave
  as an empty row.
- `POST /household/invites/:id/decline` / `.../cancel` — marks the invite
  declined/canceled.
- `POST /household/leave` — removes the caller from their current
  household and creates a brand-new empty solo household for them (per
  your answer: fresh start, shared data stays with the remaining
  member).

## Frontend changes

- New `/settings` route (no settings/account page exists today) +
  a nav entry to reach it.
- Settings page sections:
  - **Account**: email (read-only for v1).
  - **Household**: current member(s) if any; an "Invite by email" form;
    a list of pending sent/received invites with accept/decline/cancel
    actions; a "Leave household" action (with a confirmation, since it's
    a meaningful, hard-to-casually-undo action).
- `api.ts`: new functions for the household endpoints above.
- No changes needed to the planner/grocery-list pages' data-fetching
  logic itself (they already just call `GET` endpoints scoped to "the
  current user"; the backend now resolves that to "the current user's
  household" transparently) — though showing something like "shared with
  Jane" in the plan header would be a nice small addition, not required
  for v1.

## Testing

- Backend: new `household` package tests for invite create/accept/
  decline/cancel, the "already in a household" and "no account for that
  email" rejection paths, and the leave flow. Updated recipes/plans/
  grocery tests to cover: two household members can see/edit each
  other's data; a user outside the household still cannot.
- Frontend: new tests for the settings page (invite form, pending list,
  accept/decline, leave), following the existing RTL + mocked-`api`
  pattern used throughout the app.

## Open questions / deferred

- Whether to eventually show attribution ("added by Jane") on shared
  plan slots or grocery items — deferred, not required for v1.
- Cleanup of orphaned empty households left behind after someone joins
  another household — harmless to leave un-vacuumed for now; can add a
  cleanup job later if the table grows large.

## Effort estimate

This is a multi-day feature, not a bounded change: two new migrations
(household tables + backfill, weekly_plans household_id), permission-query
changes across three existing backend packages, a full new invite
subsystem (~5 endpoints), and new frontend surface (a settings page that
doesn't exist today, plus its nav entry). The household/member table
shape means raising the 2-person cap later is a one-line change, not a
migration.
