# Account Deletion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A signed-in user can permanently delete their own account from Settings; shared household data passes to the remaining member.

**Architecture:** One `auth.Service.DeleteAccount` transaction verifies the password, locks the affected rows in the same order as `household.Accept`, hands plans and recipes to the people still using them, deletes the solo household if nobody else is in it, then deletes the user. `DELETE /api/v1/account` exposes it (wrong password is 403, never 401). Settings gets a dialog that asks for the password.

**Tech Stack:** Go 1.x + pgx + Postgres (real-DB tests), React + Vite + TanStack Query + vitest/Testing Library.

**Spec:** `docs/superpowers/specs/2026-09-30-account-deletion-design.md`

## Global Constraints

- Work in the worktree `~/Dev/tablewise-wt/account-deletion`, branch `account-deletion`. Never touch `~/Dev/tablewise`.
- One commit per task. Commit messages end with `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`.
- Wrong password returns **403** with code `invalid_password`. Never 401: the frontend treats every 401 as an expired session and retries after a refresh.
- No schema migration. `household_invites` user foreign keys do not cascade, so invites are deleted explicitly.
- Backend tests use the real dev Postgres. Run them serially: `go test -count=1 -p 1 ...`. A worktree needs `.env` linked: `ln -sf ~/Dev/tablewise/.env ~/Dev/tablewise-wt/account-deletion/.env` (already done), otherwise DB tests silently skip.
- Lock order inside `DeleteAccount` must be: invite rows, the user's `household_members` row, the household row, the partner's `household_members` row. This matches `household.Accept` and prevents deadlocks.
- Frontend: no new dependencies; reuse `Modal`, global `button.danger`, `.error-text`, and the CSS tokens (`--space-*`, `--danger`).

## Review Focus

Failure modes the spec implies but a straightforward build would not exercise. Each has a test in the task named.

1. Partner leaves the household at the same moment the user is deleted (Task 3): both calls succeed, the partner always still has a household, and nothing is half-deleted.
2. A password longer than bcrypt's 72-byte limit, or otherwise unusable, is a normal "wrong password" (403), not a 500 (Task 1).
3. Deleting the same account twice (double click, retry) gives "user not found" (404), not a 500 (Task 1, Task 4).
4. A brand-new account with no plans, recipes or invites deletes cleanly (Task 1).
5. The partner's own "keep separate" merge decisions survive the user's deletion while the user's are removed (Task 2).

---

### Task 1: `DeleteAccount` service, solo case

**Files:**
- Create: `backend/internal/auth/delete_account.go`
- Create: `backend/internal/auth/delete_account_test.go`
- Modify: `backend/internal/auth/service.go` (Service struct, `WithDisconnector`)

**Interfaces:**
- Consumes: `CheckPassword(hash, password string) error` (password.go), `Service.pool`, test helpers `newTestService(t) *Service`, `signupTestUser(t, svc) (email, password string, result AuthResult)`, `uniqueEmail`, `cleanupUser` (service_test.go / login_test.go).
- Produces:
  - `var ErrInvalidPassword = errors.New("password is incorrect")`
  - `var ErrUserNotFound = errors.New("user not found")`
  - `type SessionDisconnector interface { DisconnectUser(userID uuid.UUID) }`
  - `func (s *Service) WithDisconnector(d SessionDisconnector) *Service`
  - `func (s *Service) DeleteAccount(ctx context.Context, userID uuid.UUID, password string) error`
  - Test helpers in `delete_account_test.go`: `rowExists`, `userHousehold`, `insertHousehold`, `moveToHousehold`, `insertRecipe`, `insertPlan`, `insertSlot`, `insertList`, `recordingDisconnector` (used by Task 2).

- [ ] **Step 1: Write the failing tests**

Create `backend/internal/auth/delete_account_test.go`:

```go
package auth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func rowExists(t *testing.T, pool *pgxpool.Pool, query string, args ...any) bool {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(context.Background(), "SELECT EXISTS ("+query+")", args...).Scan(&exists); err != nil {
		t.Fatalf("checking %q: %v", query, err)
	}
	return exists
}

func userHousehold(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&id); err != nil {
		t.Fatalf("household of %v: %v", userID, err)
	}
	return id
}

// insertHousehold makes a household with no members (an orphan), cleaned up
// when the test ends.
func insertHousehold(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO households DEFAULT VALUES RETURNING id`).Scan(&id); err != nil {
		t.Fatalf("creating household: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM weekly_plans WHERE household_id = $1`, id)
		_, _ = pool.Exec(context.Background(), `DELETE FROM households WHERE id = $1`, id)
	})
	return id
}

// moveToHousehold puts userID into householdID by raw SQL, the way a completed
// invite would.
func moveToHousehold(t *testing.T, pool *pgxpool.Pool, userID, householdID uuid.UUID) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `UPDATE household_members SET household_id = $1 WHERE user_id = $2`, householdID, userID); err != nil {
		t.Fatalf("moving %v into %v: %v", userID, householdID, err)
	}
}

func insertRecipe(t *testing.T, pool *pgxpool.Pool, owner *uuid.UUID, title string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO recipes (owner_user_id, title, instructions, servings, source_type)
		 VALUES ($1, $2, ARRAY['N/A'], 1, 'manual') RETURNING id`, owner, title).Scan(&id)
	if err != nil {
		t.Fatalf("creating recipe: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM plan_slots WHERE recipe_id = $1`, id)
		_, _ = pool.Exec(context.Background(), `DELETE FROM recipes WHERE id = $1`, id)
	})
	return id
}

func insertPlan(t *testing.T, pool *pgxpool.Pool, createdBy, householdID uuid.UUID, weekStart string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date) VALUES ($1, $2, $3) RETURNING id`,
		createdBy, householdID, weekStart).Scan(&id)
	if err != nil {
		t.Fatalf("creating plan: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM weekly_plans WHERE id = $1`, id) })
	return id
}

func insertSlot(t *testing.T, pool *pgxpool.Pool, planID, recipeID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO plan_slots (weekly_plan_id, day_of_week, meal_type, slot_order, recipe_id, servings_multiplier)
		 VALUES ($1, 0, 'dinner', 0, $2, 1) RETURNING id`, planID, recipeID).Scan(&id)
	if err != nil {
		t.Fatalf("creating slot: %v", err)
	}
	return id
}

func insertList(t *testing.T, pool *pgxpool.Pool, planID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO grocery_lists (weekly_plan_id) VALUES ($1) RETURNING id`, planID).Scan(&id); err != nil {
		t.Fatalf("creating grocery list: %v", err)
	}
	return id
}

type recordingDisconnector struct {
	mu  sync.Mutex
	ids []uuid.UUID
}

func (r *recordingDisconnector) DisconnectUser(id uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ids = append(r.ids, id)
}

func (r *recordingDisconnector) disconnected() []uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]uuid.UUID(nil), r.ids...)
}

func TestDeleteAccount_WrongPasswordChangesNothing(t *testing.T) {
	svc := newTestService(t)
	rec := &recordingDisconnector{}
	svc.WithDisconnector(rec)
	_, _, res := signupTestUser(t, svc)

	err := svc.DeleteAccount(context.Background(), res.User.ID, "not-the-password")
	if !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("DeleteAccount error = %v, want ErrInvalidPassword", err)
	}
	if !rowExists(t, svc.pool, `SELECT 1 FROM users WHERE id = $1`, res.User.ID) {
		t.Error("the user was deleted despite the wrong password")
	}
	if got := rec.disconnected(); len(got) != 0 {
		t.Errorf("streams were disconnected %v after a failed delete", got)
	}
}

func TestDeleteAccount_PasswordOverBcryptLimitIsJustWrong(t *testing.T) {
	svc := newTestService(t)
	_, _, res := signupTestUser(t, svc)

	err := svc.DeleteAccount(context.Background(), res.User.ID, strings.Repeat("x", 100))
	if !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("DeleteAccount error = %v, want ErrInvalidPassword (not a 500)", err)
	}
}

func TestDeleteAccount_UnknownUserIsNotFound(t *testing.T) {
	svc := newTestService(t)

	err := svc.DeleteAccount(context.Background(), uuid.New(), "whatever-password")
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("DeleteAccount error = %v, want ErrUserNotFound", err)
	}
}

func TestDeleteAccount_DeletingTwiceTheSecondIsNotFound(t *testing.T) {
	svc := newTestService(t)
	_, password, res := signupTestUser(t, svc)

	if err := svc.DeleteAccount(context.Background(), res.User.ID, password); err != nil {
		t.Fatalf("first DeleteAccount: %v", err)
	}
	if err := svc.DeleteAccount(context.Background(), res.User.ID, password); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("second DeleteAccount error = %v, want ErrUserNotFound", err)
	}
}

func TestDeleteAccount_BrandNewAccountDeletesCleanly(t *testing.T) {
	svc := newTestService(t)
	rec := &recordingDisconnector{}
	svc.WithDisconnector(rec)
	_, password, res := signupTestUser(t, svc)
	household := userHousehold(t, svc.pool, res.User.ID)

	if err := svc.DeleteAccount(context.Background(), res.User.ID, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if rowExists(t, svc.pool, `SELECT 1 FROM users WHERE id = $1`, res.User.ID) {
		t.Error("user row still exists")
	}
	if rowExists(t, svc.pool, `SELECT 1 FROM households WHERE id = $1`, household) {
		t.Error("the user's solo household still exists")
	}
	if got := rec.disconnected(); len(got) != 1 || got[0] != res.User.ID {
		t.Errorf("disconnected = %v, want exactly [%v]", got, res.User.ID)
	}
}

func TestDeleteAccount_SoloUserLosesEverythingTheyOwned(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	uid := res.User.ID
	household := userHousehold(t, pool, uid)

	recipe := insertRecipe(t, pool, &uid, "Mine")
	plan := insertPlan(t, pool, uid, household, "2026-09-06")
	insertSlot(t, pool, plan, recipe)
	list := insertList(t, pool, plan)

	// A plan in the same household created by someone who has since left.
	_, _, formerPartner := signupTestUser(t, svc)
	formerPlan := insertPlan(t, pool, formerPartner.User.ID, household, "2026-09-13")

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	for _, gone := range []struct {
		name, query string
		id          uuid.UUID
	}{
		{"user", `SELECT 1 FROM users WHERE id = $1`, uid},
		{"household", `SELECT 1 FROM households WHERE id = $1`, household},
		{"plan", `SELECT 1 FROM weekly_plans WHERE id = $1`, plan},
		{"plan slots", `SELECT 1 FROM plan_slots WHERE weekly_plan_id = $1`, plan},
		{"grocery list", `SELECT 1 FROM grocery_lists WHERE id = $1`, list},
		{"recipe", `SELECT 1 FROM recipes WHERE id = $1`, recipe},
		{"former partner's plan", `SELECT 1 FROM weekly_plans WHERE id = $1`, formerPlan},
	} {
		if rowExists(t, pool, gone.query, gone.id) {
			t.Errorf("%s still exists after deleting a solo account", gone.name)
		}
	}
	if !rowExists(t, pool, `SELECT 1 FROM users WHERE id = $1`, formerPartner.User.ID) {
		t.Error("the former partner's account was deleted too")
	}
}

func TestDeleteAccount_RemovesInvitesSentAndReceived(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	uid := res.User.ID
	household := userHousehold(t, pool, uid)
	_, _, invitee := signupTestUser(t, svc)
	_, _, inviter := signupTestUser(t, svc)
	inviterHousehold := userHousehold(t, pool, inviter.User.ID)
	_, _, former := signupTestUser(t, svc)

	for _, row := range []struct {
		household, from, to uuid.UUID
		status           string
	}{
		{household, uid, invitee.User.ID, "pending"},                 // sent by the user
		{inviterHousehold, inviter.User.ID, uid, "pending"},          // received by the user
		{household, former.User.ID, invitee.User.ID, "canceled"},     // old invite from a former member of this household
	} {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO household_invites (household_id, inviting_user_id, invited_user_id, status) VALUES ($1, $2, $3, $4)`,
			row.household, row.from, row.to, row.status); err != nil {
			t.Fatalf("inserting invite: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM household_invites WHERE inviting_user_id = ANY($1)`, []uuid.UUID{inviter.User.ID, former.User.ID})
	})

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount (a user with invite history must be deletable): %v", err)
	}
	if rowExists(t, pool, `SELECT 1 FROM household_invites WHERE inviting_user_id = $1 OR invited_user_id = $1`, uid) {
		t.Error("an invite referencing the deleted user remains")
	}
	for _, id := range []uuid.UUID{invitee.User.ID, inviter.User.ID, former.User.ID} {
		if !rowExists(t, pool, `SELECT 1 FROM users WHERE id = $1`, id) {
			t.Errorf("user %v was deleted along with the invite", id)
		}
	}
	if !rowExists(t, pool, `SELECT 1 FROM households WHERE id = $1`, inviterHousehold) {
		t.Error("the inviter's household was deleted")
	}
}

func TestDeleteAccount_RefreshTokensStopWorking(t *testing.T) {
	svc := newTestService(t)
	_, password, res := signupTestUser(t, svc)

	if err := svc.DeleteAccount(context.Background(), res.User.ID, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if _, err := svc.RefreshAccessToken(context.Background(), res.RefreshToken); !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Errorf("RefreshAccessToken after deletion = %v, want ErrRefreshTokenInvalid", err)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd backend && go vet ./internal/auth`
Expected: FAIL to compile — `svc.WithDisconnector undefined`, `ErrInvalidPassword undefined`, `svc.DeleteAccount undefined`.

- [ ] **Step 3: Write the implementation**

In `backend/internal/auth/service.go`, add a field and the option. Change the struct:

```go
type Service struct {
	pool            *pgxpool.Pool
	jwtSecret       []byte
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
	disconnector    SessionDisconnector
}
```

Create `backend/internal/auth/delete_account.go`:

```go
package auth

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalidPassword = errors.New("password is incorrect")
	ErrUserNotFound    = errors.New("user not found")
)

// SessionDisconnector closes a user's open live-sync streams. After an account
// is deleted there is nobody to stream to.
type SessionDisconnector interface {
	DisconnectUser(userID uuid.UUID)
}

// WithDisconnector attaches a SessionDisconnector and returns the service for
// chaining. Optional: nil makes disconnecting a no-op.
func (s *Service) WithDisconnector(d SessionDisconnector) *Service {
	s.disconnector = d
	return s
}

// DeleteAccount permanently deletes userID after re-checking their password.
// See docs/superpowers/specs/2026-09-30-account-deletion-design.md for what
// happens to shared household data.
func (s *Service) DeleteAccount(ctx context.Context, userID uuid.UUID, password string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var passwordHash string
	if err := tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&passwordHash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUserNotFound
		}
		return err
	}
	// Any failure to verify (wrong password, or one bcrypt cannot even hash such
	// as over 72 bytes) is simply "wrong password".
	if CheckPassword(passwordHash, password) != nil {
		return ErrInvalidPassword
	}

	householdID, partnerID, err := lockAccountRows(ctx, tx, userID)
	if err != nil {
		return err
	}

	if partnerID == nil {
		if err := deleteSoloHousehold(ctx, tx, userID, householdID); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM household_invites WHERE inviting_user_id = $1 OR invited_user_id = $1`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	if s.disconnector != nil {
		s.disconnector.DisconnectUser(userID)
	}
	return nil
}

// lockAccountRows takes the row locks DeleteAccount needs, in the same order
// household.Accept uses (invites, membership, household) so the two serialize
// instead of deadlocking, then the partner's membership row so a concurrent
// Leave by the partner waits for this transaction. It returns the user's
// household and their partner, or nil when they are alone.
func lockAccountRows(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (householdID uuid.UUID, partnerID *uuid.UUID, err error) {
	if _, err = tx.Exec(ctx,
		`SELECT id FROM household_invites WHERE inviting_user_id = $1 OR invited_user_id = $1 ORDER BY id FOR UPDATE`, userID); err != nil {
		return uuid.Nil, nil, err
	}
	if err = tx.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1 FOR UPDATE`, userID).Scan(&householdID); err != nil {
		return uuid.Nil, nil, err
	}
	if _, err = tx.Exec(ctx, `SELECT 1 FROM households WHERE id = $1 FOR UPDATE`, householdID); err != nil {
		return uuid.Nil, nil, err
	}

	var partner uuid.UUID
	err = tx.QueryRow(ctx,
		`SELECT user_id FROM household_members WHERE household_id = $1 AND user_id <> $2 FOR UPDATE`,
		householdID, userID).Scan(&partner)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return householdID, nil, nil
	case err != nil:
		return uuid.Nil, nil, err
	}
	return householdID, &partner, nil
}

// deleteSoloHousehold removes everything in a household whose only member is
// the user: all its plans (including ones a former member created, which would
// otherwise block deleting the household row), the user's recipes that no plan
// slot still references, and the household itself (its membership and invites
// go by cascade). A recipe still referenced from a household with no members is
// left to the existing ON DELETE SET NULL rather than failing the deletion on
// the slot's foreign key.
func deleteSoloHousehold(ctx context.Context, tx pgx.Tx, userID, householdID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM weekly_plans WHERE household_id = $1`, householdID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM recipes WHERE owner_user_id = $1
		   AND NOT EXISTS (SELECT 1 FROM plan_slots ps WHERE ps.recipe_id = recipes.id)`, userID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM households WHERE id = $1`, householdID)
	return err
}
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd backend && go test -race -count=1 -p 1 -run DeleteAccount ./internal/auth`
Expected: PASS (all `TestDeleteAccount_*`).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/auth
git commit -m "feat(auth): add DeleteAccount for users who are alone in their household

Re-checks the password, locks rows in household.Accept's order, then removes
the user's plans, unreferenced recipes, invites and household.

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>"
```

---

### Task 2: Hand shared data to the people still using it

**Files:**
- Modify: `backend/internal/auth/delete_account.go`
- Modify: `backend/internal/auth/delete_account_test.go`

**Interfaces:**
- Consumes: Task 1's `lockAccountRows` (returns `householdID uuid.UUID, partnerID *uuid.UUID`), `deleteSoloHousehold`, and the test helpers `insertHousehold`, `moveToHousehold`, `insertRecipe`, `insertPlan`, `insertSlot`, `insertList`, `rowExists`, `userHousehold`.
- Produces: `func handOffSharedData(ctx context.Context, tx pgx.Tx, userID uuid.UUID, partnerID *uuid.UUID) error` (unexported; called by `DeleteAccount` before the solo check).

- [ ] **Step 1: Write the failing tests**

Append to `delete_account_test.go`:

```go
func ownerOf(t *testing.T, pool *pgxpool.Pool, recipeID uuid.UUID) *uuid.UUID {
	t.Helper()
	var owner *uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT owner_user_id FROM recipes WHERE id = $1`, recipeID).Scan(&owner); err != nil {
		t.Fatalf("owner of recipe %v: %v", recipeID, err)
	}
	return owner
}

func creatorOf(t *testing.T, pool *pgxpool.Pool, planID uuid.UUID) uuid.UUID {
	t.Helper()
	var creator uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT user_id FROM weekly_plans WHERE id = $1`, planID).Scan(&creator); err != nil {
		t.Fatalf("creator of plan %v: %v", planID, err)
	}
	return creator
}

func TestDeleteAccount_PartnerKeepsThePlansGroceryListAndRecipes(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	_, _, partnerRes := signupTestUser(t, svc)
	uid, partner := res.User.ID, partnerRes.User.ID
	shared := userHousehold(t, pool, uid)
	moveToHousehold(t, pool, partner, shared)

	usedRecipe := insertRecipe(t, pool, &uid, "Used in the plan")
	unusedRecipe := insertRecipe(t, pool, &uid, "Not planned")
	plan := insertPlan(t, pool, uid, shared, "2026-09-06")
	slot := insertSlot(t, pool, plan, usedRecipe)
	list := insertList(t, pool, plan)

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	if !rowExists(t, pool, `SELECT 1 FROM households WHERE id = $1`, shared) {
		t.Fatal("the shared household was deleted")
	}
	if !rowExists(t, pool, `SELECT 1 FROM plan_slots WHERE id = $1`, slot) {
		t.Error("the partner lost a plan slot")
	}
	if !rowExists(t, pool, `SELECT 1 FROM grocery_lists WHERE id = $1`, list) {
		t.Error("the partner lost the grocery list")
	}
	if got := creatorOf(t, pool, plan); got != partner {
		t.Errorf("plan creator = %v, want the partner %v", got, partner)
	}
	for name, recipe := range map[string]uuid.UUID{"used": usedRecipe, "unused": unusedRecipe} {
		if got := ownerOf(t, pool, recipe); got == nil || *got != partner {
			t.Errorf("the %s recipe owner = %v, want the partner %v", name, got, partner)
		}
	}
	if userHousehold(t, pool, partner) != shared {
		t.Error("the partner is no longer in the shared household")
	}
}

func TestDeleteAccount_FormerHouseholdKeepsPlansAndRecipesItStillUses(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	_, _, formerPartnerRes := signupTestUser(t, svc)
	uid, formerPartner := res.User.ID, formerPartnerRes.User.ID
	// The user left this household earlier; the former partner stayed and still
	// plans with things the user created.
	formerHousehold := userHousehold(t, pool, formerPartner)

	recipe := insertRecipe(t, pool, &uid, "Still on the old plan")
	plan := insertPlan(t, pool, uid, formerHousehold, "2026-09-06")
	slot := insertSlot(t, pool, plan, recipe)
	list := insertList(t, pool, plan)

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	if !rowExists(t, pool, `SELECT 1 FROM weekly_plans WHERE id = $1`, plan) ||
		!rowExists(t, pool, `SELECT 1 FROM plan_slots WHERE id = $1`, slot) ||
		!rowExists(t, pool, `SELECT 1 FROM grocery_lists WHERE id = $1`, list) {
		t.Fatal("the former household lost a plan, slot or grocery list it was still using")
	}
	if got := creatorOf(t, pool, plan); got != formerPartner {
		t.Errorf("plan creator = %v, want the former partner %v", got, formerPartner)
	}
	if got := ownerOf(t, pool, recipe); got == nil || *got != formerPartner {
		t.Errorf("recipe owner = %v, want the former partner %v, who can now open and edit it", got, formerPartner)
	}
}

func TestDeleteAccount_RecipeUsedOnlyByAHouseholdWithNoMembersDoesNotBlockDeletion(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	_, _, otherRes := signupTestUser(t, svc)
	uid := res.User.ID

	orphan := insertHousehold(t, pool)
	recipe := insertRecipe(t, pool, &uid, "Referenced from an abandoned household")
	plan := insertPlan(t, pool, otherRes.User.ID, orphan, "2026-09-06")
	insertSlot(t, pool, plan, recipe)

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount failed on the slot's foreign key: %v", err)
	}
	if !rowExists(t, pool, `SELECT 1 FROM recipes WHERE id = $1`, recipe) {
		t.Error("the recipe was deleted while a plan slot still references it")
	}
	if got := ownerOf(t, pool, recipe); got != nil {
		t.Errorf("recipe owner = %v, want none", *got)
	}
}

func TestDeleteAccount_OnlyTheDeletedUsersMergeDecisionsGo(t *testing.T) {
	svc := newTestService(t)
	pool := svc.pool
	_, password, res := signupTestUser(t, svc)
	_, _, partnerRes := signupTestUser(t, svc)
	uid, partner := res.User.ID, partnerRes.User.ID
	moveToHousehold(t, pool, partner, userHousehold(t, pool, uid))

	var a, b uuid.UUID
	for _, id := range []*uuid.UUID{&a, &b} {
		if err := pool.QueryRow(context.Background(),
			`INSERT INTO ingredients (name) VALUES ($1) RETURNING id`, "del-test-"+uuid.NewString()).Scan(id); err != nil {
			t.Fatalf("creating ingredient: %v", err)
		}
		ingredient := *id
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM ingredients WHERE id = $1`, ingredient) })
	}
	lo, hi := a, b
	if lo.String() > hi.String() {
		lo, hi = hi, lo
	}
	for _, owner := range []uuid.UUID{uid, partner} {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO ingredient_merge_decisions (user_id, ingredient_a_id, ingredient_b_id, decision) VALUES ($1, $2, $3, 'separate')`,
			owner, lo, hi); err != nil {
			t.Fatalf("inserting merge decision: %v", err)
		}
	}

	if err := svc.DeleteAccount(context.Background(), uid, password); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if rowExists(t, pool, `SELECT 1 FROM ingredient_merge_decisions WHERE user_id = $1`, uid) {
		t.Error("the deleted user's merge decision remains")
	}
	if !rowExists(t, pool, `SELECT 1 FROM ingredient_merge_decisions WHERE user_id = $1`, partner) {
		t.Error("the partner's merge decision was removed")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd backend && go test -count=1 -p 1 -run "DeleteAccount_(Partner|FormerHousehold|RecipeUsedOnly|OnlyTheDeleted)" ./internal/auth`
Expected: FAIL — `PartnerKeepsThePlans…` ("the partner lost a plan slot", user-id cascade deleted the plan) and `FormerHouseholdKeeps…` fail. `RecipeUsedOnly…` and `OnlyTheDeleted…` may already pass; that is fine, they pin behavior that must not regress.

If the `ingredient_merge_decisions` column list differs from the INSERT above, read `backend/migrations/000016_create_ingredient_merge_decisions.up.sql` and adjust the column names in the test only.

- [ ] **Step 3: Write the implementation**

In `delete_account.go`, call the hand-off between locking and the solo check. Change that part of `DeleteAccount` to:

```go
	householdID, partnerID, err := lockAccountRows(ctx, tx, userID)
	if err != nil {
		return err
	}

	if err := handOffSharedData(ctx, tx, userID, partnerID); err != nil {
		return err
	}
	if partnerID == nil {
		if err := deleteSoloHousehold(ctx, tx, userID, householdID); err != nil {
			return err
		}
	}
```

Add the function:

```go
// handOffSharedData gives plans and recipes the user created to the people who
// still use them, so deleting the user row (plans cascade on user_id, recipes
// would be orphaned) does not take a household's data with it.
func handOffSharedData(ctx context.Context, tx pgx.Tx, userID uuid.UUID, partnerID *uuid.UUID) error {
	// Plans the user created, in any household that has another member: the
	// current one and any earlier one a partner stayed in.
	if _, err := tx.Exec(ctx,
		`UPDATE weekly_plans wp SET user_id = m.user_id
		 FROM (SELECT DISTINCT ON (household_id) household_id, user_id
		       FROM household_members WHERE user_id <> $1
		       ORDER BY household_id, user_id) m
		 WHERE wp.user_id = $1 AND wp.household_id = m.household_id`, userID); err != nil {
		return err
	}

	// Recipes the user owns that some household's plan still uses go to a
	// member of that household. Recipes are not shared between households, so
	// in practice there is exactly one.
	if _, err := tx.Exec(ctx,
		`UPDATE recipes r SET owner_user_id = m.user_id
		 FROM (SELECT DISTINCT ON (ps.recipe_id) ps.recipe_id, hm.user_id
		       FROM plan_slots ps
		       JOIN recipes ro ON ro.id = ps.recipe_id AND ro.owner_user_id = $1
		       JOIN weekly_plans wp ON wp.id = ps.weekly_plan_id
		       JOIN household_members hm ON hm.household_id = wp.household_id AND hm.user_id <> $1
		       ORDER BY ps.recipe_id, hm.user_id) m
		 WHERE r.id = m.recipe_id`, userID); err != nil {
		return err
	}

	// Everything else the user owns goes to their partner, if they have one.
	// (Alone, deleteSoloHousehold removes what is left.)
	if partnerID != nil {
		if _, err := tx.Exec(ctx, `UPDATE recipes SET owner_user_id = $1 WHERE owner_user_id = $2`, *partnerID, userID); err != nil {
			return err
		}
	}
	return nil
}
```

- [ ] **Step 4: Run all auth tests**

Run: `cd backend && go test -race -count=1 -p 1 ./internal/auth`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/auth
git commit -m "feat(auth): hand a deleted user's plans and recipes to the people still using them

Plans cascade on user_id and recipes would be orphaned, so both go to a
remaining member of the household that uses them before the user row is
deleted. Covers the current partner and a household the user left earlier.

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>"
```

---

### Task 3: Race test against `Leave`

**Files:**
- Modify: `backend/internal/household/service_test.go`

**Interfaces:**
- Consumes: `auth.NewService(pool *pgxpool.Pool, jwtSecret []byte, accessTTL, refreshTTL time.Duration) *auth.Service`, `(*auth.Service).Signup(ctx, email, password, userAgent string) (auth.AuthResult, error)`, `(*auth.Service).DeleteAccount`, `household.Service` `Invite`, `Accept`, `Leave`, `HouseholdIDForUser`, and the package's existing `testPool(t)`.
- Produces: nothing new (a test).

- [ ] **Step 1: Write the test**

Append to `backend/internal/household/service_test.go` (add `"fmt"`, `"time"` to the imports if missing):

```go
// Deleting an account while the partner leaves at the same moment must end in
// one of two consistent states: the partner left first (they have a fresh
// household, the deleted user's household is gone) or the delete came first
// (the partner still owns the shared data). Never an error, never a partner
// with no household.
func TestDeleteAccount_RacingAPartnerLeavingStaysConsistent(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	authSvc := auth.NewService(pool, []byte("test-secret"), 15*time.Minute, time.Hour)

	signup := func(label string) (uuid.UUID, string, string) {
		email := fmt.Sprintf("race-%s-%s@example.com", label, uuid.NewString())
		res, err := authSvc.Signup(context.Background(), email, "correct-horse-battery-staple", "test")
		if err != nil {
			t.Fatalf("Signup: %v", err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, res.User.ID) })
		return res.User.ID, email, "correct-horse-battery-staple"
	}

	for round := 0; round < 10; round++ {
		leaver, _, leaverPassword := signup("deleter")
		partner, partnerEmail, _ := signup("partner")

		invite, err := svc.Invite(context.Background(), leaver, partnerEmail)
		if err != nil {
			t.Fatalf("round %d Invite: %v", round, err)
		}
		if _, err := svc.Accept(context.Background(), partner, invite.ID); err != nil {
			t.Fatalf("round %d Accept: %v", round, err)
		}

		var wg sync.WaitGroup
		var deleteErr, leaveErr error
		start := make(chan struct{})
		wg.Add(2)
		go func() { defer wg.Done(); <-start; deleteErr = authSvc.DeleteAccount(context.Background(), leaver, leaverPassword) }()
		go func() { defer wg.Done(); <-start; leaveErr = svc.Leave(context.Background(), partner) }()
		close(start)
		wg.Wait()

		if deleteErr != nil || leaveErr != nil {
			t.Fatalf("round %d: DeleteAccount error = %v, Leave error = %v, want both nil", round, deleteErr, leaveErr)
		}
		if _, err := svc.HouseholdIDForUser(context.Background(), partner); err != nil {
			t.Fatalf("round %d: the partner has no household afterwards: %v", round, err)
		}
		var stillThere bool
		if err := pool.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, leaver).Scan(&stillThere); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if stillThere {
			t.Fatalf("round %d: the deleted user still exists", round)
		}
	}
}
```

Add imports `"sync"` (already present from earlier tests), `"tablewise/backend/internal/auth"` (already imported by `service.go`, add to the test file's import block), `"fmt"`, `"time"` as needed.

- [ ] **Step 2: Run the test**

Run: `cd backend && go test -race -count=3 -p 1 -run DeleteAccount_Racing ./internal/household`
Expected: PASS. If it reports a deadlock (`40P01`) or `Leave` errors, the lock order in `lockAccountRows` does not match `household.Accept`/`Leave`; fix `lockAccountRows`, do not loosen the test.

- [ ] **Step 3: Commit**

```bash
git add backend/internal/household/service_test.go
git commit -m "test(household): deleting an account while the partner leaves stays consistent

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>"
```

---

### Task 4: HTTP endpoint and wiring

**Files:**
- Modify: `backend/internal/auth/handler.go`
- Modify: `backend/internal/httpapi/router.go`
- Modify: `backend/cmd/server/main.go`
- Modify: `backend/internal/auth/handler_test.go`

**Interfaces:**
- Consumes: `Service.DeleteAccount`, `ErrInvalidPassword`, `ErrUserNotFound`, `Handler.clearRefreshCookie`, `RequireUserID`, `WriteError`, `WriteInternalError`, `RequireAuth`, `GenerateAccessToken`, `RefreshCookieName`.
- Produces: `func (h *Handler) DeleteAccount(w http.ResponseWriter, r *http.Request)`; route `DELETE /api/v1/account`. Responses: `204` (cookie cleared), `400 invalid_body`, `403 invalid_password`, `404 not_found`, `500 internal_error`.

- [ ] **Step 1: Write the failing tests**

Append to `backend/internal/auth/handler_test.go` (add `"time"` and `"github.com/google/uuid"` imports if missing):

```go
func deleteAccountRequest(t *testing.T, svc *Service, userID uuid.UUID, body string) *httptest.ResponseRecorder {
	t.Helper()
	token, err := GenerateAccessToken([]byte("test-secret"), userID, 15*time.Minute)
	if err != nil {
		t.Fatalf("GenerateAccessToken: %v", err)
	}
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/account", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	RequireAuth([]byte("test-secret"))(http.HandlerFunc(NewHandler(svc).DeleteAccount)).ServeHTTP(rec, req)
	return rec
}

func TestDeleteAccountHandler_Returns204AndClearsTheRefreshCookie(t *testing.T) {
	svc := newTestService(t)
	_, password, res := signupTestUser(t, svc)

	rec := deleteAccountRequest(t, svc, res.User.ID, `{"password":"`+password+`"}`)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}
	var cleared bool
	for _, c := range rec.Result().Cookies() {
		if c.Name == RefreshCookieName && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Error("the refresh cookie was not cleared")
	}
	if rowExists(t, svc.pool, `SELECT 1 FROM users WHERE id = $1`, res.User.ID) {
		t.Error("the user still exists")
	}
}

func TestDeleteAccountHandler_WrongPasswordIs403NotA401(t *testing.T) {
	svc := newTestService(t)
	_, _, res := signupTestUser(t, svc)

	rec := deleteAccountRequest(t, svc, res.User.ID, `{"password":"wrong-password"}`)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (a 401 would make the frontend try to refresh and retry)", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"invalid_password"`) {
		t.Errorf("body = %s, want code invalid_password", rec.Body.String())
	}
	if !rowExists(t, svc.pool, `SELECT 1 FROM users WHERE id = $1`, res.User.ID) {
		t.Error("the user was deleted despite the wrong password")
	}
}

func TestDeleteAccountHandler_BadBodyIs400(t *testing.T) {
	svc := newTestService(t)
	_, _, res := signupTestUser(t, svc)

	rec := deleteAccountRequest(t, svc, res.User.ID, `not json`)

	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"invalid_body"`) {
		t.Fatalf("status = %d body = %s, want 400 invalid_body", rec.Code, rec.Body.String())
	}
}

func TestDeleteAccountHandler_AnAlreadyDeletedUserIs404(t *testing.T) {
	svc := newTestService(t)

	rec := deleteAccountRequest(t, svc, uuid.New(), `{"password":"whatever-password"}`)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body = %s", rec.Code, rec.Body.String())
	}
}

func TestDeleteAccountHandler_WithoutAuthIs401(t *testing.T) {
	svc := newTestService(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/account", strings.NewReader(`{"password":"x"}`))
	rec := httptest.NewRecorder()
	RequireAuth([]byte("test-secret"))(http.HandlerFunc(NewHandler(svc).DeleteAccount)).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd backend && go vet ./internal/auth`
Expected: FAIL to compile — `Handler.DeleteAccount undefined`.

- [ ] **Step 3: Write the implementation**

Add to `backend/internal/auth/handler.go`:

```go
type deleteAccountRequest struct {
	Password string `json:"password"`
}

// DeleteAccount permanently deletes the caller's account. A wrong password is
// 403, not 401: the frontend treats every 401 as an expired session and would
// refresh and retry instead of showing the error.
func (h *Handler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := RequireUserID(w, r)
	if !ok {
		return
	}

	var req deleteAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	if err := h.svc.DeleteAccount(r.Context(), userID, req.Password); err != nil {
		switch {
		case errors.Is(err, ErrInvalidPassword):
			WriteError(w, http.StatusForbidden, "invalid_password", err.Error())
		case errors.Is(err, ErrUserNotFound):
			h.clearRefreshCookie(w)
			WriteError(w, http.StatusNotFound, "not_found", err.Error())
		default:
			WriteInternalError(w, r, err)
		}
		return
	}

	h.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}
```

In `backend/internal/httpapi/router.go`, next to the auth routes that use `requireAuth`, add (after the `requireAuth := auth.RequireAuth(jwtSecret)` line):

```go
	mux.Handle("DELETE /api/v1/account", requireAuth(http.HandlerFunc(authHandler.DeleteAccount)))
```

In `backend/cmd/server/main.go`, the auth service is built before the events hub is used, but `eventsHub` is already created earlier. Change:

```go
	authService := auth.NewService(pool, cfg.JWTSigningSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
```

to:

```go
	authService := auth.NewService(pool, cfg.JWTSigningSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL).WithDisconnector(eventsHub)
```

- [ ] **Step 4: Run the tests and build**

Run: `cd backend && go build ./... && go test -race -count=1 -p 1 ./internal/auth ./internal/httpapi`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend
git commit -m "feat(api): add DELETE /api/v1/account

Wrong password is 403 invalid_password so the frontend does not mistake it
for an expired session. The events hub is attached so the user's live-sync
streams close.

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>"
```

---

### Task 5: Frontend API call and auth state

**Files:**
- Modify: `frontend/src/lib/api.ts`
- Modify: `frontend/src/lib/api.test.ts`
- Modify: `frontend/src/lib/AuthContext.tsx`
- Modify: `frontend/src/lib/AuthContext.test.tsx`
- Modify (add `deleteAccount: vi.fn()` to the mocked `useAuth` value): `frontend/src/pages/LoginPage.test.tsx`, `frontend/src/pages/SignupPage.test.tsx`, `frontend/src/components/HomeRoute.test.tsx`, `frontend/src/components/ProtectedRoute.test.tsx`, `frontend/src/pages/SettingsPage.test.tsx`

**Interfaces:**
- Consumes: `request<T>(path, options)` and `ApiError` in `api.ts`.
- Produces:
  - `export function deleteAccount(password: string): Promise<void>` in `api.ts` (sends `DELETE /account` with `{password}`)
  - `AuthState.deleteAccount: (password: string) => Promise<void>` from `useAuth()`; on success it clears the access token, user and authenticated flag. It does **not** call `api.logout`: the server already removed the session.

- [ ] **Step 1: Write the failing tests**

In `frontend/src/lib/api.test.ts`, add `deleteAccount` to the import list, then after the `leaveHousehold` test:

```ts
  it('deleteAccount sends the password in a DELETE to /account', async () => {
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }))
    await deleteAccount('hunter2hunter2')
    expect(fetchMock.mock.calls[0][0]).toContain('/account')
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ password: 'hunter2hunter2' })
  })

  it('deleteAccount surfaces a wrong password as an ApiError without refreshing', async () => {
    fetchMock.mockResolvedValueOnce(
      new Response(JSON.stringify({ error: { code: 'invalid_password', message: 'password is incorrect' } }), { status: 403 }),
    )
    await expect(deleteAccount('nope')).rejects.toMatchObject({ status: 403, code: 'invalid_password' })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
```

In `frontend/src/lib/AuthContext.test.tsx`: add `deleteAccount: vi.fn(),` to the mocked `./api` object; add a button to `Probe`:

```tsx
      <button onClick={() => auth.deleteAccount('the-password')}>delete account</button>
```

and append a test inside the `describe`:

```tsx
  it('deleteAccount clears authentication and the stored token without calling logout', async () => {
    mockedApi.refresh.mockResolvedValue('a-token')
    mockedApi.deleteAccount.mockResolvedValue(undefined)

    const user = userEvent.setup()
    render(
      <AuthProvider>
        <Probe />
      </AuthProvider>,
    )
    await waitFor(() => expect(screen.getByTestId('authenticated').textContent).toBe('true'))

    await act(() => user.click(screen.getByText('delete account')))

    expect(mockedApi.deleteAccount).toHaveBeenCalledWith('the-password')
    expect(mockedApi.logout).not.toHaveBeenCalled()
    expect(mockedApi.setAccessToken).toHaveBeenLastCalledWith(null)
    expect(screen.getByTestId('authenticated').textContent).toBe('false')
  })

  it('deleteAccount keeps the session when the server refuses', async () => {
    mockedApi.refresh.mockResolvedValue('a-token')
    mockedApi.deleteAccount.mockRejectedValue(new api.ApiError(403, 'invalid_password', 'password is incorrect'))

    const user = userEvent.setup()
    render(
      <AuthProvider>
        <Probe />
      </AuthProvider>,
    )
    await waitFor(() => expect(screen.getByTestId('authenticated').textContent).toBe('true'))

    await act(() => user.click(screen.getByText('delete account')).catch(() => {}))

    expect(screen.getByTestId('authenticated').textContent).toBe('true')
  })
```

(The `Probe` button calls `auth.deleteAccount(...)` without awaiting, so a rejection is unhandled; make the onClick swallow it: change the Probe button to `onClick={() => auth.deleteAccount('the-password').catch(() => {})}`.)

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd frontend && npx vitest run src/lib/api.test.ts src/lib/AuthContext.test.tsx`
Expected: FAIL — `deleteAccount` is not exported / `auth.deleteAccount is not a function`.

- [ ] **Step 3: Write the implementation**

In `frontend/src/lib/api.ts`, after `leaveHousehold`:

```ts
export function deleteAccount(password: string) {
  return request<void>('/account', { method: 'DELETE', body: JSON.stringify({ password }) })
}
```

In `frontend/src/lib/AuthContext.tsx`: add to `AuthState`:

```ts
  deleteAccount: (password: string) => Promise<void>
```

add the function next to `logout`:

```ts
  // The server has already ended every session for this account, so unlike
  // logout() there is nothing to tell it. A rejected call (wrong password)
  // propagates and leaves the session untouched.
  async function deleteAccount(password: string) {
    await api.deleteAccount(password)
    api.setAccessToken(null)
    setUser(null)
    setIsAuthenticated(false)
  }
```

and include it in the provider value: `value={{ user, isAuthenticated, isLoading, signup, login, logout, deleteAccount }}`.

In each of `LoginPage.test.tsx`, `SignupPage.test.tsx`, `HomeRoute.test.tsx`, `ProtectedRoute.test.tsx`, `SettingsPage.test.tsx`: wherever the mocked auth value lists `logout: vi.fn(),`, add `deleteAccount: vi.fn(),` on the next line. (Use `grep -n "logout:" <file>` to find them; `tsc` will name any you miss.)

- [ ] **Step 4: Run tests and typecheck**

Run: `cd frontend && npx vitest run && npx tsc -b --noEmit`
Expected: PASS, no type errors.

- [ ] **Step 5: Commit**

```bash
git add frontend
git commit -m "feat(frontend): add deleteAccount to the API client and auth state

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>"
```

---

### Task 6: Delete-account dialog in Settings

**Files:**
- Create: `frontend/src/components/DeleteAccountDialog.tsx`
- Create: `frontend/src/components/DeleteAccountDialog.module.css`
- Create: `frontend/src/components/DeleteAccountDialog.test.tsx`
- Modify: `frontend/src/pages/SettingsPage.tsx`
- Modify: `frontend/src/pages/SettingsPage.module.css`
- Modify: `frontend/src/pages/SettingsPage.test.tsx`

**Interfaces:**
- Consumes: `Modal` (`{isOpen, onClose, title, children, narrow?}`), `useAuth().deleteAccount(password)`, `ApiError` (`status`, `code`, `message`).
- Produces: `DeleteAccountDialog` with props `{ hasPartner: boolean; isPending: boolean; error: string | null; onConfirm: (password: string) => void; onCancel: () => void }`. It is rendered only while open (parent mounts/unmounts it), so its password field resets each time.

- [ ] **Step 1: Write the failing tests**

Create `frontend/src/components/DeleteAccountDialog.test.tsx`:

```tsx
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { DeleteAccountDialog } from './DeleteAccountDialog'

function renderDialog(overrides: Partial<React.ComponentProps<typeof DeleteAccountDialog>> = {}) {
  const props = {
    hasPartner: false,
    isPending: false,
    error: null,
    onConfirm: vi.fn(),
    onCancel: vi.fn(),
    ...overrides,
  }
  render(<DeleteAccountDialog {...props} />)
  return props
}

describe('DeleteAccountDialog', () => {
  it('cannot be confirmed until a password is typed', async () => {
    const user = userEvent.setup()
    renderDialog()

    const confirm = screen.getByRole('button', { name: /delete my account/i })
    expect(confirm).toBeDisabled()
    await user.type(screen.getByLabelText(/password/i), 'x')
    expect(confirm).toBeEnabled()
  })

  it('submits the typed password', async () => {
    const user = userEvent.setup()
    const { onConfirm } = renderDialog()

    await user.type(screen.getByLabelText(/password/i), 'hunter2hunter2')
    await user.click(screen.getByRole('button', { name: /delete my account/i }))

    expect(onConfirm).toHaveBeenCalledWith('hunter2hunter2')
  })

  it('says the partner keeps the shared data only when there is a partner', () => {
    const { unmount } = render(
      <DeleteAccountDialog hasPartner isPending={false} error={null} onConfirm={vi.fn()} onCancel={vi.fn()} />,
    )
    expect(screen.getByText(/your partner keeps/i)).toBeInTheDocument()
    unmount()

    renderDialog({ hasPartner: false })
    expect(screen.queryByText(/your partner keeps/i)).not.toBeInTheDocument()
    expect(screen.getByText(/everything.*deleted/i)).toBeInTheDocument()
  })

  it('shows an error and stays open', () => {
    renderDialog({ error: 'password is incorrect' })
    expect(screen.getByRole('alert')).toHaveTextContent('password is incorrect')
  })

  it('disables the button while the request is in flight', async () => {
    const user = userEvent.setup()
    renderDialog({ isPending: true })
    await user.type(screen.getByLabelText(/password/i), 'x')
    expect(screen.getByRole('button', { name: /delete my account/i })).toBeDisabled()
  })

  it('cancel calls onCancel', async () => {
    const user = userEvent.setup()
    const { onCancel } = renderDialog()
    await user.click(screen.getByRole('button', { name: /^cancel$/i }))
    expect(onCancel).toHaveBeenCalled()
  })
})
```

In `frontend/src/pages/SettingsPage.test.tsx`:
1. Import `MemoryRouter, Route, Routes` from `react-router-dom` and change `renderPage` so the page can navigate:

```tsx
const mockedDeleteAccount = vi.fn()

function renderPage() {
  return render(
    <TestQueryProvider>
      <MemoryRouter initialEntries={['/settings']}>
        <Routes>
          <Route path="/settings" element={<SettingsPage />} />
          <Route path="/" element={<p>landing page</p>} />
        </Routes>
      </MemoryRouter>
    </TestQueryProvider>,
  )
}
```

2. In `beforeEach`, make the mocked auth value use it: `deleteAccount: mockedDeleteAccount,` and `mockedDeleteAccount.mockReset()`.
3. Add tests inside the `describe`:

```tsx
  it('deletes the account after confirming with the password and returns to the landing page', async () => {
    mockedDeleteAccount.mockResolvedValue(undefined)
    const user = userEvent.setup()
    renderPage()

    await user.click(await screen.findByRole('button', { name: /delete account/i }))
    await user.type(screen.getByLabelText(/password/i), 'hunter2hunter2')
    await user.click(screen.getByRole('button', { name: /delete my account/i }))

    await waitFor(() => expect(mockedDeleteAccount).toHaveBeenCalledWith('hunter2hunter2'))
    expect(await screen.findByText('landing page')).toBeInTheDocument()
  })

  it('shows the wrong-password error and keeps the dialog open', async () => {
    mockedDeleteAccount.mockRejectedValue(new ApiError(403, 'invalid_password', 'password is incorrect'))
    const user = userEvent.setup()
    renderPage()

    await user.click(await screen.findByRole('button', { name: /delete account/i }))
    await user.type(screen.getByLabelText(/password/i), 'wrong')
    await user.click(screen.getByRole('button', { name: /delete my account/i }))

    expect(await screen.findByRole('alert')).toHaveTextContent('password is incorrect')
    expect(screen.queryByText('landing page')).not.toBeInTheDocument()
    expect(screen.getByLabelText(/password/i)).toBeInTheDocument()
  })

  it('tells a user with a partner that the partner keeps the shared data', async () => {
    mockedMembers.mockResolvedValue([
      { userId: 'u1', email: 'me@example.com' },
      { userId: 'u2', email: 'partner@example.com' },
    ])
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('partner@example.com')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /delete account/i }))

    expect(screen.getByText(/your partner keeps/i)).toBeInTheDocument()
  })

  it('closing the dialog deletes nothing and clears the typed password', async () => {
    const user = userEvent.setup()
    renderPage()

    await user.click(await screen.findByRole('button', { name: /delete account/i }))
    await user.type(screen.getByLabelText(/password/i), 'typed')
    await user.click(screen.getByRole('button', { name: /^cancel$/i }))
    expect(mockedDeleteAccount).not.toHaveBeenCalled()

    await user.click(screen.getByRole('button', { name: /delete account/i }))
    expect(screen.getByLabelText(/password/i)).toHaveValue('')
  })
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd frontend && npx vitest run src/components/DeleteAccountDialog.test.tsx src/pages/SettingsPage.test.tsx`
Expected: FAIL — `DeleteAccountDialog` module not found / no "Delete account" button.

- [ ] **Step 3: Write the implementation**

Create `frontend/src/components/DeleteAccountDialog.module.css`:

```css
.form {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.message {
  margin: 0;
  line-height: 1.5;
}

.actions {
  display: flex;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-top: var(--space-2);
}
```

Create `frontend/src/components/DeleteAccountDialog.tsx`:

```tsx
import { useState, type FormEvent } from 'react'
import { Modal } from './Modal'
import styles from './DeleteAccountDialog.module.css'

interface Props {
  // A partner keeps the shared plans, grocery lists and recipes; alone, all of
  // it is deleted. The dialog says which, so nobody is surprised.
  hasPartner: boolean
  isPending: boolean
  error: string | null
  onConfirm: (password: string) => void
  onCancel: () => void
}

// Rendered only while open (the parent mounts and unmounts it), so the password
// field starts empty every time.
export function DeleteAccountDialog({ hasPartner, isPending, error, onConfirm, onCancel }: Props) {
  const [password, setPassword] = useState('')

  function handleSubmit(e: FormEvent) {
    e.preventDefault()
    if (password && !isPending) onConfirm(password)
  }

  return (
    <Modal isOpen onClose={onCancel} title="Delete your account" narrow>
      <form onSubmit={handleSubmit} className={styles.form}>
        <p className={styles.message}>
          This permanently deletes your account and signs you out everywhere. It cannot be undone.{' '}
          {hasPartner
            ? 'Your partner keeps the shared plans, grocery lists and recipes.'
            : 'Everything you created, including your plans, grocery lists and recipes, is deleted.'}
        </p>
        <label htmlFor="deleteAccountPassword">Enter your password to confirm</label>
        <input
          id="deleteAccountPassword"
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {error && (
          <p className="error-text" role="alert">
            {error}
          </p>
        )}
        <div className={styles.actions}>
          <button type="button" className="secondary" onClick={onCancel}>
            Cancel
          </button>
          <button type="submit" className="danger" disabled={!password || isPending}>
            Delete my account
          </button>
        </div>
      </form>
    </Modal>
  )
}
```

In `frontend/src/pages/SettingsPage.tsx`:
- import `useNavigate` from `react-router-dom` and `DeleteAccountDialog` from `../components/DeleteAccountDialog`;
- change `const { user } = useAuth()` to `const { user, deleteAccount } = useAuth()`;
- add `const navigate = useNavigate()`, `const [deleting, setDeleting] = useState(false)`, `const [deleteError, setDeleteError] = useState<string | null>(null)`;
- add the mutation after `leaveMutation`:

```tsx
  const deleteAccountMutation = useMutation({
    mutationFn: (password: string) => deleteAccount(password),
    onSuccess: () => {
      queryClient.clear()
      navigate('/', { replace: true })
    },
    onError: (err) => setDeleteError(err instanceof ApiError ? err.message : 'Something went wrong.'),
  })
```

- add the section as the last child of the root `<div>` (after the Household `</section>`):

```tsx
      <section className={styles.card}>
        <h2>Delete account</h2>
        <p>Permanently delete your account and sign out of every device.</p>
        <button type="button" className={styles.leave} onClick={() => { setDeleteError(null); setDeleting(true) }}>
          Delete account
        </button>
      </section>

      {deleting && (
        <DeleteAccountDialog
          hasPartner={isShared}
          isPending={deleteAccountMutation.isPending}
          error={deleteError}
          onConfirm={(password) => {
            setDeleteError(null)
            deleteAccountMutation.mutate(password)
          }}
          onCancel={() => setDeleting(false)}
        />
      )}
```

(`.leave` is the existing outlined-danger button style in `SettingsPage.module.css`; reuse it, no CSS change needed unless it looks wrong on review.)

- [ ] **Step 4: Run tests, typecheck and lint**

Run: `cd frontend && npx vitest run && npx tsc -b --noEmit && npm run lint --if-present`
Expected: PASS, no type or lint errors.

- [ ] **Step 5: Commit**

```bash
git add frontend
git commit -m "feat(frontend): add a Delete account section and dialog to Settings

The dialog asks for the password, says what the partner keeps, shows a wrong
password inline without closing, and on success clears cached data and returns
to the landing page.

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>"
```

---

### Task 7: Docs and full verification

**Files:**
- Modify: `docs/api-contract.md`
- Modify: `docs/manual-test-checklist.md`
- Modify: `docs/db-schema.md` (one sentence)

- [ ] **Step 1: Document the endpoint**

In `docs/api-contract.md`, after the `POST /auth/logout-all` row, add:

```
| DELETE | /account | `{ password }` | `204` — permanently deletes the caller's account and clears the refresh cookie. Plans, grocery lists and recipes the household still uses pass to the remaining member; a solo user's data is deleted. `403 invalid_password` on a wrong password (deliberately not 401, which the client treats as an expired session), `404` if the account is already gone | Account deletion |
```

In `docs/db-schema.md`, under the `household_invites` section add: "`inviting_user_id` and `invited_user_id` do not cascade from `users`; account deletion removes a user's invites explicitly."

In `docs/manual-test-checklist.md`, add a section (match the file's existing heading and checkbox style):

```
## Delete account

- [ ] Settings → Delete account opens a dialog; the confirm button stays disabled until a password is typed
- [ ] A wrong password shows the error inline and the dialog stays open; you are still signed in
- [ ] With a partner, the dialog says the partner keeps the shared data; alone, it says everything is deleted
- [ ] Confirming with the right password returns to the landing page, and logging in again with that email fails
- [ ] Partner's phone: still signed in, plans, grocery list and recipes all still there; the recipes can be opened and edited
- [ ] Deleted user's second device stops receiving live updates and is signed out on its next request
```

- [ ] **Step 2: Run the full verification**

Run:

```bash
cd backend && go vet ./... && go test -race -count=1 -p 1 ./... 2>&1 | grep -v "no test files"
cd ../frontend && npx vitest run && npx tsc -b --noEmit
```

Expected: everything passes. Then start the server and confirm the route exists and demands auth:

```bash
cd backend && PORT=18081 go run ./cmd/server & sleep 3; curl -s -o /dev/null -w "%{http_code}\n" -X DELETE localhost:18081/api/v1/account; kill %1
```

Expected: `401`.

- [ ] **Step 3: Commit**

```bash
git add docs
git commit -m "docs: document account deletion

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>"
```

---

## Self-review

- **Spec coverage:** password re-entry and 403 (Tasks 1, 4); immediate and permanent (Task 1); lock order (Tasks 1, 3); plan hand-off incl. earlier household (Task 2); recipe hand-off incl. in-use and unused (Task 2); solo cleanup incl. former partner's plans and household (Task 1); invites (Task 1); refresh tokens (Task 1); live-sync disconnect (Tasks 1, 4); orphan-household recipe edge (Task 2); frontend dialog with partner note, inline error, clear + navigate (Tasks 5, 6); docs (Task 7). Email confirmation is explicitly out of scope per the spec.
- **Type consistency:** `DeleteAccount(ctx, userID uuid.UUID, password string) error`, `ErrInvalidPassword`, `ErrUserNotFound`, `lockAccountRows` → `(uuid.UUID, *uuid.UUID, error)`, `handOffSharedData(ctx, tx, userID, partnerID *uuid.UUID)`, `deleteSoloHousehold(ctx, tx, userID, householdID)` are used identically in Tasks 1 to 4. Frontend `deleteAccount(password)` and `DeleteAccountDialog` props match between Tasks 5 and 6.
- **Known limitation, not in scope:** an access token stays valid until it expires (15 minutes) after deletion; requests with it fail because the user row is gone, and the client discards it immediately.
