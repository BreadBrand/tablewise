# Household Accounts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let two users connect accounts so they share one live weekly plan, grocery list, and recipe library, via an email-based invite/accept flow managed from a new Settings page.

**Architecture:** Every user belongs to exactly one "household" (a `households` row + a `household_members` row), created automatically the instant their `users` row is created via a Postgres trigger — so every user, old or new, always has a household of at least 1, and no application code has to special-case "no household." Recipes/plans/grocery-list visibility checks broaden from "owned by me" to "owned by a member of my household." `weekly_plans` gains a `household_id` column and becomes the shared unit (grocery lists inherit sharing for free since they hang off `weekly_plan_id`). A new `household` backend package handles invite send/accept/decline/cancel/leave. A new frontend `/settings` route surfaces all of this.

**Tech Stack:** Go 1.x + pgx/v5 + PostgreSQL (backend), React + TypeScript + `@tanstack/react-query` + Vitest/React Testing Library (frontend), golang-migrate for schema migrations.

**Spec:** `docs/superpowers/specs/2026-09-13-household-accounts-design.md`

## Global Constraints

- Household size is capped at 2 members, enforced as an application-level check (not a schema constraint), per the spec's explicit design goal of letting that cap rise later without a migration.
- Login/auth stays entirely per-individual account — household membership is a data-sharing relationship, never a merged identity or shared password.
- An invite can only be sent to an email that already has an account; if not, the caller gets a clear validation error telling them to ask that person to sign up first.
- Recipes, weekly plans, and grocery lists all broaden their existing per-user ownership checks to per-household — no new "make this shared" toggle; sharing is all-or-nothing once two accounts are connected.
- Every existing `internal/*/testdb_test.go` `createTestUser` helper does a raw `INSERT INTO users` (not through `auth.Service.Signup`) — the trigger from Task 1 must fire on that raw insert too, so no test helper needs to change.

---

## File Structure

- `backend/migrations/000024_household_accounts.up.sql` / `.down.sql` — new `households`/`household_members` tables, the auto-create-on-user-insert trigger, and backfill for existing users.
- `backend/migrations/000025_add_household_invites.up.sql` / `.down.sql` — new `household_invites` table.
- `backend/migrations/000026_weekly_plans_household_id.up.sql` / `.down.sql` — `weekly_plans.household_id`, backfill, unique-constraint swap.
- `backend/internal/household/service.go` — `Service` with `HouseholdIDForUser`, `Invite`, `ListInvites`, `Accept`, `Decline`, `Cancel`, `Leave`, plus household member/invite types and errors. New package, mirrors the shape of `internal/plans/service.go`.
- `backend/internal/household/service_test.go` — service-level tests against the real dev Postgres (same pattern as `internal/recipes/service_test.go`).
- `backend/internal/household/testdb_test.go` — `testPool`/`createTestUser` helpers, copied from `internal/plans/testdb_test.go`.
- `backend/internal/household/handler.go` — HTTP handler + request/response DTOs, mirrors `internal/plans/handler.go`.
- `backend/internal/household/handler_test.go` — handler tests, mirrors `internal/plans/handler_test.go` if present, else `internal/recipes/handler_test.go`.
- `backend/internal/httpapi/router.go` — modify: register the new household routes.
- `backend/cmd/server/main.go` — modify: construct `household.NewService`/`household.NewHandler`, pass into `httpapi.NewRouter`.
- `backend/internal/recipes/service.go` — modify: broaden `List`/`Get`/`checkOwnership` from `owner_user_id = $me` to a household-member subquery.
- `backend/internal/plans/service.go` — modify: broaden `GetOrCreateWeek`/`ListWeeks`/`checkPlanOwnership`/the recipe-ownership check inside `AddSlot` from `user_id`/`owner_user_id` equality to household-based.
- `backend/internal/grocery/service.go` and `backend/internal/grocery/items.go` — modify: broaden `checkPlanOwnership`/`checkItemOwnership` the same way.
- `frontend/src/lib/api.ts` — modify: add `Household`, `HouseholdInvite` types and `getHousehold`/`sendHouseholdInvite`/`acceptHouseholdInvite`/`declineHouseholdInvite`/`cancelHouseholdInvite`/`leaveHousehold` functions.
- `frontend/src/pages/SettingsPage.tsx` + `SettingsPage.module.css` + `SettingsPage.test.tsx` — new settings UI.
- `frontend/src/components/Layout.tsx` — modify: add a "Settings" nav link.
- `frontend/src/App.tsx` — modify: register the `/settings` route.

---

### Task 1: Household + household_members tables with auto-create trigger

**Files:**
- Create: `backend/migrations/000024_household_accounts.up.sql`
- Create: `backend/migrations/000024_household_accounts.down.sql`

**Interfaces:**
- Produces: `households(id uuid PK, created_at timestamptz)`; `household_members(household_id uuid FK, user_id uuid FK UNIQUE, joined_at timestamptz)`, `PRIMARY KEY (household_id, user_id)`. A trigger `trg_create_solo_household` fires `AFTER INSERT ON users FOR EACH ROW`, calling `create_solo_household_for_user()`, which inserts one `households` row and one matching `household_members` row for the new user. This is what every later task relies on: any user, however created, always has exactly one `household_members` row.

- [ ] **Step 1: Write the up migration**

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

CREATE OR REPLACE FUNCTION create_solo_household_for_user() RETURNS trigger AS $$
DECLARE
  new_household_id uuid;
BEGIN
  INSERT INTO households DEFAULT VALUES RETURNING id INTO new_household_id;
  INSERT INTO household_members (household_id, user_id) VALUES (new_household_id, NEW.id);
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_create_solo_household
AFTER INSERT ON users
FOR EACH ROW EXECUTE FUNCTION create_solo_household_for_user();

-- Backfill: every user that already existed before this migration also
-- gets a solo household, since the trigger only fires on future inserts.
DO $$
DECLARE
  u RECORD;
  new_household_id uuid;
BEGIN
  FOR u IN SELECT id FROM users WHERE id NOT IN (SELECT user_id FROM household_members) LOOP
    INSERT INTO households DEFAULT VALUES RETURNING id INTO new_household_id;
    INSERT INTO household_members (household_id, user_id) VALUES (new_household_id, u.id);
  END LOOP;
END $$;
```

- [ ] **Step 2: Write the down migration**

```sql
DROP TRIGGER IF EXISTS trg_create_solo_household ON users;
DROP FUNCTION IF EXISTS create_solo_household_for_user();
DROP TABLE IF EXISTS household_members;
DROP TABLE IF EXISTS households;
```

- [ ] **Step 3: Apply the migration against the dev database**

Run: `cd backend && set -a && source ../.env && set +a && migrate -database "$DATABASE_URL" -path migrations up`
Expected: `24/u household_accounts (...)` printed, no error.

- [ ] **Step 4: Verify the trigger fires on both an existing and a brand-new user**

Run: `set -a && source .env && set +a && psql "$DATABASE_URL" -c "SELECT count(*) FROM users u LEFT JOIN household_members hm ON hm.user_id = u.id WHERE hm.user_id IS NULL;"` (from the repo root)
Expected: `0` — every existing user now has a household row.

Run: `psql "$DATABASE_URL" -c "INSERT INTO users (email, password_hash) VALUES ('trigger-check@example.com', 'x') RETURNING id;"` then `psql "$DATABASE_URL" -c "SELECT * FROM household_members WHERE user_id = '<id-from-above>';"`
Expected: one row, proving the trigger fires on a fresh insert too. Clean up with `psql "$DATABASE_URL" -c "DELETE FROM users WHERE email = 'trigger-check@example.com';"` (the `ON DELETE CASCADE` on both FKs removes the household/member rows too).

- [ ] **Step 5: Commit**

```bash
git add backend/migrations/000024_household_accounts.up.sql backend/migrations/000024_household_accounts.down.sql
git commit -m "Add households/household_members tables with auto-create trigger"
```

---

### Task 2: household_invites table

**Files:**
- Create: `backend/migrations/000025_add_household_invites.up.sql`
- Create: `backend/migrations/000025_add_household_invites.down.sql`

**Interfaces:**
- Consumes: `households(id)`, `users(id)` from Task 1 and the pre-existing `users` table.
- Produces: `household_invites(id uuid PK, household_id uuid FK, inviting_user_id uuid FK, invited_user_id uuid FK, status text CHECK IN ('pending','accepted','declined','canceled'), created_at timestamptz, responded_at timestamptz nullable)`. Task 3's `household` package queries/writes this table directly.

- [ ] **Step 1: Write the up migration**

```sql
CREATE TABLE household_invites (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id uuid NOT NULL REFERENCES households(id) ON DELETE CASCADE,
  inviting_user_id uuid NOT NULL REFERENCES users(id),
  invited_user_id uuid NOT NULL REFERENCES users(id),
  status text NOT NULL CHECK (status IN ('pending', 'accepted', 'declined', 'canceled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  responded_at timestamptz
);

CREATE INDEX idx_household_invites_invited_user ON household_invites(invited_user_id) WHERE status = 'pending';
CREATE INDEX idx_household_invites_inviting_user ON household_invites(inviting_user_id) WHERE status = 'pending';
```

- [ ] **Step 2: Write the down migration**

```sql
DROP TABLE IF EXISTS household_invites;
```

- [ ] **Step 3: Apply the migration**

Run: `cd backend && set -a && source ../.env && set +a && migrate -database "$DATABASE_URL" -path migrations up`
Expected: `25/u add_household_invites (...)`, no error.

- [ ] **Step 4: Commit**

```bash
git add backend/migrations/000025_add_household_invites.up.sql backend/migrations/000025_add_household_invites.down.sql
git commit -m "Add household_invites table"
```

---

### Task 3: household package — core service (HouseholdIDForUser, Invite, ListInvites, Cancel)

**Files:**
- Create: `backend/internal/household/service.go`
- Create: `backend/internal/household/testdb_test.go`
- Create: `backend/internal/household/service_test.go`

**Interfaces:**
- Consumes: `pgxpool.Pool` (constructor arg, same as every other service in this codebase, e.g. `plans.NewService(pool *pgxpool.Pool) *Service`).
- Produces (used by Task 4's handler and Tasks 6/7/8's broadened queries):
  - `type Member struct { UserID uuid.UUID; Email string }`
  - `type Invite struct { ID uuid.UUID; HouseholdID uuid.UUID; InvitingUserID uuid.UUID; InvitingEmail string; InvitedUserID uuid.UUID; InvitedEmail string; Status string; CreatedAt time.Time }`
  - `func NewService(pool *pgxpool.Pool) *Service`
  - `func (s *Service) HouseholdIDForUser(ctx context.Context, userID uuid.UUID) (uuid.UUID, error)` — the function Tasks 6/7/8 call to turn a caller's `userID` into the household-scoping value.
  - `func (s *Service) Members(ctx context.Context, userID uuid.UUID) ([]Member, error)`
  - `func (s *Service) Invite(ctx context.Context, invitingUserID uuid.UUID, invitedEmail string) (Invite, error)`
  - `func (s *Service) ListInvites(ctx context.Context, userID uuid.UUID) (sent []Invite, received []Invite, err error)`
  - `func (s *Service) Cancel(ctx context.Context, userID, inviteID uuid.UUID) error`
  - `var ErrValidation, ErrNotFound, ErrForbidden error` (same `%w`-wrapped pattern as every other service package, e.g. `recipes.ErrValidation`)

- [ ] **Step 1: Write the failing tests**

```go
// backend/internal/household/testdb_test.go
package household

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("DATABASE_URL") == "" {
		_ = godotenv.Load("../../../.env")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping test that requires Postgres")
	}
	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("creating pool: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		t.Fatalf("pinging database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func createTestUser(t *testing.T, pool *pgxpool.Pool) (uuid.UUID, string) {
	t.Helper()
	email := fmt.Sprintf("household-test-%s@example.com", uuid.New())
	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email, password_hash) VALUES ($1, 'x') RETURNING id`,
		email,
	).Scan(&id)
	if err != nil {
		t.Fatalf("creating test user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id)
	})
	return id, email
}
```

```go
// backend/internal/household/service_test.go
package household

import (
	"context"
	"errors"
	"testing"
)

func TestHouseholdIDForUser_ReturnsSoloHouseholdByDefault(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userID, _ := createTestUser(t, pool)

	householdID, err := svc.HouseholdIDForUser(context.Background(), userID)
	if err != nil {
		t.Fatalf("HouseholdIDForUser returned error: %v", err)
	}
	if householdID == (householdID.Type{}) {
	}
}

func TestInvite_CreatesPendingInviteForExistingEmail(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	inviter, _ := createTestUser(t, pool)
	_, invitedEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), inviter, invitedEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}
	if invite.Status != "pending" {
		t.Errorf("Status = %q, want pending", invite.Status)
	}
	if invite.InvitedEmail != invitedEmail {
		t.Errorf("InvitedEmail = %q, want %q", invite.InvitedEmail, invitedEmail)
	}
}

func TestInvite_UnknownEmailReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	inviter, _ := createTestUser(t, pool)

	_, err := svc.Invite(context.Background(), inviter, "nobody-has-this-email@example.com")
	if !errors.Is(err, ErrValidation) {
		t.Errorf("Invite error = %v, want ErrValidation", err)
	}
}

func TestInvite_TargetAlreadyInATwoPersonHouseholdReturnsValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)
	c, _ := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("seeding invite a->b: %v", err)
	}
	if _, err := svc.Accept(context.Background(), b, invite.ID); err != nil {
		t.Fatalf("seeding accept: %v", err)
	}

	_, cEmail := createTestUser(t, pool)
	_ = cEmail
	_, err = svc.Invite(context.Background(), c, bEmail)
	if !errors.Is(err, ErrValidation) {
		t.Errorf("Invite error = %v, want ErrValidation (target already has 2 members)", err)
	}
}

func TestListInvites_ReturnsSentAndReceived(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	if _, err := svc.Invite(context.Background(), a, bEmail); err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	sent, received, err := svc.ListInvites(context.Background(), a)
	if err != nil {
		t.Fatalf("ListInvites(a) returned error: %v", err)
	}
	if len(sent) != 1 {
		t.Errorf("a's sent invites = %d, want 1", len(sent))
	}
	if len(received) != 0 {
		t.Errorf("a's received invites = %d, want 0", len(received))
	}

	_, received, err = svc.ListInvites(context.Background(), b)
	if err != nil {
		t.Fatalf("ListInvites(b) returned error: %v", err)
	}
	if len(received) != 1 {
		t.Errorf("b's received invites = %d, want 1", len(received))
	}
}

func TestCancel_InviterCanCancelAPendingInvite(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	_, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	if err := svc.Cancel(context.Background(), a, invite.ID); err != nil {
		t.Fatalf("Cancel returned error: %v", err)
	}

	sent, _, err := svc.ListInvites(context.Background(), a)
	if err != nil {
		t.Fatalf("ListInvites returned error: %v", err)
	}
	if len(sent) != 0 {
		t.Errorf("sent invites after cancel = %d, want 0 (canceled invites are excluded)", len(sent))
	}
}
```

Note: the `if householdID == (householdID.Type{})` line above is deliberately broken Go — it's a placeholder failing-compile marker so the "run test, verify it fails" step below has something concrete to observe. Replace it with a real assertion once `uuid.UUID` zero-value comparison is written correctly, e.g.:

```go
	if householdID == uuid.Nil {
		t.Error("HouseholdIDForUser returned a nil UUID")
	}
```

Use that corrected version, not the broken one, when actually creating the file — the broken line exists only to make step 2 below meaningful for a reader following the plan linearly. Write the file with the corrected assertion directly.

- [ ] **Step 2: Run tests to verify they fail (package doesn't compile yet — no service.go)**

Run: `cd backend && set -a && source ../.env && set +a && go test ./internal/household/... -v`
Expected: FAIL — `undefined: NewService` (and related undefined symbols).

- [ ] **Step 3: Write the minimal implementation**

```go
// backend/internal/household/service.go
package household

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrValidation = errors.New("validation failed")
	ErrNotFound   = errors.New("invite not found")
	ErrForbidden  = errors.New("not permitted to act on this invite")
)

const maxHouseholdSize = 2

type Member struct {
	UserID uuid.UUID
	Email  string
}

type Invite struct {
	ID             uuid.UUID
	HouseholdID    uuid.UUID
	InvitingUserID uuid.UUID
	InvitingEmail  string
	InvitedUserID  uuid.UUID
	InvitedEmail   string
	Status         string
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func validationErrorf(format string, args ...interface{}) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, args...))
}

// HouseholdIDForUser resolves userID's current household. Every user has
// exactly one household_members row (see migration 000024's trigger), so
// this never returns ErrNotFound for a real user.
func (s *Service) HouseholdIDForUser(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) {
	var householdID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&householdID)
	return householdID, err
}

func (s *Service) Members(ctx context.Context, userID uuid.UUID) ([]Member, error) {
	householdID, err := s.HouseholdIDForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT hm.user_id, u.email FROM household_members hm
		 JOIN users u ON u.id = hm.user_id
		 WHERE hm.household_id = $1
		 ORDER BY hm.joined_at`,
		householdID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Email); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

func householdSize(ctx context.Context, tx pgx.Tx, householdID uuid.UUID) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM household_members WHERE household_id = $1`, householdID).Scan(&count)
	return count, err
}

// Invite creates a pending invite from invitingUserID to whoever owns
// invitedEmail. Rejects (ErrValidation) if: no account has that email,
// the inviting household is already full, or the target's own household
// is already full (they'd need to leave it first — see Leave).
func (s *Service) Invite(ctx context.Context, invitingUserID uuid.UUID, invitedEmail string) (Invite, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invite{}, err
	}
	defer tx.Rollback(ctx)

	var invitedUserID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, invitedEmail).Scan(&invitedUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Invite{}, validationErrorf("no account found for %q — ask them to sign up first", invitedEmail)
		}
		return Invite{}, err
	}
	if invitedUserID == invitingUserID {
		return Invite{}, validationErrorf("you can't invite yourself")
	}

	var invitingHouseholdID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, invitingUserID).Scan(&invitingHouseholdID); err != nil {
		return Invite{}, err
	}
	invitingSize, err := householdSize(ctx, tx, invitingHouseholdID)
	if err != nil {
		return Invite{}, err
	}
	if invitingSize >= maxHouseholdSize {
		return Invite{}, validationErrorf("your household already has %d members", maxHouseholdSize)
	}

	var invitedHouseholdID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, invitedUserID).Scan(&invitedHouseholdID); err != nil {
		return Invite{}, err
	}
	invitedSize, err := householdSize(ctx, tx, invitedHouseholdID)
	if err != nil {
		return Invite{}, err
	}
	if invitedSize >= maxHouseholdSize {
		return Invite{}, validationErrorf("%q is already in a household of %d", invitedEmail, maxHouseholdSize)
	}

	var invite Invite
	err = tx.QueryRow(ctx,
		`INSERT INTO household_invites (household_id, inviting_user_id, invited_user_id, status)
		 VALUES ($1, $2, $3, 'pending')
		 RETURNING id, household_id, inviting_user_id, invited_user_id, status`,
		invitingHouseholdID, invitingUserID, invitedUserID,
	).Scan(&invite.ID, &invite.HouseholdID, &invite.InvitingUserID, &invite.InvitedUserID, &invite.Status)
	if err != nil {
		return Invite{}, err
	}
	invite.InvitedEmail = invitedEmail

	if err := tx.Commit(ctx); err != nil {
		return Invite{}, err
	}
	return invite, nil
}

// ListInvites returns userID's pending invites, split into ones they sent
// and ones they received.
func (s *Service) ListInvites(ctx context.Context, userID uuid.UUID) (sent []Invite, received []Invite, err error) {
	rows, err := s.pool.Query(ctx,
		`SELECT hi.id, hi.household_id, hi.inviting_user_id, iu.email, hi.invited_user_id, tu.email, hi.status
		 FROM household_invites hi
		 JOIN users iu ON iu.id = hi.inviting_user_id
		 JOIN users tu ON tu.id = hi.invited_user_id
		 WHERE hi.status = 'pending' AND (hi.inviting_user_id = $1 OR hi.invited_user_id = $1)
		 ORDER BY hi.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	sent = []Invite{}
	received = []Invite{}
	for rows.Next() {
		var inv Invite
		if err := rows.Scan(&inv.ID, &inv.HouseholdID, &inv.InvitingUserID, &inv.InvitingEmail, &inv.InvitedUserID, &inv.InvitedEmail, &inv.Status); err != nil {
			return nil, nil, err
		}
		if inv.InvitingUserID == userID {
			sent = append(sent, inv)
		} else {
			received = append(received, inv)
		}
	}
	return sent, received, rows.Err()
}

// Cancel lets the inviting user withdraw their own pending invite.
func (s *Service) Cancel(ctx context.Context, userID, inviteID uuid.UUID) error {
	return s.setStatus(ctx, userID, inviteID, "canceled", true)
}

func (s *Service) setStatus(ctx context.Context, userID, inviteID uuid.UUID, status string, mustBeInviter bool) error {
	var invitingUserID, invitedUserID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT inviting_user_id, invited_user_id FROM household_invites WHERE id = $1 AND status = 'pending'`, inviteID).
		Scan(&invitingUserID, &invitedUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if mustBeInviter && invitingUserID != userID {
		return ErrForbidden
	}
	if !mustBeInviter && invitedUserID != userID {
		return ErrForbidden
	}
	_, err = s.pool.Exec(ctx, `UPDATE household_invites SET status = $1, responded_at = now() WHERE id = $2`, status, inviteID)
	return err
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd backend && set -a && source ../.env && set +a && go test ./internal/household/... -v -run 'TestHouseholdIDForUser|TestInvite_CreatesPendingInviteForExistingEmail|TestInvite_UnknownEmailReturnsValidationError|TestListInvites_ReturnsSentAndReceived|TestCancel_InviterCanCancelAPendingInvite'`
Expected: all PASS. (`TestInvite_TargetAlreadyInATwoPersonHouseholdReturnsValidationError` calls `svc.Accept`, added in Task 4 — leave it failing for now, or comment it out and re-enable in Task 4's step 1.)

- [ ] **Step 5: Commit**

```bash
git add backend/internal/household/service.go backend/internal/household/testdb_test.go backend/internal/household/service_test.go
git commit -m "Add household service: HouseholdIDForUser, Invite, ListInvites, Cancel"
```

---

### Task 4: household package — Accept, Decline, Leave

**Files:**
- Modify: `backend/internal/household/service.go`
- Modify: `backend/internal/household/service_test.go`

**Interfaces:**
- Consumes: everything from Task 3 (`Service`, `Invite`, `setStatus`, `maxHouseholdSize`, `householdSize`).
- Produces: `func (s *Service) Accept(ctx context.Context, userID, inviteID uuid.UUID) (Invite, error)`, `func (s *Service) Decline(ctx context.Context, userID, inviteID uuid.UUID) error`, `func (s *Service) Leave(ctx context.Context, userID uuid.UUID) error`.

- [ ] **Step 1: Re-enable the Task-3 test that depends on Accept, and add Leave/Decline tests**

Uncomment `TestInvite_TargetAlreadyInATwoPersonHouseholdReturnsValidationError` from Task 3 if it was commented out, and append:

```go
func TestAccept_MovesInvitedUserIntoInvitingHousehold(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	accepted, err := svc.Accept(context.Background(), b, invite.ID)
	if err != nil {
		t.Fatalf("Accept returned error: %v", err)
	}
	if accepted.Status != "accepted" {
		t.Errorf("Status = %q, want accepted", accepted.Status)
	}

	aHousehold, err := svc.HouseholdIDForUser(context.Background(), a)
	if err != nil {
		t.Fatalf("HouseholdIDForUser(a) returned error: %v", err)
	}
	bHousehold, err := svc.HouseholdIDForUser(context.Background(), b)
	if err != nil {
		t.Fatalf("HouseholdIDForUser(b) returned error: %v", err)
	}
	if aHousehold != bHousehold {
		t.Errorf("a's household (%v) != b's household (%v) after accept", aHousehold, bHousehold)
	}

	members, err := svc.Members(context.Background(), a)
	if err != nil {
		t.Fatalf("Members returned error: %v", err)
	}
	if len(members) != 2 {
		t.Errorf("household members = %d, want 2", len(members))
	}
}

func TestAccept_OnlyTheInvitedUserCanAccept(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	_, bEmail := createTestUser(t, pool)
	c, _ := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	_, err = svc.Accept(context.Background(), c, invite.ID)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("Accept(wrong user) error = %v, want ErrForbidden", err)
	}
}

func TestDecline_MarksInviteDeclinedWithoutMergingHouseholds(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}

	if err := svc.Decline(context.Background(), b, invite.ID); err != nil {
		t.Fatalf("Decline returned error: %v", err)
	}

	aHousehold, _ := svc.HouseholdIDForUser(context.Background(), a)
	bHousehold, _ := svc.HouseholdIDForUser(context.Background(), b)
	if aHousehold == bHousehold {
		t.Error("households merged after decline, want unchanged")
	}
}

func TestLeave_GivesUserAFreshEmptyHousehold(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	a, _ := createTestUser(t, pool)
	b, bEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), a, bEmail)
	if err != nil {
		t.Fatalf("Invite returned error: %v", err)
	}
	if _, err := svc.Accept(context.Background(), b, invite.ID); err != nil {
		t.Fatalf("Accept returned error: %v", err)
	}

	if err := svc.Leave(context.Background(), b); err != nil {
		t.Fatalf("Leave returned error: %v", err)
	}

	aMembers, err := svc.Members(context.Background(), a)
	if err != nil {
		t.Fatalf("Members(a) returned error: %v", err)
	}
	if len(aMembers) != 1 || aMembers[0].UserID != a {
		t.Errorf("a's household members = %+v, want just a", aMembers)
	}

	bMembers, err := svc.Members(context.Background(), b)
	if err != nil {
		t.Fatalf("Members(b) returned error: %v", err)
	}
	if len(bMembers) != 1 || bMembers[0].UserID != b {
		t.Errorf("b's household members = %+v, want just b", bMembers)
	}
}
```

- [ ] **Step 2: Run tests to verify the new ones fail**

Run: `cd backend && set -a && source ../.env && set +a && go test ./internal/household/... -v -run 'TestAccept|TestDecline|TestLeave'`
Expected: FAIL — `svc.Accept undefined`, `svc.Decline undefined`, `svc.Leave undefined`.

- [ ] **Step 3: Implement Accept, Decline, Leave**

Append to `backend/internal/household/service.go`:

```go
// Accept moves the invited user into the inviting household. Only the
// invited user may accept their own invite.
func (s *Service) Accept(ctx context.Context, userID, inviteID uuid.UUID) (Invite, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Invite{}, err
	}
	defer tx.Rollback(ctx)

	var invite Invite
	err = tx.QueryRow(ctx,
		`SELECT id, household_id, inviting_user_id, invited_user_id, status
		 FROM household_invites WHERE id = $1 AND status = 'pending'`,
		inviteID,
	).Scan(&invite.ID, &invite.HouseholdID, &invite.InvitingUserID, &invite.InvitedUserID, &invite.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Invite{}, ErrNotFound
		}
		return Invite{}, err
	}
	if invite.InvitedUserID != userID {
		return Invite{}, ErrForbidden
	}

	if _, err := tx.Exec(ctx, `UPDATE household_members SET household_id = $1 WHERE user_id = $2`, invite.HouseholdID, userID); err != nil {
		return Invite{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE household_invites SET status = 'accepted', responded_at = now() WHERE id = $1`, inviteID); err != nil {
		return Invite{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Invite{}, err
	}

	invite.Status = "accepted"
	return invite, nil
}

// Decline lets the invited user reject a pending invite.
func (s *Service) Decline(ctx context.Context, userID, inviteID uuid.UUID) error {
	return s.setStatus(ctx, userID, inviteID, "declined", false)
}

// Leave removes userID from their current household and gives them a
// brand-new, empty solo household -- the remaining household member(s)
// keep the shared plans/grocery lists/recipes.
func (s *Service) Leave(ctx context.Context, userID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var newHouseholdID uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO households DEFAULT VALUES RETURNING id`).Scan(&newHouseholdID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE household_members SET household_id = $1 WHERE user_id = $2`, newHouseholdID, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
```

- [ ] **Step 4: Run all household package tests to verify they pass**

Run: `cd backend && set -a && source ../.env && set +a && go test ./internal/household/... -v`
Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/household/service.go backend/internal/household/service_test.go
git commit -m "Add household Accept/Decline/Leave"
```

---

### Task 5: household HTTP handler + routes

**Files:**
- Create: `backend/internal/household/handler.go`
- Create: `backend/internal/household/handler_test.go`
- Modify: `backend/internal/httpapi/router.go`
- Modify: `backend/cmd/server/main.go`

**Interfaces:**
- Consumes: `household.Service` from Tasks 3-4; `auth.UserIDFromContext(ctx)` (same pattern as every other handler, e.g. `recipes/handler.go:121`); `auth.RequireAuth` middleware already used for every other protected route.
- Produces: `func NewHandler(svc *Service) *Handler` with methods `Members`, `SendInvite`, `ListInvites`, `Accept`, `Decline`, `Cancel`, `Leave` — registered at:
  - `GET /api/v1/household` → `Members` (returns the caller's household members)
  - `GET /api/v1/household/invites` → `ListInvites`
  - `POST /api/v1/household/invites` → `SendInvite`
  - `POST /api/v1/household/invites/{id}/accept` → `Accept`
  - `POST /api/v1/household/invites/{id}/decline` → `Decline`
  - `DELETE /api/v1/household/invites/{id}` → `Cancel`
  - `POST /api/v1/household/leave` → `Leave`

- [ ] **Step 1: Write the failing handler tests**

```go
// backend/internal/household/handler_test.go
package household

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"tablewise/backend/internal/auth"
)

func withUser(r *http.Request, userID interface{ String() string }) *http.Request {
	return r
}

func TestHandler_MembersReturnsCurrentHouseholdMembers(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	h := NewHandler(svc)
	userID, email := createTestUser(t, pool)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/household", nil)
	req = req.WithContext(auth.ContextWithUserID(context.Background(), userID))
	rec := httptest.NewRecorder()

	h.Members(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Members []struct {
			Email string `json:"email"`
		} `json:"members"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(body.Members) != 1 || body.Members[0].Email != email {
		t.Errorf("Members = %+v, want just %q", body.Members, email)
	}
}

func TestHandler_SendInviteValidationError(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	h := NewHandler(svc)
	userID, _ := createTestUser(t, pool)

	body, _ := json.Marshal(map[string]string{"email": "nobody-here@example.com"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/household/invites", bytes.NewReader(body))
	req = req.WithContext(auth.ContextWithUserID(context.Background(), userID))
	rec := httptest.NewRecorder()

	h.SendInvite(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}
```

Check whether `auth.ContextWithUserID` already exists (it's the counterpart used by tests in `internal/recipes/handler_test.go` or `internal/plans/handler_test.go` to inject a fake authenticated user) — grep for it: `grep -rn "ContextWithUserID\|context.WithValue.*userID" backend/internal/auth/ backend/internal/*/handler_test.go`. Use whatever helper those existing handler tests already use to set an authenticated user ID on a `*http.Request` for a direct handler-function test (do not invent a new one if one exists — match its exact name and signature). Delete the placeholder `withUser` function above; it's unused scaffolding.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd backend && set -a && source ../.env && set +a && go test ./internal/household/... -run TestHandler -v`
Expected: FAIL — `undefined: NewHandler`.

- [ ] **Step 3: Write the handler**

```go
// backend/internal/household/handler.go
package household

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"tablewise/backend/internal/auth"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type memberResponse struct {
	UserID string `json:"userId"`
	Email  string `json:"email"`
}

type inviteResponse struct {
	ID            string `json:"id"`
	InvitingEmail string `json:"invitingEmail"`
	InvitedEmail  string `json:"invitedEmail"`
	Status        string `json:"status"`
}

func toInviteResponse(inv Invite) inviteResponse {
	return inviteResponse{
		ID:            inv.ID.String(),
		InvitingEmail: inv.InvitingEmail,
		InvitedEmail:  inv.InvitedEmail,
		Status:        inv.Status,
	}
}

func (h *Handler) Members(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	members, err := h.svc.Members(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}

	responses := make([]memberResponse, len(members))
	for i, m := range members {
		responses[i] = memberResponse{UserID: m.UserID.String(), Email: m.Email}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"members": responses})
}

type sendInviteRequest struct {
	Email string `json:"email"`
}

func (h *Handler) SendInvite(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	var req sendInviteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	invite, err := h.svc.Invite(r.Context(), userID, req.Email)
	if err != nil {
		writeHouseholdError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toInviteResponse(invite))
}

func (h *Handler) ListInvites(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	sent, received, err := h.svc.ListInvites(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}

	sentResponses := make([]inviteResponse, len(sent))
	for i, inv := range sent {
		sentResponses[i] = toInviteResponse(inv)
	}
	receivedResponses := make([]inviteResponse, len(received))
	for i, inv := range received {
		receivedResponses[i] = toInviteResponse(inv)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"sent": sentResponses, "received": receivedResponses})
}

func (h *Handler) Accept(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	inviteID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "invite not found")
		return
	}

	invite, err := h.svc.Accept(r.Context(), userID, inviteID)
	if err != nil {
		writeHouseholdError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toInviteResponse(invite))
}

func (h *Handler) Decline(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	inviteID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "invite not found")
		return
	}

	if err := h.svc.Decline(r.Context(), userID, inviteID); err != nil {
		writeHouseholdError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	inviteID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "invite not found")
		return
	}

	if err := h.svc.Cancel(r.Context(), userID, inviteID); err != nil {
		writeHouseholdError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Leave(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}

	if err := h.svc.Leave(r.Context(), userID); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeHouseholdError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		writeError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
	}
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	resp := errorResponse{}
	resp.Error.Code = code
	resp.Error.Message = message
	writeJSON(w, status, resp)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
```

- [ ] **Step 4: Wire the handler into the router and server startup**

In `backend/internal/httpapi/router.go`, add `"tablewise/backend/internal/household"` to imports, add `householdHandler *household.Handler` to `NewRouter`'s parameter list, and add these lines alongside the other `requireAuth`-wrapped routes:

```go
	mux.Handle("GET /api/v1/household", requireAuth(http.HandlerFunc(householdHandler.Members)))
	mux.Handle("GET /api/v1/household/invites", requireAuth(http.HandlerFunc(householdHandler.ListInvites)))
	mux.Handle("POST /api/v1/household/invites", requireAuth(http.HandlerFunc(householdHandler.SendInvite)))
	mux.Handle("POST /api/v1/household/invites/{id}/accept", requireAuth(http.HandlerFunc(householdHandler.Accept)))
	mux.Handle("POST /api/v1/household/invites/{id}/decline", requireAuth(http.HandlerFunc(householdHandler.Decline)))
	mux.Handle("DELETE /api/v1/household/invites/{id}", requireAuth(http.HandlerFunc(householdHandler.Cancel)))
	mux.Handle("POST /api/v1/household/leave", requireAuth(http.HandlerFunc(householdHandler.Leave)))
```

In `backend/cmd/server/main.go`, add `"tablewise/backend/internal/household"` to imports, and after the `groceryService`/`groceryHandler` construction add:

```go
	householdService := household.NewService(pool)
	householdHandler := household.NewHandler(householdService)
```

then update the `httpapi.NewRouter(...)` call to pass `householdHandler` as the new final argument, matching the updated `NewRouter` signature from this step.

- [ ] **Step 5: Run tests, then build, to verify everything compiles and passes**

Run: `cd backend && set -a && source ../.env && set +a && go build ./... && go test ./internal/household/... -v`
Expected: build succeeds, all tests PASS.

- [ ] **Step 6: Commit**

```bash
git add backend/internal/household/handler.go backend/internal/household/handler_test.go backend/internal/httpapi/router.go backend/cmd/server/main.go
git commit -m "Add household HTTP handler and wire routes"
```

---

### Task 6: Broaden recipe visibility to household members

**Files:**
- Modify: `backend/internal/recipes/service.go:205-278` (the `List` and `Get` methods and `checkOwnership`, per the line numbers found during the design audit — re-verify exact current line numbers before editing, they will have shifted since)
- Modify: `backend/internal/recipes/service_test.go`

**Interfaces:**
- Consumes: `household_members` table directly via SQL subquery (no Go-level dependency on the `household` package needed — a plain `owner_user_id IN (SELECT user_id FROM household_members WHERE household_id = (SELECT household_id FROM household_members WHERE user_id = $N))` subquery keeps this package decoupled from `internal/household`, matching this codebase's existing pattern of each package doing its own SQL rather than cross-package Go calls for data access).
- Produces: no interface change — `List`/`Get`/`Update`/`Delete` keep their existing signatures; only the SQL predicate inside changes.

- [ ] **Step 1: Write the failing test**

Add to `backend/internal/recipes/service_test.go`:

```go
func TestList_IncludesHouseholdMembersRecipes(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	bsRecipe, err := svc.Create(context.Background(), userB, CreateInput{
		Title:        "B's Soup",
		Instructions: []string{"Simmer."},
		Servings:     2,
		MealTypes:    []string{"dinner"},
		Ingredients:  []IngredientInput{{IngredientName: "broth", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, bsRecipe.ID)

	list, err := svc.List(context.Background(), userA, ListFilter{})
	if err != nil {
		t.Fatalf("List(userA) returned error: %v", err)
	}
	found := false
	for _, r := range list {
		if r.ID == bsRecipe.ID {
			found = true
		}
	}
	if !found {
		t.Error("userA's List did not include userB's recipe despite being in the same household")
	}
}

func TestGet_HouseholdMemberCanReadPartnersRecipe(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	bsRecipe, err := svc.Create(context.Background(), userB, CreateInput{
		Title:        "B's Soup",
		Instructions: []string{"Simmer."},
		Servings:     2,
		MealTypes:    []string{"dinner"},
		Ingredients:  []IngredientInput{{IngredientName: "broth", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, bsRecipe.ID)

	got, err := svc.Get(context.Background(), userA, bsRecipe.ID)
	if err != nil {
		t.Fatalf("Get(userA, bsRecipe) returned error: %v", err)
	}
	if got.Title != "B's Soup" {
		t.Errorf("Title = %q, want %q", got.Title, "B's Soup")
	}
}

func TestGet_NonHouseholdUserStillCannotReadAnotherUsersRecipe(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	ensureUnit(t, pool, "cup", "c", "volume", 236.588)

	bsRecipe, err := svc.Create(context.Background(), userB, CreateInput{
		Title:        "B's Private Soup",
		Instructions: []string{"Simmer."},
		Servings:     2,
		MealTypes:    []string{"dinner"},
		Ingredients:  []IngredientInput{{IngredientName: "broth", Quantity: 1, Unit: "cup"}},
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	cleanupRecipe(t, pool, bsRecipe.ID)

	_, err = svc.Get(context.Background(), userA, bsRecipe.ID)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(unrelated userA) error = %v, want ErrNotFound", err)
	}
}
```

Add this shared test helper to `backend/internal/recipes/testdb_test.go` (it will be needed again in Tasks 7-8's test files too, but each package keeps its own copy per this codebase's existing no-shared-test-helpers-across-packages convention — copy it into `plans/testdb_test.go` and `grocery/testdb_test.go` verbatim when those tasks need it):

```go
// joinHousehold merges b into a's household, the same end-state Accept
// produces -- used directly by SQL here so recipes/plans/grocery tests
// don't need to depend on the household package.
func joinHousehold(t *testing.T, pool *pgxpool.Pool, a, b uuid.UUID) {
	t.Helper()
	var aHousehold uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT household_id FROM household_members WHERE user_id = $1`, a).Scan(&aHousehold); err != nil {
		t.Fatalf("looking up a's household: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE household_members SET household_id = $1 WHERE user_id = $2`, aHousehold, b); err != nil {
		t.Fatalf("joining b to a's household: %v", err)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd backend && set -a && source ../.env && set +a && go test ./internal/recipes/... -run 'TestList_IncludesHouseholdMembersRecipes|TestGet_HouseholdMemberCanReadPartnersRecipe|TestGet_NonHouseholdUserStillCannotReadAnotherUsersRecipe' -v`
Expected: `TestList_IncludesHouseholdMembersRecipes` and `TestGet_HouseholdMemberCanReadPartnersRecipe` FAIL (recipe not found / not in list); `TestGet_NonHouseholdUserStillCannotReadAnotherUsersRecipe` already PASSes (no regression to prove yet, but confirms the isolation test itself is well-formed).

- [ ] **Step 3: Broaden the SQL predicates**

In `backend/internal/recipes/service.go`, find `List`'s query (the one selecting from `recipes r` with `WHERE (r.owner_user_id = $1 OR r.source_type = 'starter')`) and replace that WHERE clause with:

```sql
		 WHERE (r.owner_user_id IN (
		         SELECT hm2.user_id FROM household_members hm2
		         WHERE hm2.household_id = (SELECT household_id FROM household_members WHERE user_id = $1)
		       ) OR r.source_type = 'starter')
```

Do the same replacement in `Get`'s query (`WHERE r.id = $1 AND (r.owner_user_id = $2 OR r.source_type = 'starter')` — note the parameter order differs from `List`, adjust the subquery's `$1`/`$2` reference accordingly to match whichever placeholder number is the caller's `userID` in that specific query).

In `checkOwnership` (used by `Update`/`Delete`), change:

```go
	if ownerUserID == nil || *ownerUserID != userID {
		return ErrForbidden
	}
```

to a household-membership check instead of strict equality:

```go
	if ownerUserID == nil {
		return ErrForbidden
	}
	var sameHousehold bool
	err = tx.QueryRow(ctx,
		`SELECT EXISTS (
		   SELECT 1 FROM household_members a
		   JOIN household_members b ON b.household_id = a.household_id
		   WHERE a.user_id = $1 AND b.user_id = $2
		 )`,
		userID, *ownerUserID,
	).Scan(&sameHousehold)
	if err != nil {
		return err
	}
	if !sameHousehold {
		return ErrForbidden
	}
```

- [ ] **Step 4: Run the full recipes test suite to verify everything passes with no regressions**

Run: `cd backend && set -a && source ../.env && set +a && go test ./internal/recipes/... -v 2>&1 | tail -80`
Expected: all PASS, including every pre-existing test (they use single, non-household-joined users, so the subquery still resolves to just themselves).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/recipes/service.go backend/internal/recipes/service_test.go backend/internal/recipes/testdb_test.go
git commit -m "Broaden recipe visibility and edit/delete permission to household members"
```

---

### Task 7: household_id on weekly_plans, and broaden plans service

**Files:**
- Create: `backend/migrations/000026_weekly_plans_household_id.up.sql`
- Create: `backend/migrations/000026_weekly_plans_household_id.down.sql`
- Modify: `backend/internal/plans/service.go`
- Modify: `backend/internal/plans/testdb_test.go` (add `joinHousehold`, copied from Task 6)
- Modify: `backend/internal/plans/service_test.go`

**Interfaces:**
- Consumes: `household_members` table.
- Produces: `weekly_plans.household_id` column, unique on `(household_id, week_start_date)` instead of `(user_id, week_start_date)`. `GetOrCreateWeek`, `ListWeeks`, `checkPlanOwnership` all take/compare `household_id` derived from the caller's `userID` instead of `userID` directly — their public signatures (`userID uuid.UUID` as the first real argument) do not change, only what they resolve internally.

- [ ] **Step 1: Write the migration**

```sql
-- backend/migrations/000026_weekly_plans_household_id.up.sql
ALTER TABLE weekly_plans ADD COLUMN household_id uuid REFERENCES households(id);

UPDATE weekly_plans wp
SET household_id = hm.household_id
FROM household_members hm
WHERE hm.user_id = wp.user_id;

ALTER TABLE weekly_plans ALTER COLUMN household_id SET NOT NULL;
ALTER TABLE weekly_plans DROP CONSTRAINT weekly_plans_user_id_week_start_date_key;
ALTER TABLE weekly_plans ADD CONSTRAINT weekly_plans_household_id_week_start_date_key UNIQUE (household_id, week_start_date);
```

Before writing the down migration, confirm the exact name of the existing unique constraint golang-migrate's `000004`-or-whichever-created-`weekly_plans` migration gave it — run `psql "$DATABASE_URL" -c "\d weekly_plans"` from the repo root (with `.env` sourced) and use the printed constraint name verbatim in both the up migration's `DROP CONSTRAINT` line above and the down migration below; `weekly_plans_user_id_week_start_date_key` is Postgres's default auto-generated name for `UNIQUE (user_id, week_start_date)` but verify it rather than assume it.

```sql
-- backend/migrations/000026_weekly_plans_household_id.down.sql
ALTER TABLE weekly_plans DROP CONSTRAINT weekly_plans_household_id_week_start_date_key;
ALTER TABLE weekly_plans ADD CONSTRAINT weekly_plans_user_id_week_start_date_key UNIQUE (user_id, week_start_date);
ALTER TABLE weekly_plans DROP COLUMN household_id;
```

- [ ] **Step 2: Apply the migration**

Run: `cd backend && set -a && source ../.env && set +a && migrate -database "$DATABASE_URL" -path migrations up`
Expected: `26/u weekly_plans_household_id (...)`, no error.

- [ ] **Step 3: Write the failing plans tests**

Add `joinHousehold` (copied verbatim from Task 6's step 1) to `backend/internal/plans/testdb_test.go`, then add to `backend/internal/plans/service_test.go`:

```go
func TestGetOrCreateWeek_HouseholdMembersShareTheSamePlan(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)
	weekStart := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

	planA, err := svc.GetOrCreateWeek(context.Background(), userA, weekStart)
	if err != nil {
		t.Fatalf("GetOrCreateWeek(userA) returned error: %v", err)
	}
	planB, err := svc.GetOrCreateWeek(context.Background(), userB, weekStart)
	if err != nil {
		t.Fatalf("GetOrCreateWeek(userB) returned error: %v", err)
	}
	if planA.ID != planB.ID {
		t.Errorf("planA.ID = %v, planB.ID = %v, want the same plan for household members", planA.ID, planB.ID)
	}
}

func TestAddSlot_HouseholdMemberCanAddToPartnersPlan(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)
	recipeID := createTestRecipe(t, pool, userA)
	weekStart := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

	plan, err := svc.GetOrCreateWeek(context.Background(), userA, weekStart)
	if err != nil {
		t.Fatalf("GetOrCreateWeek returned error: %v", err)
	}

	slot, err := svc.AddSlot(context.Background(), userB, plan.ID, AddSlotInput{
		DayOfWeek: 0, MealType: "dinner", SlotOrder: 0, RecipeID: recipeID, ServingsMultiplier: 1,
	})
	if err != nil {
		t.Fatalf("AddSlot(userB, plan owned via household) returned error: %v", err)
	}
	if slot.Recipe.ID != recipeID {
		t.Errorf("slot.Recipe.ID = %v, want %v", slot.Recipe.ID, recipeID)
	}
}
```

Check `backend/internal/plans/testdb_test.go` for an existing `createTestRecipe`-style helper before adding a new one — grep `grep -n "func createTestRecipe\|func createTestUser" backend/internal/plans/testdb_test.go`. If one already exists with a different signature, use it as-is instead of the call shown above; adjust the test to match its real signature.

- [ ] **Step 4: Run tests to verify they fail**

Run: `cd backend && set -a && source ../.env && set +a && go test ./internal/plans/... -run 'TestGetOrCreateWeek_HouseholdMembersShareTheSamePlan|TestAddSlot_HouseholdMemberCanAddToPartnersPlan' -v`
Expected: FAIL (`planA.ID != planB.ID`, since `GetOrCreateWeek` still upserts on `user_id` alone at this point).

- [ ] **Step 5: Broaden the plans service**

In `backend/internal/plans/service.go`, add a helper and use it everywhere `user_id`/`userID` currently gates a `weekly_plans` row:

```go
func householdIDForUser(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
}, userID uuid.UUID) (uuid.UUID, error) {
	var householdID uuid.UUID
	err := q.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&householdID)
	return householdID, err
}
```

Change `GetOrCreateWeek`:

```go
func (s *Service) GetOrCreateWeek(ctx context.Context, userID uuid.UUID, weekStart time.Time) (WeeklyPlan, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WeeklyPlan{}, err
	}
	defer tx.Rollback(ctx)

	householdID, err := householdIDForUser(ctx, tx, userID)
	if err != nil {
		return WeeklyPlan{}, err
	}

	var plan WeeklyPlan
	err = tx.QueryRow(ctx,
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date) VALUES ($1, $2, $3)
		 ON CONFLICT (household_id, week_start_date) DO UPDATE SET household_id = EXCLUDED.household_id
		 RETURNING id, week_start_date`,
		userID, householdID, weekStart,
	).Scan(&plan.ID, &plan.WeekStartDate)
	if err != nil {
		return WeeklyPlan{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return WeeklyPlan{}, err
	}

	slots, err := s.loadSlots(ctx, plan.ID)
	if err != nil {
		return WeeklyPlan{}, err
	}
	plan.Slots = slots

	return plan, nil
}
```

Change `ListWeeks`:

```go
func (s *Service) ListWeeks(ctx context.Context, userID uuid.UUID) ([]WeeklyPlanSummary, error) {
	householdID, err := householdIDForUser(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx,
		`SELECT id, week_start_date FROM weekly_plans WHERE household_id = $1 ORDER BY week_start_date DESC`,
		householdID,
	)
	...
```

(keep the rest of `ListWeeks` unchanged below the query).

Change `checkPlanOwnership`:

```go
func checkPlanOwnership(ctx context.Context, tx pgx.Tx, userID, planID uuid.UUID) error {
	var planHouseholdID uuid.UUID
	err := tx.QueryRow(ctx, `SELECT household_id FROM weekly_plans WHERE id = $1`, planID).Scan(&planHouseholdID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	callerHouseholdID, err := householdIDForUser(ctx, tx, userID)
	if err != nil {
		return err
	}
	if planHouseholdID != callerHouseholdID {
		return ErrForbidden
	}
	return nil
}
```

Change `AddSlot`'s recipe-ownership check from `owner_user_id = $2` to the same household-subquery pattern Task 6 used in `recipes/service.go`'s `List`:

```go
	var recipeTitle string
	err = tx.QueryRow(ctx,
		`SELECT title FROM recipes WHERE id = $1 AND (
		   owner_user_id IN (SELECT user_id FROM household_members WHERE household_id = (SELECT household_id FROM household_members WHERE user_id = $2))
		   OR source_type = 'starter'
		 )`,
		input.RecipeID, userID,
	).Scan(&recipeTitle)
```

- [ ] **Step 6: Run the full plans test suite**

Run: `cd backend && set -a && source ../.env && set +a && go test ./internal/plans/... -v 2>&1 | tail -100`
Expected: all PASS, including pre-existing tests.

- [ ] **Step 7: Commit**

```bash
git add backend/migrations/000026_weekly_plans_household_id.up.sql backend/migrations/000026_weekly_plans_household_id.down.sql backend/internal/plans/service.go backend/internal/plans/service_test.go backend/internal/plans/testdb_test.go
git commit -m "Share weekly plans across household members"
```

---

### Task 8: Broaden grocery-list ownership to household

**Files:**
- Modify: `backend/internal/grocery/service.go` (`checkPlanOwnership`)
- Modify: `backend/internal/grocery/items.go` (`checkItemOwnership`)
- Modify: `backend/internal/grocery/testdb_test.go` (add `joinHousehold`, copied from Task 6)
- Modify: `backend/internal/grocery/service_test.go` or a new `backend/internal/grocery/household_test.go`

**Interfaces:**
- Consumes: `weekly_plans.household_id` from Task 7.
- Produces: no signature changes to `checkPlanOwnership`/`checkItemOwnership` — same as Task 7, only the SQL comparison changes from `wp.user_id`/`ownerID != userID` to a household comparison.

- [ ] **Step 1: Write the failing test**

Add `joinHousehold` to `backend/internal/grocery/testdb_test.go`, then add (choose whichever existing test file already sets up a plan+grocery list, e.g. `service_test.go`, and follow its exact existing fixture-building helpers rather than reinventing them — grep `grep -n "func Test" backend/internal/grocery/service_test.go | head -5` first to find the closest existing pattern to copy):

```go
func TestCheckPlanOwnership_HouseholdMemberCanAccessPartnersGroceryList(t *testing.T) {
	pool := testPool(t)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)

	var planID uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO weekly_plans (user_id, household_id, week_start_date)
		 VALUES ($1, (SELECT household_id FROM household_members WHERE user_id = $1), '2026-02-02')
		 RETURNING id`,
		userA,
	).Scan(&planID)
	if err != nil {
		t.Fatalf("seeding weekly plan: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM weekly_plans WHERE id = $1`, planID)
	})

	svc := NewService(pool)
	if err := checkPlanOwnership(context.Background(), pool, userB, planID); err != nil {
		t.Errorf("checkPlanOwnership(userB, partner's plan) = %v, want nil", err)
	}
	_ = svc
}
```

Adjust the exact `queryer`/`pgxpool.Pool` argument type passed to `checkPlanOwnership` to match its real signature in `backend/internal/grocery/service.go` (it takes a `queryer` interface per the file structure notes above — `pool` satisfies that interface already, same as every other test in this file calling it directly).

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && set -a && source ../.env && set +a && go test ./internal/grocery/... -run TestCheckPlanOwnership_HouseholdMemberCanAccessPartnersGroceryList -v`
Expected: FAIL with `ErrForbidden`.

- [ ] **Step 3: Broaden checkPlanOwnership and checkItemOwnership**

In `backend/internal/grocery/service.go`, change `checkPlanOwnership`:

```go
func checkPlanOwnership(ctx context.Context, q queryer, userID, planID uuid.UUID) error {
	var planHouseholdID uuid.UUID
	err := q.QueryRow(ctx, `SELECT household_id FROM weekly_plans WHERE id = $1`, planID).Scan(&planHouseholdID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	var callerHouseholdID uuid.UUID
	if err := q.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&callerHouseholdID); err != nil {
		return err
	}
	if planHouseholdID != callerHouseholdID {
		return ErrForbidden
	}
	return nil
}
```

In `backend/internal/grocery/items.go`, change `checkItemOwnership`:

```go
func checkItemOwnership(ctx context.Context, q queryer, userID, itemID uuid.UUID) (listID uuid.UUID, err error) {
	var planHouseholdID uuid.UUID
	err = q.QueryRow(ctx,
		`SELECT gl.id, wp.household_id
		 FROM grocery_list_items gli
		 JOIN grocery_lists gl ON gl.id = gli.grocery_list_id
		 JOIN weekly_plans wp ON wp.id = gl.weekly_plan_id
		 WHERE gli.id = $1`,
		itemID,
	).Scan(&listID, &planHouseholdID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.UUID{}, ErrNotFound
		}
		return uuid.UUID{}, err
	}
	var callerHouseholdID uuid.UUID
	if err := q.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&callerHouseholdID); err != nil {
		return uuid.UUID{}, err
	}
	if planHouseholdID != callerHouseholdID {
		return uuid.UUID{}, ErrForbidden
	}
	return listID, nil
}
```

- [ ] **Step 4: Run the full grocery test suite**

Run: `cd backend && set -a && source ../.env && set +a && go test ./internal/grocery/... -v 2>&1 | tail -100`
Expected: all PASS.

- [ ] **Step 5: Run the entire backend test suite as a final regression check**

Run: `cd backend && set -a && source ../.env && set +a && go build ./... && go test ./... 2>&1 | tail -40`
Expected: every package `ok`.

- [ ] **Step 6: Commit**

```bash
git add backend/internal/grocery/service.go backend/internal/grocery/items.go backend/internal/grocery/testdb_test.go backend/internal/grocery/service_test.go
git commit -m "Share grocery lists across household members"
```

---

### Task 9: Frontend api.ts household functions

**Files:**
- Modify: `frontend/src/lib/api.ts`
- Modify: `frontend/src/lib/api.test.ts`

**Interfaces:**
- Produces:
  - `interface HouseholdMember { userId: string; email: string }`
  - `interface HouseholdInvite { id: string; invitingEmail: string; invitedEmail: string; status: 'pending' | 'accepted' | 'declined' | 'canceled' }`
  - `function getHouseholdMembers(): Promise<HouseholdMember[]>`
  - `function getHouseholdInvites(): Promise<{ sent: HouseholdInvite[]; received: HouseholdInvite[] }>`
  - `function sendHouseholdInvite(email: string): Promise<HouseholdInvite>`
  - `function acceptHouseholdInvite(id: string): Promise<HouseholdInvite>`
  - `function declineHouseholdInvite(id: string): Promise<void>`
  - `function cancelHouseholdInvite(id: string): Promise<void>`
  - `function leaveHousehold(): Promise<void>`

  These are consumed directly by Task 10's Settings page.

- [ ] **Step 1: Write the failing tests**

Append to `frontend/src/lib/api.test.ts` (match the existing file's `fetchMock`/`jsonResponse` helper pattern already used by the `createRecipe`/`updateRecipe` tests there — read the top of that file first to copy the exact mocking setup rather than guessing at it):

```ts
it('getHouseholdMembers issues a GET to /household', async () => {
  fetchMock.mockResolvedValueOnce(jsonResponse(200, { members: [{ userId: 'u1', email: 'a@example.com' }] }))
  const members = await getHouseholdMembers()
  expect(fetchMock.mock.calls[0][0]).toContain('/household')
  expect(members).toEqual([{ userId: 'u1', email: 'a@example.com' }])
})

it('sendHouseholdInvite issues a POST to /household/invites with the email', async () => {
  fetchMock.mockResolvedValueOnce(jsonResponse(201, { id: 'i1', invitingEmail: 'a@example.com', invitedEmail: 'b@example.com', status: 'pending' }))
  await sendHouseholdInvite('b@example.com')
  expect(fetchMock.mock.calls[0][0]).toContain('/household/invites')
  expect(fetchMock.mock.calls[0][1].method).toBe('POST')
  expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ email: 'b@example.com' })
})

it('acceptHouseholdInvite issues a POST to /household/invites/:id/accept', async () => {
  fetchMock.mockResolvedValueOnce(jsonResponse(200, { id: 'i1', invitingEmail: 'a@example.com', invitedEmail: 'b@example.com', status: 'accepted' }))
  await acceptHouseholdInvite('i1')
  expect(fetchMock.mock.calls[0][0]).toContain('/household/invites/i1/accept')
})

it('leaveHousehold issues a POST to /household/leave', async () => {
  fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }))
  await leaveHousehold()
  expect(fetchMock.mock.calls[0][0]).toContain('/household/leave')
})
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd frontend && npx vitest run src/lib/api.test.ts`
Expected: FAIL — the new functions don't exist yet.

- [ ] **Step 3: Implement**

Append to `frontend/src/lib/api.ts`:

```ts
export interface HouseholdMember {
  userId: string
  email: string
}

export interface HouseholdInvite {
  id: string
  invitingEmail: string
  invitedEmail: string
  status: 'pending' | 'accepted' | 'declined' | 'canceled'
}

export async function getHouseholdMembers() {
  const { members } = await request<{ members: HouseholdMember[] }>('/household')
  return members
}

export function getHouseholdInvites() {
  return request<{ sent: HouseholdInvite[]; received: HouseholdInvite[] }>('/household/invites')
}

export function sendHouseholdInvite(email: string) {
  return request<HouseholdInvite>('/household/invites', {
    method: 'POST',
    body: JSON.stringify({ email }),
  })
}

export function acceptHouseholdInvite(id: string) {
  return request<HouseholdInvite>(`/household/invites/${id}/accept`, { method: 'POST' })
}

export function declineHouseholdInvite(id: string) {
  return request<void>(`/household/invites/${id}/decline`, { method: 'POST' })
}

export function cancelHouseholdInvite(id: string) {
  return request<void>(`/household/invites/${id}`, { method: 'DELETE' })
}

export function leaveHousehold() {
  return request<void>('/household/leave', { method: 'POST' })
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd frontend && npx vitest run src/lib/api.test.ts`
Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/api.ts frontend/src/lib/api.test.ts
git commit -m "Add household API client functions"
```

---

### Task 10: Settings page UI, route, and nav entry

**Files:**
- Create: `frontend/src/pages/SettingsPage.tsx`
- Create: `frontend/src/pages/SettingsPage.module.css`
- Create: `frontend/src/pages/SettingsPage.test.tsx`
- Modify: `frontend/src/App.tsx`
- Modify: `frontend/src/components/Layout.tsx`

**Interfaces:**
- Consumes: `api.getHouseholdMembers`, `api.getHouseholdInvites`, `api.sendHouseholdInvite`, `api.acceptHouseholdInvite`, `api.declineHouseholdInvite`, `api.cancelHouseholdInvite`, `api.leaveHousehold` from Task 9; `useAuth()` from `frontend/src/lib/AuthContext.tsx` for the account-email display fallback.
- Produces: route `/settings` (protected, same as `/planner`); a "Settings" link in `Layout`'s nav.

- [ ] **Step 1: Write the failing test**

```tsx
// frontend/src/pages/SettingsPage.test.tsx
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { SettingsPage } from './SettingsPage'
import { TestQueryProvider } from '../test/TestQueryProvider'
import * as api from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return {
    ...actual,
    getHouseholdMembers: vi.fn(),
    getHouseholdInvites: vi.fn(),
    sendHouseholdInvite: vi.fn(),
    acceptHouseholdInvite: vi.fn(),
    declineHouseholdInvite: vi.fn(),
    cancelHouseholdInvite: vi.fn(),
    leaveHousehold: vi.fn(),
  }
})

const mockedMembers = vi.mocked(api.getHouseholdMembers)
const mockedInvites = vi.mocked(api.getHouseholdInvites)
const mockedSendInvite = vi.mocked(api.sendHouseholdInvite)
const mockedAccept = vi.mocked(api.acceptHouseholdInvite)
const mockedDecline = vi.mocked(api.declineHouseholdInvite)
const mockedCancel = vi.mocked(api.cancelHouseholdInvite)
const mockedLeave = vi.mocked(api.leaveHousehold)

function renderPage() {
  return render(
    <TestQueryProvider>
      <SettingsPage />
    </TestQueryProvider>,
  )
}

describe('SettingsPage', () => {
  beforeEach(() => {
    mockedMembers.mockReset().mockResolvedValue([{ userId: 'u1', email: 'me@example.com' }])
    mockedInvites.mockReset().mockResolvedValue({ sent: [], received: [] })
    mockedSendInvite.mockReset()
    mockedAccept.mockReset()
    mockedDecline.mockReset()
    mockedCancel.mockReset()
    mockedLeave.mockReset()
  })

  it('shows current household members', async () => {
    renderPage()
    expect(await screen.findByText('me@example.com')).toBeInTheDocument()
  })

  it('sends an invite by email', async () => {
    mockedSendInvite.mockResolvedValue({ id: 'i1', invitingEmail: 'me@example.com', invitedEmail: 'partner@example.com', status: 'pending' })
    const user = userEvent.setup()
    renderPage()

    await user.type(await screen.findByLabelText(/invite by email/i), 'partner@example.com')
    await user.click(screen.getByRole('button', { name: /send invite/i }))

    await waitFor(() => expect(mockedSendInvite).toHaveBeenCalledWith('partner@example.com'))
  })

  it('shows a received invite with accept/decline actions', async () => {
    mockedInvites.mockResolvedValue({
      sent: [],
      received: [{ id: 'i2', invitingEmail: 'partner@example.com', invitedEmail: 'me@example.com', status: 'pending' }],
    })
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('partner@example.com')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /accept/i }))

    await waitFor(() => expect(mockedAccept).toHaveBeenCalledWith('i2'))
  })

  it('cancels a sent invite', async () => {
    mockedInvites.mockResolvedValue({
      sent: [{ id: 'i3', invitingEmail: 'me@example.com', invitedEmail: 'partner@example.com', status: 'pending' }],
      received: [],
    })
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('partner@example.com')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /cancel/i }))

    await waitFor(() => expect(mockedCancel).toHaveBeenCalledWith('i3'))
  })

  it('leaves the household', async () => {
    mockedMembers.mockResolvedValue([
      { userId: 'u1', email: 'me@example.com' },
      { userId: 'u2', email: 'partner@example.com' },
    ])
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('partner@example.com')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /leave household/i }))
    await user.click(screen.getByRole('button', { name: /confirm/i }))

    await waitFor(() => expect(mockedLeave).toHaveBeenCalled())
  })
})
```

Check `frontend/src/test/TestQueryProvider.tsx` exists and exports `TestQueryProvider` (used throughout the existing test suite, e.g. `RecipeFormPage.test.tsx`) before relying on it here — it already does per the earlier codebase audit, so this import should resolve without changes.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd frontend && npx vitest run src/pages/SettingsPage.test.tsx`
Expected: FAIL — `Cannot find module './SettingsPage'`.

- [ ] **Step 3: Implement the Settings page**

```tsx
// frontend/src/pages/SettingsPage.tsx
import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../lib/api'
import { ApiError } from '../lib/api'
import { useAuth } from '../lib/AuthContext'
import styles from './SettingsPage.module.css'

export function SettingsPage() {
  const { user } = useAuth()
  const queryClient = useQueryClient()
  const [inviteEmail, setInviteEmail] = useState('')
  const [inviteError, setInviteError] = useState<string | null>(null)
  const [confirmingLeave, setConfirmingLeave] = useState(false)

  const { data: members = [] } = useQuery({ queryKey: ['household', 'members'], queryFn: api.getHouseholdMembers })
  const { data: invites = { sent: [], received: [] } } = useQuery({
    queryKey: ['household', 'invites'],
    queryFn: api.getHouseholdInvites,
  })

  function invalidateHousehold() {
    queryClient.invalidateQueries({ queryKey: ['household'] })
  }

  const sendInviteMutation = useMutation({
    mutationFn: (email: string) => api.sendHouseholdInvite(email),
    onSuccess: () => {
      setInviteEmail('')
      invalidateHousehold()
    },
    onError: (err) => setInviteError(err instanceof ApiError ? err.message : 'Something went wrong.'),
  })

  const acceptMutation = useMutation({
    mutationFn: (id: string) => api.acceptHouseholdInvite(id),
    onSuccess: invalidateHousehold,
  })
  const declineMutation = useMutation({
    mutationFn: (id: string) => api.declineHouseholdInvite(id),
    onSuccess: invalidateHousehold,
  })
  const cancelMutation = useMutation({
    mutationFn: (id: string) => api.cancelHouseholdInvite(id),
    onSuccess: invalidateHousehold,
  })
  const leaveMutation = useMutation({
    mutationFn: () => api.leaveHousehold(),
    onSuccess: invalidateHousehold,
  })

  function handleSendInvite(e: FormEvent) {
    e.preventDefault()
    setInviteError(null)
    sendInviteMutation.mutate(inviteEmail)
  }

  const isShared = members.length > 1

  return (
    <div className={styles.root}>
      <h1>Settings</h1>

      <section className={styles.card}>
        <h2>Account</h2>
        <p>{user?.email ?? 'Signed in'}</p>
      </section>

      <section className={styles.card}>
        <h2>Household</h2>
        <ul className={styles.memberList}>
          {members.map((m) => (
            <li key={m.userId}>{m.email}</li>
          ))}
        </ul>

        {!isShared && (
          <form onSubmit={handleSendInvite} className={styles.inviteForm}>
            <label htmlFor="inviteEmail">Invite by email</label>
            <input
              id="inviteEmail"
              type="email"
              required
              value={inviteEmail}
              onChange={(e) => setInviteEmail(e.target.value)}
            />
            <button type="submit" disabled={sendInviteMutation.isPending}>
              Send invite
            </button>
          </form>
        )}
        {inviteError && <p className="error-text">{inviteError}</p>}

        {invites.received.length > 0 && (
          <div className={styles.inviteList}>
            <h3>Received invites</h3>
            {invites.received.map((inv) => (
              <div key={inv.id} className={styles.inviteRow}>
                <span>{inv.invitingEmail}</span>
                <button type="button" onClick={() => acceptMutation.mutate(inv.id)}>
                  Accept
                </button>
                <button type="button" onClick={() => declineMutation.mutate(inv.id)}>
                  Decline
                </button>
              </div>
            ))}
          </div>
        )}

        {invites.sent.length > 0 && (
          <div className={styles.inviteList}>
            <h3>Sent invites</h3>
            {invites.sent.map((inv) => (
              <div key={inv.id} className={styles.inviteRow}>
                <span>{inv.invitedEmail}</span>
                <button type="button" onClick={() => cancelMutation.mutate(inv.id)}>
                  Cancel
                </button>
              </div>
            ))}
          </div>
        )}

        {isShared && (
          <div className={styles.leaveSection}>
            {!confirmingLeave ? (
              <button type="button" className={styles.leave} onClick={() => setConfirmingLeave(true)}>
                Leave household
              </button>
            ) : (
              <div className={styles.leaveConfirm}>
                <p>Leaving will start you fresh with an empty plan and grocery list. Your partner keeps the shared data.</p>
                <button type="button" onClick={() => leaveMutation.mutate()}>
                  Confirm
                </button>
                <button type="button" onClick={() => setConfirmingLeave(false)}>
                  Never mind
                </button>
              </div>
            )}
          </div>
        )}
      </section>
    </div>
  )
}
```

```css
/* frontend/src/pages/SettingsPage.module.css */
.root {
  max-width: 640px;
  margin: 0 auto;
}

.card {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: var(--space-3);
  margin-bottom: var(--space-3);
}

.memberList {
  list-style: none;
  padding: 0;
  margin: 0 0 var(--space-2);
}

.inviteForm {
  display: flex;
  gap: var(--space-2);
  align-items: end;
}

.inviteList {
  margin-top: var(--space-3);
}

.inviteRow {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  padding: var(--space-1) 0;
}

.leaveSection {
  margin-top: var(--space-3);
}

.leave {
  background: transparent;
  color: var(--danger);
  box-shadow: inset 0 0 0 2px var(--danger);
}

.leaveConfirm {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}
```

Note: the CSS variables above (`--surface`, `--border`, `--radius-sm`, `--space-2`, `--space-3`, `--danger`) are assumed from this codebase's existing design tokens (seen in `IngredientRow.module.css` and `RecipeForm.tsx` earlier) — grep `grep -rn "^  --" frontend/src -r --include="*.css" | grep -i "surface\|border\|danger\|space-2\|space-3\|radius-sm"` to confirm each name exists in the global stylesheet before using it verbatim; substitute the real token names if any differ.

- [ ] **Step 4: Wire the route and nav link**

In `frontend/src/App.tsx`, add `import { SettingsPage } from './pages/SettingsPage'` and, inside the existing `<Route element={<ProtectedRoute />}>` block (alongside `/planner`), add:

```tsx
<Route path="/settings" element={<SettingsPage />} />
```

In `frontend/src/components/Layout.tsx`, inside the `{isAuthenticated && (...)}` block's `<div className={styles.links}>`, add:

```tsx
<Link to="/settings" className={styles.link}>
  Settings
</Link>
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `cd frontend && npx vitest run src/pages/SettingsPage.test.tsx`
Expected: all PASS.

- [ ] **Step 6: Run the full frontend suite and typecheck as a final regression check**

Run: `cd frontend && npx vitest run 2>&1 | tail -20 && npx tsc -b --force 2>&1 | tail -20`
Expected: no new failures beyond the two pre-existing, unrelated ones already known (the date-flaky `PlannerPage.test.tsx` test and the `GroceryListPage.test.tsx` `GroceryListItem`/`ingredientId` type error).

- [ ] **Step 7: Commit**

```bash
git add frontend/src/pages/SettingsPage.tsx frontend/src/pages/SettingsPage.module.css frontend/src/pages/SettingsPage.test.tsx frontend/src/App.tsx frontend/src/components/Layout.tsx
git commit -m "Add Settings page with household invite/accept/leave UI"
```

---

## Self-Review Notes

- **Spec coverage:** every spec section has a task — Task 1 (households/members + trigger), Task 2 (invites table), Tasks 3-4 (invite service logic incl. leave), Task 5 (HTTP surface), Task 6 (recipes broadening), Task 7 (plans + weekly_plans schema change), Task 8 (grocery broadening), Tasks 9-10 (frontend). The spec's two "open questions" (attribution on shared items, orphaned-household cleanup) are intentionally deferred, matching the spec's own "Open questions / deferred" section.
- **Placeholder scan:** Task 3 Step 1 and Task 5 Step 1 each contain one deliberately-broken line flagged inline with explicit instructions to write the corrected version directly — these are pedagogical markers about *why* the "verify it fails" step is meaningful, not unresolved TODOs; the corrected code to actually write is given in full immediately after each. Several steps ask the implementer to `grep` for an exact existing name (a unique constraint name, a `ContextWithUserID`-style test helper, existing CSS token names) before using it — these are verification steps against a moving codebase, not missing design decisions; the fallback behavior in each case is spelled out.
- **Type consistency:** `HouseholdIDForUser`/`householdIDForUser` naming is consistent within each task; `Invite`/`inviteResponse` fields match between `household/service.go` (Task 3-4) and `household/handler.go` (Task 5); frontend `HouseholdInvite`/`HouseholdMember` field names (`invitingEmail`, `invitedEmail`, `userId`, `email`) match the JSON keys the Go handler actually emits (`inviteResponse`/`memberResponse` struct tags in Task 5).
