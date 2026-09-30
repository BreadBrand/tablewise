# Account deletion

## Purpose

A signed-in user can permanently delete their own account from Settings. Their
personal data is removed; data their household still uses is kept and passed to
the remaining member. It supports the terms-of-use and privacy work on the
roadmap, where users will expect to be able to leave and take their data with
them.

Success means: the user row and everything only they could see is gone, the
other household member loses nothing, no dangling rows or broken references
remain, and the user's devices are signed out.

## Decisions (agreed)

- **Shared data goes to the partner.** In a two-person household, the plans,
  grocery lists and recipes stay with the remaining member. If the user is
  alone in their household, everything they own is deleted.
- **Confirmation is the current password.** A stolen session token alone cannot
  delete an account. There is no email confirmation: Tablewise cannot send email
  and does not verify addresses, so it would only prove inbox access.
- **Deletion is immediate and permanent.** No grace period; recovery would need
  email.

## Current state that shapes the design

- `weekly_plans.user_id` is `ON DELETE CASCADE`, but plans are household data:
  uniqueness is `(household_id, week_start_date)` and `user_id` is only the
  creator. Deleting the user row would delete a partner's shared plans and
  grocery lists.
- `recipes.owner_user_id` is `ON DELETE SET NULL`. A deleted user's recipes
  would become ownerless, invisible to the partner (visibility is own-household
  or starter), yet still referenced by the partner's plan slots.
- `household_invites` references `users` (inviting and invited) with no
  `ON DELETE`, so a user with invite history cannot be deleted by removing the
  user row alone.
- Already cascading from `users`: `household_members`, `refresh_tokens`,
  `ingredient_merge_decisions`.
- `households` has no owner column; a solo household is an orphan once its only
  member is gone.

## Backend

### Endpoint

`DELETE /api/v1/account`, behind `RequireAuth`, body `{"password": "..."}`.

| Outcome | Status | Code |
|---|---|---|
| Deleted | 204, refresh cookie cleared | |
| Wrong password | **403** | `invalid_password` |
| Missing/invalid body | 400 | `invalid_body` |

Wrong password is deliberately **not 401**: the frontend treats every 401 as an
expired session and tries to refresh and retry, which would hide the error.

### Service: `auth.Service.DeleteAccount(ctx, userID, password)`

Lives in `auth` because it verifies the password and owns user lifecycle. It
needs household knowledge, so it does its household SQL directly inside its own
transaction instead of importing the household package (which already imports
`auth`).

One transaction. Locks are taken in the same order as `household.Accept`
(invite rows, then the user's membership row, then the household row) so the
two serialize instead of deadlocking:

1. Load the password hash and verify it. On mismatch return
   `ErrInvalidPassword` before changing anything.
2. Lock the user's invite rows (sent or received), their `household_members`
   row, their household row, and the partner's membership row (so a concurrent
   `Leave` by the partner waits). Find the partner, if any.
3. **Plans the user created, in any household.** Where that household has
   another member, set `weekly_plans.user_id` to that member. This covers the
   current household and any earlier one a partner still uses; without it the
   `user_id` cascade would delete a partner's plans and grocery lists.
4. **Recipes the user owns that a plan slot references.** Give each to a member
   (other than the user) of a household whose plan references it, so the people
   using it can still see, edit and delete it. Recipes are never shared between
   households, so in practice that is exactly one household.
5. **Remaining recipes the user owns:**
   - with a partner: give them to the partner;
   - solo: delete the ones no plan slot references. A recipe still referenced
     by a household that has no members is left to the existing `SET NULL`
     instead of failing the deletion on the slot's foreign key.
6. **Solo only:** delete every `weekly_plans` row with `household_id` = the
   user's household (this includes plans created by a former partner, which
   would otherwise block deleting the household row), then delete the
   household. Its membership and its invites go with it by cascade.
7. Delete the user's remaining invites (`household_invites` foreign keys to
   `users` do not cascade), then the user row. This cascades the membership,
   refresh tokens, merge decisions, and any plans from step 3 that had no
   other household member.
8. Commit, then disconnect the user's live-sync streams.

### No migration

`household_invites.household_id` already cascades, and the two user foreign
keys are removed by an explicit `DELETE` in step 7, so the schema is unchanged.

### Not changed

The global `ingredients` catalogue and ingredient-pair verdicts contain no user
reference and stay. Free-text ingredient names a user typed may remain in the
catalogue; they are not linked to the account afterwards.

## Frontend

- Settings page gets a "Delete account" section at the bottom.
- Button opens the existing confirm dialog pattern with: what is deleted, what
  passes to the household partner (shown only when the user has one), a password
  field, and a destructive confirm button disabled until a password is entered.
- `api.deleteAccount(password)` sends the request. A 403 `invalid_password`
  shows an inline error and keeps the dialog open.
- On 204: clear the in-memory token and auth state, then navigate to the landing
  page. No refresh attempt.

## Testing

Backend (real database, following the existing household/auth tests):

- solo user: user, household, plans, grocery lists and recipes are all gone
- two-person household: partner keeps plans, grocery lists and slots; recipes
  and plans are now owned by the partner; partner can still edit them
- wrong password: nothing changes, 403 `invalid_password`
- invites sent and received are removed; a user with invite history can be
  deleted; a cancelled invite from a former member does not block deleting a
  solo household
- refresh tokens no longer work afterwards
- solo household containing a plan created by a former partner is deleted
  without a foreign-key error
- plans and recipes of an earlier household whose partner remains survive and
  belong to that partner
- solo user whose old recipe is still used by a former partner's plan: deletion
  succeeds, the recipe now belongs to the former partner, who can open and edit
  it, and their slot is intact
- concurrent `Leave`/`Accept` racing a delete ends in a consistent state
- handler: 204 + cleared cookie, 403 code, 400, and unauthenticated request

Frontend: dialog shows the partner note only with a partner, wrong-password
error keeps the dialog open, success clears auth and navigates.

## Out of scope / follow-ups

- **Email confirmation** as an alternative to the password, for users who forgot
  it. Revisit when email exists for password reset.
- Password reset, data export, and rate limiting of password attempts (login has
  none either).
- Tidying orphaned households left behind by `Leave`.
