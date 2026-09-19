# Grocery Live Sync Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When one household member changes the shared grocery list, the other member's open list updates without a refresh, with a brief highlight and a short toast, and a phone that was suspended catches up when it returns.

**Architecture:** An in-memory, household-keyed hub on the Go backend fans payload-free invalidation events (`groceryList.changed` / `groceryList.deleted`) out to open Server-Sent-Event streams. Streams authenticate with a short-lived single-use ticket. On the frontend, one hook mounted in `Layout` owns the stream and reconnects on its own; on any event, reconnect, or return-to-foreground it refetches the list, diffs it against what the screen last showed, and drives a highlight and a toast.

**Tech Stack:** Go 1.27 stdlib `net/http` + pgx (no new dependency), React 19 + TanStack Query 5 + Vitest/Testing Library, `EventSource`.

**Spec:** `docs/superpowers/specs/2026-09-19-grocery-live-sync-design.md` (amended alongside this plan; see "Deviations from the spec" below).

## Global Constraints

- SSE only, stdlib only: no new Go dependency, no WebSocket.
- Events are payload-free invalidation signals. SSE event names and data: `groceryList.changed` `{"planId": uuid, "origin": string}`; `groceryList.deleted` `{"planId": uuid, "origin": string}`; `ping` `{}`.
- Timings: heartbeat `ping` every 25 s; ticket valid 30 s and single-use; server closes a stream after about 30 min; per-write deadline about 10 s; client watchdog 60 s; reconnect backoff 1 s doubling to a 30 s cap, with random jitter; highlight about 2 s; toast about 4 s.
- Publish only **after** the mutation commits. `Publish` never blocks and returns no error; a publish problem must never fail the request.
- The event/catch-up refresh path uses `api.getGroceryList` only, **never** `generateGroceryList`. A 404 during a refresh means "deleted."
- Toast copy: `Milk added`, `Milk removed`, `3 items added`, `Grocery list deleted`. Check-offs get the highlight only, no toast. Toast lives in an `aria-live="polite"` region. Highlight becomes a static outline under `prefers-reduced-motion`.
- Writes stay on the existing HTTP endpoints. Nothing is sent client-to-server over the stream.
- Backend tests that touch the database need Postgres reachable via `DATABASE_URL` (or `/home/bash/Dev/tablewise/.env`); they skip when it is unset and fail if it is set but unreachable. Start the local database before running them.
- Every commit ends with `Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>`. One commit per task.
- Frontend tests import `describe/it/expect/vi` explicitly (no Vitest globals). Run `npx oxlint` in `frontend/` before the frontend commits.

## Deviations from the spec

Found while reading the code to write this plan. The spec file has been amended to match; none of these change what the user sees.

1. **Origin travels in the request context, not as a service argument.** `events.OriginMiddleware` copies `X-Client-Id` into the context; services read it with `events.OriginFromContext`. This avoids changing ~10 service signatures and every test that calls them.
2. **Coalescing is per plan, latest type wins, not a single flag.** A one-slot buffer would let an event for plan B overwrite an unread event for plan A. Pending events are keyed by `planId`; a later event replaces the type (so delete→regenerate collapses to `changed`, change→delete collapses to `deleted`) and conflicting origins collapse to `""` so nobody ignores a remote change by mistake.
3. **Refresh uses a manual fetch with a sequence guard**, not `invalidateQueries`'s cancel-refetch behavior, because the diff needs the before and after lists.
4. **`refetchOnReconnect` is also turned off** for the grocery query (the spec only named window focus). Both go through `loadOrGenerateGroceryList`, which regenerates a deleted list on 404.
5. **The hook is a no-op when `EventSource` is undefined** (jsdom, very old browsers).
6. **Task 0 is a prerequisite bug fix that is not in the spec:** `checkListOwnership` still compares against the plan's creator, so a household member who did not create the plan gets `403` on add-manual-item, delete, approve, and the ambiguity/unit-conflict endpoints. Live sync is pointless if the second member can't write. See Task 0.

## File Structure

**Backend — create**
- `backend/internal/events/hub.go` — `Event`, `Hub`, `Subscription` (household-keyed fan-out with per-plan coalescing, `DisconnectUser`).
- `backend/internal/events/tickets.go` — `TicketStore` (single-use, expiring stream tickets).
- `backend/internal/events/origin.go` — `X-Client-Id` middleware and context helpers.
- `backend/internal/events/handler.go` — `Handler.Ticket` and `Handler.Stream` (SSE), `Config`.
- `backend/internal/events/{hub,tickets,origin,handler}_test.go`
- `backend/internal/grocery/publish_test.go`
- `backend/internal/household/disconnect_test.go`

**Backend — modify**
- `backend/internal/grocery/ambiguity.go` (Task 0 permission fix; publish in `ResolveAmbiguity`, `Approve`)
- `backend/internal/grocery/service.go` (`Notifier`, helpers; publish in `DeleteList`)
- `backend/internal/grocery/{items,generate,unit_conflict}.go` (publish points)
- `backend/internal/grocery/{household_test,testdb_test}.go` (Task 0 test and helpers)
- `backend/internal/household/service.go` (disconnect on `Accept`/`Leave`)
- `backend/internal/httpapi/{router,cors,cors_test}.go`
- `backend/cmd/server/main.go`

**Frontend — create**
- `frontend/src/lib/useHouseholdEvents.ts` (+ test) — connection lifecycle only; knows nothing about the grocery list.
- `frontend/src/lib/diffGroceryList.ts` (+ test) — pure diff and toast wording.
- `frontend/src/lib/liveSync.ts` (+ test) — tiny external store for highlights and the toast.
- `frontend/src/lib/groceryRefresh.ts` (+ test) — the one refresh path.
- `frontend/src/lib/api.events.test.ts`
- `frontend/src/components/Toast.tsx`, `Toast.module.css`, `Toast.test.tsx`
- `frontend/src/components/LiveSync.tsx`, `LiveSync.test.tsx` — wires hook → refresh → store, renders the toast.

**Frontend — modify**
- `frontend/src/lib/api.ts` (client id, header, ticket call)
- `frontend/src/components/Layout.tsx` (mount `LiveSync`)
- `frontend/src/pages/GroceryListPage.tsx`, `.module.css`, `.test.tsx` (highlight, query options)

**Docs — modify:** `docs/api-contract.md`, `docs/manual-test-checklist.md`, `docs/roadmap.md`

**Commit units from the spec:** (1) Tasks 1–3, (2) Task 4, (3) Task 5, (4) Tasks 6–7, (5) Tasks 8–13; Task 0 and Task 14 stand alone.

---

### Task 0: Fix list-level grocery permissions to use the household (prerequisite bug)

**Why:** `checkListOwnership` (`backend/internal/grocery/ambiguity.go:64-82`) selects `wp.user_id` and returns `ErrForbidden` unless it equals the caller. The household work broadened `checkPlanOwnership` and `checkItemOwnership` to household scope but missed this one. Every method that calls it is therefore creator-only: `AddManualItem`, `DeleteList`, `ListAmbiguities`, `ResolveAmbiguity`, `ListUnitConflicts`, `ResolveUnitConflict`, `Approve`. The other household member gets `403`. (Item check/uncheck/remove, plan access, and `Generate` already use household scope.) This was found by reading the code and could not be reproduced at runtime because no database was reachable when the plan was written; Step 2 reproduces it. Merge decisions (`ingredient_merge_decisions`) are deliberately still per-user; that is a separate question and is not changed here.

**Files:**
- Modify: `backend/internal/grocery/ambiguity.go:64-82`
- Modify: `backend/internal/grocery/testdb_test.go` (add `createEmptyList`)
- Test: `backend/internal/grocery/household_test.go`

**Interfaces:**
- Produces: `createEmptyList(t, pool, planID) uuid.UUID` test helper (used again in Task 4). `checkListOwnership(ctx, q, userID, listID) error` keeps its signature; it now returns `nil` for any member of the plan's household.

- [ ] **Step 1: Write the failing test**

Append to `backend/internal/grocery/testdb_test.go`:

```go
func createEmptyList(t *testing.T, pool *pgxpool.Pool, planID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(),
		`INSERT INTO grocery_lists (weekly_plan_id) VALUES ($1) RETURNING id`,
		planID,
	).Scan(&id)
	if err != nil {
		t.Fatalf("creating test grocery list: %v", err)
	}
	// grocery_lists cascades from weekly_plans, which cascades from users.
	return id
}
```

Replace the import block of `backend/internal/grocery/household_test.go` with:

```go
import (
	"context"
	"errors"
	"testing"
)
```

and append:

```go
// TestCheckListOwnership_HouseholdMemberCanAccessPartnersList proves the
// list-level check (used by add-manual-item, delete, approve, and the
// ambiguity/unit-conflict endpoints) scopes to the household like the plan-
// and item-level checks do, and still rejects someone outside it.
func TestCheckListOwnership_HouseholdMemberCanAccessPartnersList(t *testing.T) {
	pool := testPool(t)
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	outsider := createTestUser(t, pool)
	joinHousehold(t, pool, userA, userB)

	planID := createTestWeekOn(t, pool, userA, "2026-02-09")
	listID := createEmptyList(t, pool, planID)

	if err := checkListOwnership(context.Background(), pool, userB, listID); err != nil {
		t.Errorf("checkListOwnership(userB, partner's list) = %v, want nil", err)
	}
	if err := checkListOwnership(context.Background(), pool, outsider, listID); !errors.Is(err, ErrForbidden) {
		t.Errorf("checkListOwnership(outsider) = %v, want ErrForbidden", err)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd backend && go test ./internal/grocery/ -run TestCheckListOwnership_HouseholdMemberCanAccessPartnersList -v`
Expected: FAIL with `checkListOwnership(userB, partner's list) = not permitted to access this plan's grocery list, want nil`

- [ ] **Step 3: Write the minimal fix**

Replace `checkListOwnership` in `backend/internal/grocery/ambiguity.go` (lines 64-82) with:

```go
func checkListOwnership(ctx context.Context, q queryer, userID, listID uuid.UUID) error {
	var planHouseholdID uuid.UUID
	err := q.QueryRow(ctx,
		`SELECT wp.household_id FROM grocery_lists gl
		 JOIN weekly_plans wp ON wp.id = gl.weekly_plan_id
		 WHERE gl.id = $1`,
		listID,
	).Scan(&planHouseholdID)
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

- [ ] **Step 4: Run the grocery package tests**

Run: `cd backend && go test ./internal/grocery/ -v 2>&1 | tail -30`
Expected: the new test PASSes and every existing test still PASSes (solo users each have their own household, so behavior for them is unchanged).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/grocery/ambiguity.go backend/internal/grocery/household_test.go backend/internal/grocery/testdb_test.go
git commit -m "Fix list-level grocery permissions to use household, not plan creator

checkListOwnership still compared against weekly_plans.user_id, so a
household member who did not create the plan got 403 on add-item, delete,
approve, and the ambiguity/unit-conflict endpoints.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 1: Event hub

**Files:**
- Create: `backend/internal/events/hub.go`
- Test: `backend/internal/events/hub_test.go`

**Interfaces:**
- Produces (used by Tasks 3, 4, 5):
  - `const TypeGroceryListChanged = "groceryList.changed"`, `const TypeGroceryListDeleted = "groceryList.deleted"`
  - `type Event struct { Type string; PlanID uuid.UUID; Origin string }`
  - `func NewHub() *Hub`
  - `func (h *Hub) Subscribe(userID, householdID uuid.UUID) *Subscription`
  - `func (h *Hub) Publish(householdID uuid.UUID, ev Event)` — non-blocking, no error
  - `func (h *Hub) DisconnectUser(userID uuid.UUID)`
  - `func (s *Subscription) C() <-chan struct{}` (signals "pending events exist"), `Done() <-chan struct{}` (closed on `Close`/disconnect), `Drain() []Event`, `Close()`

- [ ] **Step 1: Write the failing tests**

Create `backend/internal/events/hub_test.go`:

```go
package events

import (
	"testing"

	"github.com/google/uuid"
)

func subscriberCount(h *Hub, householdID uuid.UUID) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[householdID])
}

func notified(s *Subscription) bool {
	select {
	case <-s.C():
		return true
	default:
		return false
	}
}

func TestHub_PublishReachesOnlySubscribersOfThatHousehold(t *testing.T) {
	hub := NewHub()
	householdA, householdB := uuid.New(), uuid.New()
	subA := hub.Subscribe(uuid.New(), householdA)
	defer subA.Close()
	subB := hub.Subscribe(uuid.New(), householdB)
	defer subB.Close()

	plan := uuid.New()
	hub.Publish(householdA, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "tab-1"})

	if !notified(subA) {
		t.Fatal("subscriber in the target household was not notified")
	}
	got := subA.Drain()
	if len(got) != 1 || got[0].PlanID != plan || got[0].Origin != "tab-1" || got[0].Type != TypeGroceryListChanged {
		t.Errorf("Drain() = %+v, want one changed event for plan %v from tab-1", got, plan)
	}
	if notified(subB) {
		t.Error("subscriber in a different household was notified")
	}
}

func TestHub_CoalescesPerPlanAndKeepsDistinctPlans(t *testing.T) {
	hub := NewHub()
	household := uuid.New()
	sub := hub.Subscribe(uuid.New(), household)
	defer sub.Close()

	planA, planB := uuid.New(), uuid.New()
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: planA, Origin: "x"})
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: planA, Origin: "x"})
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: planB, Origin: "x"})

	got := sub.Drain()
	if len(got) != 2 || got[0].PlanID != planA || got[1].PlanID != planB {
		t.Fatalf("Drain() = %+v, want one event per plan, in first-seen order (A then B)", got)
	}
	if again := sub.Drain(); len(again) != 0 {
		t.Errorf("second Drain() = %+v, want empty", again)
	}
}

func TestHub_LatestTypeWinsWithinAPlan(t *testing.T) {
	hub := NewHub()
	household := uuid.New()
	sub := hub.Subscribe(uuid.New(), household)
	defer sub.Close()
	plan := uuid.New()

	// changed then deleted collapses to deleted...
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "x"})
	hub.Publish(household, Event{Type: TypeGroceryListDeleted, PlanID: plan, Origin: "x"})
	if got := sub.Drain(); len(got) != 1 || got[0].Type != TypeGroceryListDeleted {
		t.Fatalf("Drain() = %+v, want a single deleted event", got)
	}

	// ...and delete then regenerate collapses to changed.
	hub.Publish(household, Event{Type: TypeGroceryListDeleted, PlanID: plan, Origin: "x"})
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "x"})
	if got := sub.Drain(); len(got) != 1 || got[0].Type != TypeGroceryListChanged {
		t.Fatalf("Drain() = %+v, want a single changed event", got)
	}
}

func TestHub_ConflictingOriginsCollapseToEmpty(t *testing.T) {
	hub := NewHub()
	household := uuid.New()
	sub := hub.Subscribe(uuid.New(), household)
	defer sub.Close()
	plan := uuid.New()

	// Two different tabs changed the same list before the reader woke up. If
	// the last origin won, the last writer's tab would ignore the batch and
	// miss the other tab's change.
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "tab-1"})
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "tab-2"})

	got := sub.Drain()
	if len(got) != 1 || got[0].Origin != "" {
		t.Errorf("Drain() = %+v, want one event with an empty origin", got)
	}
}

func TestHub_CloseStopsDeliveryAndUnregisters(t *testing.T) {
	hub := NewHub()
	household := uuid.New()
	sub := hub.Subscribe(uuid.New(), household)

	sub.Close()
	sub.Close() // idempotent

	select {
	case <-sub.Done():
	default:
		t.Error("Done() not closed after Close()")
	}
	if got := subscriberCount(hub, household); got != 0 {
		t.Errorf("subscriberCount = %d, want 0", got)
	}
	hub.Publish(household, Event{Type: TypeGroceryListChanged, PlanID: uuid.New()})
	if notified(sub) {
		t.Error("closed subscription was notified")
	}
}

func TestHub_DisconnectUserClosesAllTheirSubscriptionsOnly(t *testing.T) {
	hub := NewHub()
	household := uuid.New()
	me, other := uuid.New(), uuid.New()
	mine1 := hub.Subscribe(me, household)
	mine2 := hub.Subscribe(me, household)
	theirs := hub.Subscribe(other, household)
	defer theirs.Close()

	hub.DisconnectUser(me)

	for i, s := range []*Subscription{mine1, mine2} {
		select {
		case <-s.Done():
		default:
			t.Errorf("subscription %d of the disconnected user is still open", i+1)
		}
	}
	select {
	case <-theirs.Done():
		t.Error("another user's subscription was closed")
	default:
	}
	if got := subscriberCount(hub, household); got != 1 {
		t.Errorf("subscriberCount = %d, want 1", got)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `cd backend && go test ./internal/events/ -v`
Expected: FAIL to compile with `undefined: NewHub` (and `Event`, `TypeGroceryListChanged`, ...)

- [ ] **Step 3: Implement the hub**

Create `backend/internal/events/hub.go`:

```go
// Package events is the household-scoped server-sent-event channel that tells
// a household's open clients "something changed, refetch." Events are
// invalidation signals only -- they never describe a change -- so ordering
// and coalescing never affect correctness.
package events

import (
	"sync"

	"github.com/google/uuid"
)

const (
	TypeGroceryListChanged = "groceryList.changed"
	TypeGroceryListDeleted = "groceryList.deleted"
)

// Event says a plan's grocery list changed (or was deleted). Origin is the
// X-Client-Id of the request that caused it, or "" if unknown.
type Event struct {
	Type   string
	PlanID uuid.UUID
	Origin string
}

// Hub fans events out to open streams, keyed by household. It lives in memory,
// so it only works while the backend runs as a single process; see the
// "Scaling" section of the design spec.
type Hub struct {
	mu   sync.Mutex
	subs map[uuid.UUID]map[*Subscription]struct{}
}

func NewHub() *Hub {
	return &Hub{subs: map[uuid.UUID]map[*Subscription]struct{}{}}
}

// Subscription is one open stream's inbox. Events are coalesced per plan (the
// latest type wins), so a slow reader can neither stall Publish nor grow
// memory without bound: at most one pending entry per plan.
type Subscription struct {
	hub         *Hub
	userID      uuid.UUID
	householdID uuid.UUID

	notify chan struct{} // capacity 1: "there is something to Drain"
	done   chan struct{}
	once   sync.Once

	mu      sync.Mutex
	pending map[uuid.UUID]Event // by plan id
	order   []uuid.UUID         // plan ids in first-seen order
}

func (h *Hub) Subscribe(userID, householdID uuid.UUID) *Subscription {
	s := &Subscription{
		hub:         h,
		userID:      userID,
		householdID: householdID,
		notify:      make(chan struct{}, 1),
		done:        make(chan struct{}),
		pending:     map[uuid.UUID]Event{},
	}
	h.mu.Lock()
	if h.subs[householdID] == nil {
		h.subs[householdID] = map[*Subscription]struct{}{}
	}
	h.subs[householdID][s] = struct{}{}
	h.mu.Unlock()
	return s
}

// Publish never blocks and returns no error: a broken or slow stream must not
// be able to fail the request that caused the event.
func (h *Hub) Publish(householdID uuid.UUID, ev Event) {
	h.mu.Lock()
	targets := make([]*Subscription, 0, len(h.subs[householdID]))
	for s := range h.subs[householdID] {
		targets = append(targets, s)
	}
	h.mu.Unlock()

	for _, s := range targets {
		s.push(ev)
	}
}

// DisconnectUser closes every open stream belonging to userID. Called when
// their household changes so they reconnect and resolve the new one.
func (h *Hub) DisconnectUser(userID uuid.UUID) {
	h.mu.Lock()
	var targets []*Subscription
	for _, set := range h.subs {
		for s := range set {
			if s.userID == userID {
				targets = append(targets, s)
			}
		}
	}
	h.mu.Unlock()

	for _, s := range targets {
		s.Close()
	}
}

// C receives a value whenever Drain has something to return.
func (s *Subscription) C() <-chan struct{} { return s.notify }

// Done is closed once the subscription is closed or disconnected.
func (s *Subscription) Done() <-chan struct{} { return s.done }

// Drain returns and clears the pending events, in first-seen plan order.
func (s *Subscription) Drain() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]Event, 0, len(s.order))
	for _, planID := range s.order {
		out = append(out, s.pending[planID])
	}
	s.pending = map[uuid.UUID]Event{}
	s.order = s.order[:0]
	return out
}

func (s *Subscription) Close() {
	s.once.Do(func() {
		close(s.done)
		s.hub.mu.Lock()
		delete(s.hub.subs[s.householdID], s)
		if len(s.hub.subs[s.householdID]) == 0 {
			delete(s.hub.subs, s.householdID)
		}
		s.hub.mu.Unlock()
	})
}

func (s *Subscription) push(ev Event) {
	s.mu.Lock()
	if existing, ok := s.pending[ev.PlanID]; ok {
		// Two different tabs' events for the same plan collapse to an unknown
		// origin so that neither tab ignores the batch as its own echo.
		if existing.Origin != ev.Origin {
			ev.Origin = ""
		}
		s.pending[ev.PlanID] = ev
	} else {
		s.pending[ev.PlanID] = ev
		s.order = append(s.order, ev.PlanID)
	}
	s.mu.Unlock()

	select {
	case s.notify <- struct{}{}:
	default: // a wake-up is already pending
	}
}
```

- [ ] **Step 4: Run to verify pass**

Run: `cd backend && go test ./internal/events/ -v -race`
Expected: PASS for all six hub tests.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/events/hub.go backend/internal/events/hub_test.go
git commit -m "Add in-memory household event hub for live sync

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 2: Stream ticket store

**Files:**
- Create: `backend/internal/events/tickets.go`
- Test: `backend/internal/events/tickets_test.go`

**Interfaces:**
- Produces (used by Task 3): `NewTicketStore(ttl time.Duration) *TicketStore`; `(*TicketStore).Issue(userID uuid.UUID) (string, error)`; `(*TicketStore).Redeem(ticket string) (uuid.UUID, bool)` — redeeming deletes the ticket, so it works once.

- [ ] **Step 1: Write the failing tests**

Create `backend/internal/events/tickets_test.go`:

```go
package events

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestTicketStore_IssuedTicketRedeemsOnceForItsUser(t *testing.T) {
	store := NewTicketStore(30 * time.Second)
	user := uuid.New()

	ticket, err := store.Issue(user)
	if err != nil || ticket == "" {
		t.Fatalf("Issue = %q, %v", ticket, err)
	}

	got, ok := store.Redeem(ticket)
	if !ok || got != user {
		t.Fatalf("first Redeem = %v, %v; want %v, true", got, ok, user)
	}
	if _, ok := store.Redeem(ticket); ok {
		t.Error("second Redeem succeeded; tickets must be single-use")
	}
}

func TestTicketStore_UnknownTicketIsRejected(t *testing.T) {
	store := NewTicketStore(30 * time.Second)
	if _, ok := store.Redeem("not-a-real-ticket"); ok {
		t.Error("Redeem accepted an unknown ticket")
	}
}

func TestTicketStore_ExpiredTicketIsRejected(t *testing.T) {
	store := NewTicketStore(30 * time.Second)
	now := time.Now()
	store.now = func() time.Time { return now }

	ticket, _ := store.Issue(uuid.New())
	now = now.Add(31 * time.Second)

	if _, ok := store.Redeem(ticket); ok {
		t.Error("Redeem accepted a ticket past its expiry")
	}
}

func TestTicketStore_IssueSweepsExpiredTickets(t *testing.T) {
	store := NewTicketStore(30 * time.Second)
	now := time.Now()
	store.now = func() time.Time { return now }

	_, _ = store.Issue(uuid.New()) // never redeemed
	now = now.Add(time.Minute)
	_, _ = store.Issue(uuid.New())

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.tickets) != 1 {
		t.Errorf("len(tickets) = %d, want 1 (the expired, unredeemed ticket should be swept)", len(store.tickets))
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `cd backend && go test ./internal/events/ -run TestTicketStore -v`
Expected: FAIL to compile with `undefined: NewTicketStore`

- [ ] **Step 3: Implement**

Create `backend/internal/events/tickets.go`:

```go
package events

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"

	"github.com/google/uuid"
)

// EventSource cannot send an Authorization header, so a stream authenticates
// with a short-lived, single-use ticket the client obtains through the normal
// authenticated API and puts in the stream URL. The URL ends up in Caddy's
// access log; a ticket that is spent and expired within seconds is worthless
// by the time anyone reads it.
type TicketStore struct {
	mu      sync.Mutex
	ttl     time.Duration
	now     func() time.Time
	tickets map[string]ticketEntry
}

type ticketEntry struct {
	userID  uuid.UUID
	expires time.Time
}

func NewTicketStore(ttl time.Duration) *TicketStore {
	return &TicketStore{ttl: ttl, now: time.Now, tickets: map[string]ticketEntry{}}
}

func (s *TicketStore) Issue(userID uuid.UUID) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	ticket := base64.RawURLEncoding.EncodeToString(buf)

	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	// Sweep tickets that were issued but never redeemed so the map can't grow
	// without bound.
	for t, e := range s.tickets {
		if !now.Before(e.expires) {
			delete(s.tickets, t)
		}
	}
	s.tickets[ticket] = ticketEntry{userID: userID, expires: now.Add(s.ttl)}
	return ticket, nil
}

// Redeem consumes the ticket: it works once, and only before it expires.
func (s *TicketStore) Redeem(ticket string) (uuid.UUID, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.tickets[ticket]
	if !ok {
		return uuid.Nil, false
	}
	delete(s.tickets, ticket)
	if !s.now().Before(entry.expires) {
		return uuid.Nil, false
	}
	return entry.userID, true
}
```

- [ ] **Step 4: Run to verify pass**

Run: `cd backend && go test ./internal/events/ -race -v`
Expected: PASS (hub and ticket tests).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/events/tickets.go backend/internal/events/tickets_test.go
git commit -m "Add single-use ticket store for authenticating event streams

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 3: Origin middleware, stream and ticket endpoints, router wiring

**Files:**
- Create: `backend/internal/events/origin.go`, `backend/internal/events/handler.go`
- Test: `backend/internal/events/origin_test.go`, `backend/internal/events/handler_test.go`
- Modify: `backend/internal/httpapi/router.go`, `backend/internal/httpapi/cors.go`, `backend/internal/httpapi/cors_test.go`, `backend/cmd/server/main.go`

**Interfaces:**
- Consumes: `Hub`, `TicketStore` (Tasks 1–2); `auth.UserIDFromContext`, `auth.RequireAuth`, `auth.GenerateAccessToken(secret []byte, userID uuid.UUID, ttl time.Duration) (string, error)`; `household.Service.HouseholdIDForUser(ctx, userID) (uuid.UUID, error)`.
- Produces (used by Tasks 4, 5):
  - `const OriginHeader = "X-Client-Id"`
  - `func OriginMiddleware(next http.Handler) http.Handler`
  - `func ContextWithOrigin(ctx context.Context, origin string) context.Context`
  - `func OriginFromContext(ctx context.Context) string`
  - `type Config struct { HeartbeatInterval, MaxLifetime, WriteTimeout time.Duration }`, `func DefaultConfig() Config`
  - `type HouseholdResolver interface { HouseholdIDForUser(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) }`
  - `func NewHandler(hub *Hub, tickets *TicketStore, households HouseholdResolver, cfg Config) *Handler`; `(*Handler).Ticket`, `(*Handler).Stream`
  - Routes: `POST /api/v1/events/ticket` (authenticated) → `200 {"ticket": string}`; `GET /api/v1/events?ticket=…` (ticket is the credential) → `text/event-stream`.

- [ ] **Step 1: Write the failing origin tests**

Create `backend/internal/events/origin_test.go`:

```go
package events

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func originSeenBy(t *testing.T, header string, set bool) string {
	t.Helper()
	var got string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = OriginFromContext(r.Context())
	})
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	if set {
		req.Header.Set(OriginHeader, header)
	}
	OriginMiddleware(next).ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestOriginMiddleware_CopiesClientIdIntoContext(t *testing.T) {
	if got := originSeenBy(t, "tab-abc", true); got != "tab-abc" {
		t.Errorf("origin = %q, want tab-abc", got)
	}
}

func TestOriginMiddleware_MissingHeaderMeansEmptyOrigin(t *testing.T) {
	if got := originSeenBy(t, "", false); got != "" {
		t.Errorf("origin = %q, want empty", got)
	}
}

func TestOriginMiddleware_DropsOverlongValues(t *testing.T) {
	if got := originSeenBy(t, strings.Repeat("a", 65), true); got != "" {
		t.Errorf("origin = %q, want empty for a value over 64 bytes", got)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `cd backend && go test ./internal/events/ -run TestOriginMiddleware -v`
Expected: FAIL to compile with `undefined: OriginMiddleware`

- [ ] **Step 3: Implement origin.go**

Create `backend/internal/events/origin.go`:

```go
package events

import (
	"context"
	"net/http"
)

// OriginHeader identifies the browser tab that made a request, so the stream
// can tell "someone else changed the list" from the echo of your own edit.
const OriginHeader = "X-Client-Id"

const maxOriginLen = 64

type originKey struct{}

// OriginMiddleware copies the client id header into the request context. It
// deliberately passes the ResponseWriter through untouched so streaming
// handlers further down can still flush.
func OriginMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := r.Header.Get(OriginHeader); id != "" && len(id) <= maxOriginLen {
			r = r.WithContext(ContextWithOrigin(r.Context(), id))
		}
		next.ServeHTTP(w, r)
	})
}

func ContextWithOrigin(ctx context.Context, origin string) context.Context {
	return context.WithValue(ctx, originKey{}, origin)
}

func OriginFromContext(ctx context.Context) string {
	origin, _ := ctx.Value(originKey{}).(string)
	return origin
}
```

- [ ] **Step 4: Run origin tests, then write the failing handler tests**

Run: `cd backend && go test ./internal/events/ -run TestOriginMiddleware -v` — Expected: PASS.

Create `backend/internal/events/handler_test.go`:

```go
package events

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/auth"
)

type fakeResolver struct{ households map[uuid.UUID]uuid.UUID }

func (f fakeResolver) HouseholdIDForUser(_ context.Context, userID uuid.UUID) (uuid.UUID, error) {
	household, ok := f.households[userID]
	if !ok {
		return uuid.Nil, errors.New("no household")
	}
	return household, nil
}

func quietConfig() Config {
	return Config{HeartbeatInterval: time.Hour, MaxLifetime: time.Hour, WriteTimeout: 5 * time.Second}
}

type sseEvent struct{ name, data string }

func readEvent(t *testing.T, r *bufio.Reader) sseEvent {
	t.Helper()
	var ev sseEvent
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("reading stream: %v", err)
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "":
			if ev.name != "" {
				return ev
			}
		case strings.HasPrefix(line, "event: "):
			ev.name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			ev.data = strings.TrimPrefix(line, "data: ")
		}
	}
}

type streamFixture struct {
	srv         *httptest.Server
	hub         *Hub
	tickets     *TicketStore
	userID      uuid.UUID
	householdID uuid.UUID
}

func newStreamFixture(t *testing.T, cfg Config) *streamFixture {
	t.Helper()
	hub := NewHub()
	tickets := NewTicketStore(30 * time.Second)
	userID, householdID := uuid.New(), uuid.New()
	h := NewHandler(hub, tickets, fakeResolver{households: map[uuid.UUID]uuid.UUID{userID: householdID}}, cfg)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/events", h.Stream)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &streamFixture{srv: srv, hub: hub, tickets: tickets, userID: userID, householdID: householdID}
}

// connect opens a stream with a fresh ticket and returns a reader over it.
func (f *streamFixture) connect(t *testing.T) *bufio.Reader {
	t.Helper()
	ticket, err := f.tickets.Issue(f.userID)
	if err != nil {
		t.Fatalf("issuing ticket: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, f.srv.URL+"/api/v1/events?ticket="+ticket, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatalf("opening stream: %v", err)
	}
	// Registered after srv.Close, so it runs first and unblocks the handler.
	t.Cleanup(func() { cancel(); resp.Body.Close() })
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	return bufio.NewReader(resp.Body)
}

func TestStream_RejectsAnInvalidTicket(t *testing.T) {
	f := newStreamFixture(t, quietConfig())
	resp, err := http.Get(f.srv.URL + "/api/v1/events?ticket=nope")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

func TestStream_TicketIsSingleUse(t *testing.T) {
	f := newStreamFixture(t, quietConfig())
	ticket, _ := f.tickets.Issue(f.userID)

	first, err := http.Get(f.srv.URL + "/api/v1/events?ticket=" + ticket)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Body.Close()
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first use status = %d, want 200", first.StatusCode)
	}

	second, err := http.Get(f.srv.URL + "/api/v1/events?ticket=" + ticket)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Body.Close()
	if second.StatusCode != http.StatusUnauthorized {
		t.Errorf("second use status = %d, want 401", second.StatusCode)
	}
}

func TestStream_DeliversEventsPublishedToTheUsersHousehold(t *testing.T) {
	f := newStreamFixture(t, quietConfig())
	r := f.connect(t)

	if ev := readEvent(t, r); ev.name != "ping" {
		t.Fatalf("first event = %q, want an initial ping so the client sees the stream open", ev.name)
	}

	plan := uuid.New()
	f.hub.Publish(f.householdID, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "tab-9"})

	ev := readEvent(t, r)
	if ev.name != TypeGroceryListChanged {
		t.Fatalf("event name = %q, want %q", ev.name, TypeGroceryListChanged)
	}
	var data struct {
		PlanID string `json:"planId"`
		Origin string `json:"origin"`
	}
	if err := json.Unmarshal([]byte(ev.data), &data); err != nil {
		t.Fatalf("data %q is not JSON: %v", ev.data, err)
	}
	if data.PlanID != plan.String() || data.Origin != "tab-9" {
		t.Errorf("data = %+v, want planId %v and origin tab-9", data, plan)
	}
}

func TestStream_DoesNotDeliverOtherHouseholdsEvents(t *testing.T) {
	f := newStreamFixture(t, quietConfig())
	r := f.connect(t)
	readEvent(t, r) // initial ping

	f.hub.Publish(uuid.New(), Event{Type: TypeGroceryListChanged, PlanID: uuid.New()}) // someone else's household
	mine := uuid.New()
	f.hub.Publish(f.householdID, Event{Type: TypeGroceryListChanged, PlanID: mine})

	ev := readEvent(t, r)
	if !strings.Contains(ev.data, mine.String()) {
		t.Errorf("first event after the ping = %+v, want the one for this household's plan %v", ev, mine)
	}
}

func TestStream_SendsHeartbeats(t *testing.T) {
	cfg := quietConfig()
	cfg.HeartbeatInterval = 20 * time.Millisecond
	f := newStreamFixture(t, cfg)
	r := f.connect(t)

	for i := 0; i < 3; i++ { // the initial ping plus two interval pings
		if ev := readEvent(t, r); ev.name != "ping" {
			t.Fatalf("event %d = %q, want ping", i, ev.name)
		}
	}
}

func awaitEOF(t *testing.T, r *bufio.Reader) {
	t.Helper()
	for {
		if _, err := r.ReadString('\n'); err != nil {
			if !errors.Is(err, io.EOF) {
				t.Fatalf("stream ended with %v, want a clean EOF", err)
			}
			return
		}
	}
}

func TestStream_ClosesAtMaxLifetime(t *testing.T) {
	cfg := quietConfig()
	cfg.MaxLifetime = 50 * time.Millisecond
	f := newStreamFixture(t, cfg)
	r := f.connect(t)
	awaitEOF(t, r)
}

func TestStream_ClosesWhenTheUserIsDisconnected(t *testing.T) {
	f := newStreamFixture(t, quietConfig())
	r := f.connect(t)
	readEvent(t, r) // initial ping

	f.hub.DisconnectUser(f.userID)
	awaitEOF(t, r)
}

func TestTicket_IssuesATicketRedeemableForTheAuthenticatedUser(t *testing.T) {
	secret := []byte("test-secret")
	tickets := NewTicketStore(30 * time.Second)
	h := NewHandler(NewHub(), tickets, fakeResolver{}, quietConfig())
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/events/ticket", auth.RequireAuth(secret)(http.HandlerFunc(h.Ticket)))

	userID := uuid.New()
	token, err := auth.GenerateAccessToken(secret, userID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/events/ticket", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Ticket string `json:"ticket"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Ticket == "" {
		t.Fatalf("body = %q, want {\"ticket\": ...}", rec.Body.String())
	}
	if got, ok := tickets.Redeem(body.Ticket); !ok || got != userID {
		t.Errorf("Redeem = %v, %v; want %v, true", got, ok, userID)
	}
}

func TestTicket_RequiresAuthentication(t *testing.T) {
	h := NewHandler(NewHub(), NewTicketStore(30*time.Second), fakeResolver{}, quietConfig())
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/events/ticket", auth.RequireAuth([]byte("test-secret"))(http.HandlerFunc(h.Ticket)))

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/events/ticket", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}
```

- [ ] **Step 5: Run to verify failure**

Run: `cd backend && go test ./internal/events/ -v`
Expected: FAIL to compile with `undefined: Config` / `undefined: NewHandler`

- [ ] **Step 6: Implement handler.go**

Create `backend/internal/events/handler.go`:

```go
package events

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/auth"
)

// Config holds the stream's timing knobs so tests don't have to wait out the
// production values.
type Config struct {
	// HeartbeatInterval keeps the connection from looking idle to Cloudflare
	// (which drops idle connections at about 100 s) and gives the client a
	// watchdog signal.
	HeartbeatInterval time.Duration
	// MaxLifetime bounds how long a stream outlives the authorization checked
	// when it opened; the client transparently reconnects with a fresh ticket.
	MaxLifetime time.Duration
	// WriteTimeout drops a stalled client. main.go sets no server-wide
	// WriteTimeout, so without this a dead phone could hold a goroutine forever.
	WriteTimeout time.Duration
}

func DefaultConfig() Config {
	return Config{HeartbeatInterval: 25 * time.Second, MaxLifetime: 30 * time.Minute, WriteTimeout: 10 * time.Second}
}

// HouseholdResolver is satisfied by household.Service.
type HouseholdResolver interface {
	HouseholdIDForUser(ctx context.Context, userID uuid.UUID) (uuid.UUID, error)
}

type Handler struct {
	hub        *Hub
	tickets    *TicketStore
	households HouseholdResolver
	cfg        Config
}

func NewHandler(hub *Hub, tickets *TicketStore, households HouseholdResolver, cfg Config) *Handler {
	return &Handler{hub: hub, tickets: tickets, households: households, cfg: cfg}
}

// Ticket (behind RequireAuth) issues a single-use stream ticket.
func (h *Handler) Ticket(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "missing authenticated user")
		return
	}
	ticket, err := h.tickets.Issue(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ticket": ticket})
}

// Stream serves the SSE stream. The ticket in the query string is the
// credential, so this route is not behind RequireAuth.
func (h *Handler) Stream(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.tickets.Redeem(r.URL.Query().Get("ticket"))
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "ticket is invalid or expired")
		return
	}
	householdID, err := h.households.HouseholdIDForUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "something went wrong")
		return
	}

	sub := h.hub.Subscribe(userID, householdID)
	defer sub.Close()

	rc := http.NewResponseController(w)
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

	// An immediate ping flushes the headers so the browser's `open` fires now.
	if !h.write(rc, w, "ping", "{}") {
		return
	}

	heartbeat := time.NewTicker(h.cfg.HeartbeatInterval)
	defer heartbeat.Stop()
	lifetime := time.NewTimer(h.cfg.MaxLifetime)
	defer lifetime.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-sub.Done():
			return
		case <-lifetime.C:
			return
		case <-heartbeat.C:
			if !h.write(rc, w, "ping", "{}") {
				return
			}
		case <-sub.C():
			for _, ev := range sub.Drain() {
				if !h.write(rc, w, ev.Type, eventData(ev)) {
					return
				}
			}
		}
	}
}

func (h *Handler) write(rc *http.ResponseController, w http.ResponseWriter, name, data string) bool {
	// Not every ResponseWriter supports deadlines; a failure to set one is not
	// fatal, the write itself still reports real errors.
	_ = rc.SetWriteDeadline(time.Now().Add(h.cfg.WriteTimeout))
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
		return false
	}
	return rc.Flush() == nil
}

func eventData(ev Event) string {
	b, _ := json.Marshal(struct {
		PlanID string `json:"planId"`
		Origin string `json:"origin"`
	}{PlanID: ev.PlanID.String(), Origin: ev.Origin})
	return string(b)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	type errorBody struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	var body errorBody
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}
```

- [ ] **Step 7: Run to verify pass**

Run: `cd backend && go test ./internal/events/ -race -v`
Expected: PASS for every hub, ticket, origin, and handler test.

- [ ] **Step 8: Wire the router, CORS, and main.go (CORS test first)**

In `backend/internal/httpapi/cors_test.go`, in `TestWithCORS_PreflightRequestGetsAllowHeaders`, replace

```go
	if rec.Header().Get("Access-Control-Allow-Headers") == "" {
		t.Error("Access-Control-Allow-Headers is empty")
	}
```

with

```go
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "X-Client-Id") {
		// The frontend sends X-Client-Id on every request (live-sync origin
		// tagging); without it the preflight fails and every call breaks in a
		// cross-origin (dev) setup.
		t.Errorf("Access-Control-Allow-Headers = %q, want it to include X-Client-Id", got)
	}
```

Run: `cd backend && go test ./internal/httpapi/ -run TestWithCORS_Preflight -v` — Expected: FAIL (`want it to include X-Client-Id`).

In `backend/internal/httpapi/cors.go` change the allow-headers line to:

```go
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Client-Id")
```

In `backend/internal/httpapi/router.go`:
1. Add `"tablewise/backend/internal/events"` to the imports (keep them alphabetical: after `auth`).
2. Add a trailing parameter to `NewRouter`: `..., householdHandler *household.Handler, eventsHandler *events.Handler) http.Handler {`
3. Just before `return withCORS(...)`, add:

```go
	mux.Handle("POST /api/v1/events/ticket", requireAuth(http.HandlerFunc(eventsHandler.Ticket)))
	mux.HandleFunc("GET /api/v1/events", eventsHandler.Stream)
```

4. Change the return to `return withCORS(frontendOrigin)(events.OriginMiddleware(mux))`.

In `backend/cmd/server/main.go`:
1. Add `"time"` to the standard-library imports and `"tablewise/backend/internal/events"` to the internal imports.
2. Immediately before `authService := auth.NewService(...)`, add:

```go
	eventsHub := events.NewHub()
	streamTickets := events.NewTicketStore(30 * time.Second)
```

3. After `householdService := household.NewService(pool)` / `householdHandler := ...`, add:

```go
	eventsHandler := events.NewHandler(eventsHub, streamTickets, householdService, events.DefaultConfig())
```

4. Add `eventsHandler` as the last argument of the `httpapi.NewRouter(...)` call.

- [ ] **Step 9: Verify everything builds and passes**

Run: `cd backend && go build ./... && go vet ./... && go test ./internal/httpapi/ ./internal/events/ -race`
Expected: builds cleanly; PASS.

- [ ] **Step 10: Commit**

```bash
git add backend/internal/events backend/internal/httpapi backend/cmd/server/main.go
git commit -m "Add SSE stream and ticket endpoints for household live sync

GET /api/v1/events streams household-scoped invalidation events with a
25s heartbeat, a per-write deadline, and a 30 minute max lifetime;
POST /api/v1/events/ticket issues the single-use ticket it authenticates
with. X-Client-Id is copied into the request context for origin tagging.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 4: Publish from grocery mutations

**Files:**
- Modify: `backend/internal/grocery/service.go`, `items.go`, `generate.go`, `ambiguity.go`, `unit_conflict.go`, `testdb_test.go`
- Modify: `backend/cmd/server/main.go`
- Test: `backend/internal/grocery/publish_test.go`

**Interfaces:**
- Consumes: `events.Event`, `events.TypeGroceryListChanged`, `events.TypeGroceryListDeleted`, `events.OriginFromContext`, `events.ContextWithOrigin` (Tasks 1, 3); `createEmptyList` (Task 0).
- Produces: `type Notifier interface { Publish(householdID uuid.UUID, ev events.Event) }`; `(*Service).WithNotifier(n Notifier) *Service`. `NewService(pool)` is unchanged and a nil notifier is a no-op, so existing tests are untouched. After this task `main.go` builds `grocery.NewService(pool).WithNotifier(eventsHub)`.

- [ ] **Step 1: Write the failing tests**

Append to `backend/internal/grocery/testdb_test.go`:

```go
func householdOf(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT household_id FROM household_members WHERE user_id = $1`, userID).Scan(&id); err != nil {
		t.Fatalf("looking up household: %v", err)
	}
	return id
}
```

Create `backend/internal/grocery/publish_test.go`:

```go
package grocery

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tablewise/backend/internal/events"
)

type recordedEvent struct {
	householdID uuid.UUID
	event       events.Event
}

type recordingNotifier struct {
	mu  sync.Mutex
	got []recordedEvent
}

func (r *recordingNotifier) Publish(householdID uuid.UUID, ev events.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, recordedEvent{householdID, ev})
}

func (r *recordingNotifier) all() []recordedEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recordedEvent(nil), r.got...)
}

func (r *recordingNotifier) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = nil
}

func newNotifyingService(pool *pgxpool.Pool) (*Service, *recordingNotifier) {
	n := &recordingNotifier{}
	return NewService(pool).WithNotifier(n), n
}

func assertOneEvent(t *testing.T, n *recordingNotifier, wantType string, planID, householdID uuid.UUID, origin string) {
	t.Helper()
	got := n.all()
	if len(got) != 1 {
		t.Fatalf("published %d events (%+v), want exactly 1", len(got), got)
	}
	if got[0].householdID != householdID {
		t.Errorf("household = %v, want %v", got[0].householdID, householdID)
	}
	want := events.Event{Type: wantType, PlanID: planID, Origin: origin}
	if got[0].event != want {
		t.Errorf("event = %+v, want %+v", got[0].event, want)
	}
}

func TestPublish_AddManualItemPublishesChangedWithOrigin(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	listID := createEmptyList(t, pool, planID)

	ctx := events.ContextWithOrigin(context.Background(), "tab-1")
	if _, err := svc.AddManualItem(ctx, userID, listID, "milk", 1, ""); err != nil {
		t.Fatalf("AddManualItem: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, householdOf(t, pool, userID), "tab-1")
}

func TestPublish_SetItemCheckedAndRemoveItemPublishChanged(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	listID := createEmptyList(t, pool, planID)
	item, err := svc.AddManualItem(context.Background(), userID, listID, "milk", 1, "")
	if err != nil {
		t.Fatalf("setup AddManualItem: %v", err)
	}
	household := householdOf(t, pool, userID)
	ctx := events.ContextWithOrigin(context.Background(), "tab-2")

	n.reset()
	if _, err := svc.SetItemChecked(ctx, userID, item.ID, true); err != nil {
		t.Fatalf("SetItemChecked: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, household, "tab-2")

	n.reset()
	if err := svc.RemoveItem(ctx, userID, item.ID); err != nil {
		t.Fatalf("RemoveItem: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, household, "tab-2")
}

func TestPublish_ApprovePublishesChanged(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	listID := createEmptyList(t, pool, planID)

	if _, err := svc.Approve(context.Background(), userID, listID); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, householdOf(t, pool, userID), "")
}

func TestPublish_DeleteListPublishesDeletedWithThePlanIdItResolvedBeforeDeleting(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	listID := createEmptyList(t, pool, planID)

	if err := svc.DeleteList(context.Background(), userID, listID); err != nil {
		t.Fatalf("DeleteList: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListDeleted, planID, householdOf(t, pool, userID), "")
}

func TestPublish_GeneratePublishesChanged(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	flour := createTestIngredient(t, pool, "flour "+uuid.New().String())
	recipe := createTestRecipeWithIngredient(t, pool, userID, flour, cupID, 2)
	addPlanSlot(t, pool, planID, recipe, 0, "breakfast", 1)

	ctx := events.ContextWithOrigin(context.Background(), "tab-3")
	if _, err := svc.Generate(ctx, userID, planID); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, householdOf(t, pool, userID), "tab-3")
}

func TestPublish_ResolveAmbiguityPublishesChanged(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	nameA, nameB := similarNamePair()
	ingA := createTestIngredient(t, pool, nameA)
	ingB := createTestIngredient(t, pool, nameB)
	recipeA := createTestRecipeWithIngredient(t, pool, userID, ingA, cupID, 2)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, ingB, cupID, 1)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("setup Generate: %v", err)
	}
	pairs, err := svc.ListAmbiguities(context.Background(), userID, list.ID)
	if err != nil || len(pairs) != 1 {
		t.Fatalf("setup ListAmbiguities = %+v, %v", pairs, err)
	}

	n.reset()
	keep := pairs[0].IngredientA
	if err := svc.ResolveAmbiguity(context.Background(), userID, list.ID, pairs[0].ID, "merge", &keep.ID); err != nil {
		t.Fatalf("ResolveAmbiguity: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, householdOf(t, pool, userID), "")
}

func TestPublish_ResolveUnitConflictPublishesChanged(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	cupID := ensureUnit(t, pool, "cup", "c", "volume", 236.588)
	gramID := ensureUnit(t, pool, "gram", "g", "weight", 1)
	milk := createTestIngredient(t, pool, "milk "+uuid.New().String())
	recipeA := createTestRecipeWithIngredient(t, pool, userID, milk, cupID, 1)
	recipeB := createTestRecipeWithIngredient(t, pool, userID, milk, gramID, 50)
	addPlanSlot(t, pool, planID, recipeA, 0, "breakfast", 1)
	addPlanSlot(t, pool, planID, recipeB, 1, "lunch", 1)

	list, err := svc.Generate(context.Background(), userID, planID)
	if err != nil {
		t.Fatalf("setup Generate: %v", err)
	}

	n.reset()
	if err := svc.ResolveUnitConflict(context.Background(), userID, list.ID, milk, "cup", 240, "cup"); err != nil {
		t.Fatalf("ResolveUnitConflict: %v", err)
	}
	assertOneEvent(t, n, events.TypeGroceryListChanged, planID, householdOf(t, pool, userID), "")
}

func TestPublish_RejectedMutationPublishesNothing(t *testing.T) {
	pool := testPool(t)
	svc, n := newNotifyingService(pool)
	owner := createTestUser(t, pool)
	outsider := createTestUser(t, pool)
	planID := createTestWeek(t, pool, owner)
	listID := createEmptyList(t, pool, planID)

	if _, err := svc.AddManualItem(context.Background(), outsider, listID, "milk", 1, ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("AddManualItem by outsider = %v, want ErrForbidden", err)
	}
	if got := n.all(); len(got) != 0 {
		t.Errorf("published %+v for a rejected mutation, want nothing", got)
	}
}

func TestPublish_NilNotifierIsANoOp(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool) // no notifier, like every pre-existing test
	userID := createTestUser(t, pool)
	planID := createTestWeek(t, pool, userID)
	listID := createEmptyList(t, pool, planID)

	if _, err := svc.AddManualItem(context.Background(), userID, listID, "milk", 1, ""); err != nil {
		t.Errorf("AddManualItem with no notifier: %v", err)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `cd backend && go test ./internal/grocery/ -run TestPublish -v 2>&1 | head`
Expected: FAIL to compile with `svc.WithNotifier undefined` (and `events` unused/undefined helpers)

- [ ] **Step 3: Add the notifier to the service**

In `backend/internal/grocery/service.go`:

1. Add `"log"` to the standard-library imports and `"tablewise/backend/internal/events"` to the internal ones.
2. Replace the `Service` struct with:

```go
type Service struct {
	pool     *pgxpool.Pool
	notifier Notifier
}

// Notifier receives a household-scoped event after a grocery mutation has
// committed. It is optional: a nil notifier makes every publish a no-op.
type Notifier interface {
	Publish(householdID uuid.UUID, ev events.Event)
}

// WithNotifier attaches a Notifier and returns the service for chaining.
func (s *Service) WithNotifier(n Notifier) *Service {
	s.notifier = n
	return s
}

// listTarget resolves a list to the plan and household an event about it
// should be addressed to.
func listTarget(ctx context.Context, q queryer, listID uuid.UUID) (planID, householdID uuid.UUID, err error) {
	err = q.QueryRow(ctx,
		`SELECT wp.id, wp.household_id FROM grocery_lists gl
		 JOIN weekly_plans wp ON wp.id = gl.weekly_plan_id
		 WHERE gl.id = $1`,
		listID,
	).Scan(&planID, &householdID)
	return planID, householdID, err
}

// notify publishes best-effort: the mutation has already committed, so a
// failure here (or a caller that already gave up) must never fail the request.
// The context is detached from cancellation but keeps its values, so the
// origin tag survives.
func (s *Service) notify(ctx context.Context, eventType string, planID, householdID uuid.UUID) {
	if s.notifier == nil {
		return
	}
	s.notifier.Publish(householdID, events.Event{
		Type:   eventType,
		PlanID: planID,
		Origin: events.OriginFromContext(ctx),
	})
}

func (s *Service) notifyListChanged(ctx context.Context, listID uuid.UUID) {
	if s.notifier == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	planID, householdID, err := listTarget(ctx, s.pool, listID)
	if err != nil {
		log.Printf("grocery: resolving list %v for a live-sync event: %v", listID, err)
		return
	}
	s.notify(ctx, events.TypeGroceryListChanged, planID, householdID)
}
```

3. Replace `DeleteList`'s body (keeping its doc comment) with:

```go
func (s *Service) DeleteList(ctx context.Context, userID, listID uuid.UUID) error {
	if err := checkListOwnership(ctx, s.pool, userID, listID); err != nil {
		return err
	}
	// Resolve where the event goes before the row it is resolved from is gone.
	var planID, householdID uuid.UUID
	var targetErr error
	if s.notifier != nil {
		planID, householdID, targetErr = listTarget(ctx, s.pool, listID)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM grocery_lists WHERE id = $1`, listID); err != nil {
		return err
	}
	if s.notifier != nil {
		if targetErr != nil {
			log.Printf("grocery: resolving list %v for a live-sync event: %v", listID, targetErr)
		} else {
			s.notify(context.WithoutCancel(ctx), events.TypeGroceryListDeleted, planID, householdID)
		}
	}
	return nil
}
```

- [ ] **Step 4: Add publish points to the other mutations**

`backend/internal/grocery/items.go`

`SetItemChecked` — replace

```go
	if _, err := checkItemOwnership(ctx, s.pool, userID, itemID); err != nil {
		return Item{}, err
	}
```

with

```go
	listID, err := checkItemOwnership(ctx, s.pool, userID, itemID)
	if err != nil {
		return Item{}, err
	}
```

and replace the line `return s.getItem(ctx, itemID)` at the end of `SetItemChecked` (right after the `UPDATE ... is_checked` block) with

```go
	s.notifyListChanged(ctx, listID)
	return s.getItem(ctx, itemID)
```

`AddManualItem` — its last lines are:

```go
	).Scan(&itemID)
	if err != nil {
		return Item{}, err
	}

	return s.getItem(ctx, itemID)
```

change to

```go
	).Scan(&itemID)
	if err != nil {
		return Item{}, err
	}

	s.notifyListChanged(ctx, listID)
	return s.getItem(ctx, itemID)
```

`RemoveItem` — replace its body with:

```go
func (s *Service) RemoveItem(ctx context.Context, userID, itemID uuid.UUID) error {
	listID, err := checkItemOwnership(ctx, s.pool, userID, itemID)
	if err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM grocery_list_items WHERE id = $1`, itemID); err != nil {
		return err
	}
	s.notifyListChanged(ctx, listID)
	return nil
}
```

`backend/internal/grocery/generate.go` — after the commit block

```go
	if err := tx.Commit(ctx); err != nil {
		return List{}, err
	}

	return s.loadList(ctx, listID)
```

insert the publish:

```go
	if err := tx.Commit(ctx); err != nil {
		return List{}, err
	}

	s.notifyListChanged(ctx, listID)
	return s.loadList(ctx, listID)
```

`backend/internal/grocery/ambiguity.go`

`ResolveAmbiguity` — replace the final `return tx.Commit(ctx)` with:

```go
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.notifyListChanged(ctx, listID)
	return nil
```

`Approve` — replace the tail

```go
	); err != nil {
		return List{}, err
	}

	return s.loadList(ctx, listID)
```

(the one right after the `UPDATE grocery_lists SET status = 'approved'` statement) with

```go
	); err != nil {
		return List{}, err
	}

	s.notifyListChanged(ctx, listID)
	return s.loadList(ctx, listID)
```

`backend/internal/grocery/unit_conflict.go` — `ResolveUnitConflict`'s final `return tx.Commit(ctx)` becomes:

```go
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.notifyListChanged(ctx, listID)
	return nil
```

- [ ] **Step 5: Attach the hub in main.go**

In `backend/cmd/server/main.go` change

```go
	groceryService := grocery.NewService(pool)
```

to

```go
	groceryService := grocery.NewService(pool).WithNotifier(eventsHub)
```

- [ ] **Step 6: Run the whole grocery package**

Run: `cd backend && go build ./... && go test ./internal/grocery/ -race 2>&1 | tail -20`
Expected: PASS — the new `TestPublish_*` tests and every pre-existing grocery test (which use a nil notifier).

- [ ] **Step 7: Commit**

```bash
git add backend/internal/grocery backend/cmd/server/main.go
git commit -m "Publish live-sync events from grocery-list mutations

Each mutation publishes groceryList.changed (or .deleted for DeleteList)
after it commits, tagged with the request's X-Client-Id. The notifier is
optional and best-effort so it can never fail the mutation.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 5: Disconnect a user's streams when their household changes

**Files:**
- Modify: `backend/internal/household/service.go`, `backend/cmd/server/main.go`
- Test: `backend/internal/household/disconnect_test.go`

**Interfaces:**
- Consumes: `(*events.Hub).DisconnectUser(userID uuid.UUID)` (Task 1).
- Produces: `type SessionDisconnector interface { DisconnectUser(userID uuid.UUID) }`; `(*Service).WithDisconnector(d SessionDisconnector) *Service`.

- [ ] **Step 1: Write the failing tests**

Create `backend/internal/household/disconnect_test.go`:

```go
package household

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
)

type recordingDisconnector struct {
	mu    sync.Mutex
	users []uuid.UUID
}

func (r *recordingDisconnector) DisconnectUser(userID uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users = append(r.users, userID)
}

func (r *recordingDisconnector) disconnected() []uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]uuid.UUID(nil), r.users...)
}

func TestAccept_DisconnectsTheAcceptingUsersStreams(t *testing.T) {
	pool := testPool(t)
	d := &recordingDisconnector{}
	svc := NewService(pool).WithDisconnector(d)
	inviter, _ := createTestUser(t, pool)
	invited, invitedEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), inviter, invitedEmail)
	if err != nil {
		t.Fatalf("Invite: %v", err)
	}
	if _, err := svc.Accept(context.Background(), invited, invite.ID); err != nil {
		t.Fatalf("Accept: %v", err)
	}

	got := d.disconnected()
	if len(got) != 1 || got[0] != invited {
		t.Errorf("disconnected = %v, want only the accepting user %v", got, invited)
	}
}

func TestAccept_ByTheWrongUserDisconnectsNobody(t *testing.T) {
	pool := testPool(t)
	d := &recordingDisconnector{}
	svc := NewService(pool).WithDisconnector(d)
	inviter, _ := createTestUser(t, pool)
	_, invitedEmail := createTestUser(t, pool)

	invite, err := svc.Invite(context.Background(), inviter, invitedEmail)
	if err != nil {
		t.Fatalf("Invite: %v", err)
	}
	if _, err := svc.Accept(context.Background(), inviter, invite.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Accept by the inviter = %v, want ErrForbidden", err)
	}
	if got := d.disconnected(); len(got) != 0 {
		t.Errorf("disconnected = %v, want nobody", got)
	}
}

func TestLeave_DisconnectsTheLeavingUsersStreams(t *testing.T) {
	pool := testPool(t)
	d := &recordingDisconnector{}
	svc := NewService(pool).WithDisconnector(d)
	user, _ := createTestUser(t, pool)

	if err := svc.Leave(context.Background(), user); err != nil {
		t.Fatalf("Leave: %v", err)
	}
	if got := d.disconnected(); len(got) != 1 || got[0] != user {
		t.Errorf("disconnected = %v, want only %v", got, user)
	}
}

func TestService_WithoutADisconnectorStillWorks(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	user, _ := createTestUser(t, pool)

	if err := svc.Leave(context.Background(), user); err != nil {
		t.Errorf("Leave with no disconnector: %v", err)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `cd backend && go test ./internal/household/ -run 'Disconnect|WithoutADisconnector' -v 2>&1 | head`
Expected: FAIL to compile with `svc.WithDisconnector undefined`

- [ ] **Step 3: Implement**

In `backend/internal/household/service.go` replace

```go
type Service struct {
	pool *pgxpool.Pool
}
```

with

```go
type Service struct {
	pool         *pgxpool.Pool
	disconnector SessionDisconnector
}

// SessionDisconnector closes a user's open live-sync streams. It is called
// when their household changes so they reconnect and resolve the new one;
// without it they would keep receiving events for the household they left.
type SessionDisconnector interface {
	DisconnectUser(userID uuid.UUID)
}

// WithDisconnector attaches a SessionDisconnector and returns the service for
// chaining. It is optional: nil makes disconnecting a no-op.
func (s *Service) WithDisconnector(d SessionDisconnector) *Service {
	s.disconnector = d
	return s
}

func (s *Service) disconnect(userID uuid.UUID) {
	if s.disconnector != nil {
		s.disconnector.DisconnectUser(userID)
	}
}
```

In `Accept`, replace

```go
	if err := tx.Commit(ctx); err != nil {
		return Invite{}, err
	}

	invite.Status = "accepted"
	return invite, nil
```

with

```go
	if err := tx.Commit(ctx); err != nil {
		return Invite{}, err
	}
	s.disconnect(userID)

	invite.Status = "accepted"
	return invite, nil
```

In `Leave`, replace the last line `return tx.Commit(ctx)` with

```go
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.disconnect(userID)
	return nil
```

In `backend/cmd/server/main.go` change

```go
	householdService := household.NewService(pool)
```

to

```go
	householdService := household.NewService(pool).WithDisconnector(eventsHub)
```

- [ ] **Step 4: Run to verify pass**

Run: `cd backend && go build ./... && go test ./internal/household/ -race 2>&1 | tail -15`
Expected: PASS, including every pre-existing household test.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/household backend/cmd/server/main.go
git commit -m "Disconnect live-sync streams when a user's household changes

Accept and Leave close the user's open streams after commit so they
reconnect against their new household instead of hearing about the old one.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 6: Frontend client id, ticket call, and request header

**Files:**
- Modify: `frontend/src/lib/api.ts`
- Test: `frontend/src/lib/api.events.test.ts`

**Interfaces:**
- Produces (used by Tasks 7, 11):
  - `export const clientId: string`
  - `export function getEventsTicket(): Promise<{ ticket: string }>`
  - `export function eventsUrl(ticket: string): string`
  - Every `request()` now sends `X-Client-Id: <clientId>`.

- [ ] **Step 1: Write the failing tests**

Create `frontend/src/lib/api.events.test.ts`:

```ts
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clientId, eventsUrl, getEventsTicket, setAccessToken } from './api'

describe('live-sync api helpers', () => {
  let fetchMock: ReturnType<typeof vi.fn>

  beforeEach(() => {
    fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: () => Promise.resolve({ ticket: 'abc' }),
    } as Response)
    vi.stubGlobal('fetch', fetchMock)
    setAccessToken('tok')
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    setAccessToken(null)
  })

  it('has a non-empty client id that is stable for the page', () => {
    expect(clientId).toBeTruthy()
    expect(clientId.length).toBeLessThanOrEqual(64)
  })

  it('getEventsTicket POSTs to /events/ticket and returns the ticket', async () => {
    await expect(getEventsTicket()).resolves.toEqual({ ticket: 'abc' })

    const [url, init] = fetchMock.mock.calls[0]
    expect(String(url)).toMatch(/\/events\/ticket$/)
    expect(init.method).toBe('POST')
  })

  it('sends the client id on every request so the server can tag events with their origin', async () => {
    await getEventsTicket()

    const init = fetchMock.mock.calls[0][1]
    expect((init.headers as Headers).get('X-Client-Id')).toBe(clientId)
  })

  it('eventsUrl points at the stream and URL-encodes the ticket', () => {
    expect(eventsUrl('a b')).toMatch(/\/events\?ticket=a%20b$/)
  })
})
```

- [ ] **Step 2: Run to verify failure**

Run: `cd frontend && npx vitest run src/lib/api.events.test.ts`
Expected: FAIL (`clientId`/`getEventsTicket`/`eventsUrl` are not exported).

- [ ] **Step 3: Implement**

In `frontend/src/lib/api.ts`, immediately after the `getAccessToken` function, add:

```ts
function newClientId(): string {
  // crypto.randomUUID needs a secure context (https or localhost); fall back so
  // plain-http LAN development doesn't break every request.
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`
}

// Identifies this browser tab to the server so the live-sync stream can tell
// "someone else changed the list" apart from the echo of our own edit.
export const clientId: string = newClientId()
```

In `request()`, immediately after the `Authorization` line, add:

```ts
  headers.set('X-Client-Id', clientId)
```

At the end of the grocery section (after `removeGroceryItem`), add:

```ts
// Live sync: EventSource can't send an Authorization header, so the stream is
// opened with a short-lived single-use ticket obtained through the normal API.
export function getEventsTicket() {
  return request<{ ticket: string }>('/events/ticket', { method: 'POST' })
}

export function eventsUrl(ticket: string) {
  return `${API_BASE}/events?ticket=${encodeURIComponent(ticket)}`
}
```

- [ ] **Step 4: Run to verify pass, and the existing api tests still pass**

Run: `cd frontend && npx vitest run src/lib/api.events.test.ts src/lib/api.test.ts && npx oxlint`
Expected: PASS; no lint errors.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/api.ts frontend/src/lib/api.events.test.ts
git commit -m "Add client id, X-Client-Id header, and event ticket helpers to the api client

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 7: `useHouseholdEvents` — the stream connection hook

**Files:**
- Create: `frontend/src/lib/useHouseholdEvents.ts`
- Test: `frontend/src/lib/useHouseholdEvents.test.ts`

**Interfaces:**
- Consumes: `api.getEventsTicket`, `api.eventsUrl`, `api.clientId`, `api.ApiError` (Task 6).
- Produces (used by Task 12):
  - `interface HouseholdEventHandlers { onGroceryListChanged(planId: string): void; onGroceryListDeleted(planId: string): void; onCatchUp(): void }`
  - `function useHouseholdEvents(enabled: boolean, handlers: HouseholdEventHandlers): void`
  - `function backoffDelay(attempt: number, random?: () => number): number`
  - `onCatchUp` fires when a stream opens or reopens and when the page becomes visible. Events whose `origin` equals `api.clientId` are dropped.

- [ ] **Step 1: Write the failing tests**

Create `frontend/src/lib/useHouseholdEvents.test.ts`:

```ts
import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as api from './api'
import { backoffDelay, useHouseholdEvents, type HouseholdEventHandlers } from './useHouseholdEvents'

vi.mock('./api', async () => {
  const actual = await vi.importActual<typeof api>('./api')
  return {
    ...actual,
    getEventsTicket: vi.fn(),
    eventsUrl: vi.fn((ticket: string) => `/events?ticket=${ticket}`),
  }
})

const mockedTicket = vi.mocked(api.getEventsTicket)

class FakeEventSource {
  static instances: FakeEventSource[] = []
  url: string
  onopen: (() => void) | null = null
  onerror: (() => void) | null = null
  closed = false
  private listeners = new Map<string, Array<(e: MessageEvent) => void>>()

  constructor(url: string) {
    this.url = url
    FakeEventSource.instances.push(this)
  }
  addEventListener(type: string, fn: (e: MessageEvent) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn])
  }
  close() {
    this.closed = true
  }
  emit(type: string, data: unknown = {}) {
    const event = { data: JSON.stringify(data) } as MessageEvent
    this.listeners.get(type)?.forEach((fn) => fn(event))
  }
}

function makeHandlers(): HouseholdEventHandlers {
  return { onGroceryListChanged: vi.fn(), onGroceryListDeleted: vi.fn(), onCatchUp: vi.fn() }
}

// Lets the ticket promise resolve and the EventSource get constructed.
async function flush() {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0)
  })
}

async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms)
  })
}

const current = () => FakeEventSource.instances[FakeEventSource.instances.length - 1]

describe('useHouseholdEvents', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    FakeEventSource.instances = []
    vi.stubGlobal('EventSource', FakeEventSource)
    vi.spyOn(Math, 'random').mockReturnValue(0) // no jitter: delay is half the ceiling
    mockedTicket.mockReset()
    mockedTicket.mockResolvedValue({ ticket: 't1' })
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('fetches a ticket and opens the stream with it', async () => {
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()

    expect(mockedTicket).toHaveBeenCalledTimes(1)
    expect(FakeEventSource.instances).toHaveLength(1)
    expect(current().url).toBe('/events?ticket=t1')
  })

  it('does nothing while disabled, and closes the stream when unmounted', async () => {
    const { rerender, unmount } = renderHook(({ on }) => useHouseholdEvents(on, makeHandlers()), {
      initialProps: { on: false },
    })
    await flush()
    expect(mockedTicket).not.toHaveBeenCalled()

    rerender({ on: true })
    await flush()
    const es = current()
    unmount()
    expect(es.closed).toBe(true)
  })

  it('does nothing where EventSource does not exist', async () => {
    vi.stubGlobal('EventSource', undefined)
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    expect(mockedTicket).not.toHaveBeenCalled()
  })

  it('runs catch-up each time the stream opens', async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    act(() => current().onopen?.())
    expect(handlers.onCatchUp).toHaveBeenCalledTimes(1)
  })

  it('dispatches changed and deleted events from other tabs', async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    act(() => current().emit('groceryList.changed', { planId: 'p1', origin: 'someone-else' }))
    act(() => current().emit('groceryList.deleted', { planId: 'p2', origin: '' }))

    expect(handlers.onGroceryListChanged).toHaveBeenCalledWith('p1')
    expect(handlers.onGroceryListDeleted).toHaveBeenCalledWith('p2')
  })

  it("ignores this tab's own echo", async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    act(() => current().emit('groceryList.changed', { planId: 'p1', origin: api.clientId }))

    expect(handlers.onGroceryListChanged).not.toHaveBeenCalled()
  })

  it('ignores malformed events', async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    act(() => current().emit('groceryList.changed', { nothing: true }))

    expect(handlers.onGroceryListChanged).not.toHaveBeenCalled()
  })

  it('reconnects with a fresh ticket after an error', async () => {
    mockedTicket.mockResolvedValueOnce({ ticket: 't1' }).mockResolvedValueOnce({ ticket: 't2' })
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    const first = current()

    act(() => first.onerror?.())
    expect(first.closed).toBe(true)

    await advance(500) // attempt 0, no jitter
    expect(FakeEventSource.instances).toHaveLength(2)
    expect(current().url).toBe('/events?ticket=t2')
  })

  it('reconnects when nothing, not even a ping, arrives for 60 seconds', async () => {
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    act(() => current().onopen?.())

    await advance(60_000)
    expect(FakeEventSource.instances[0].closed).toBe(true)

    await advance(500)
    expect(FakeEventSource.instances).toHaveLength(2)
  })

  it('a ping resets the watchdog', async () => {
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    act(() => current().onopen?.())

    await advance(50_000)
    act(() => current().emit('ping'))
    await advance(50_000) // 100 s in, but only 50 s since the ping

    expect(FakeEventSource.instances).toHaveLength(1)
    expect(FakeEventSource.instances[0].closed).toBe(false)
  })

  it('retries a failed ticket request with backoff', async () => {
    mockedTicket.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ ticket: 't2' })
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    expect(FakeEventSource.instances).toHaveLength(0)

    await advance(500)
    expect(current().url).toBe('/events?ticket=t2')
  })

  it('stops for the session when the backend has no live sync (404)', async () => {
    mockedTicket.mockRejectedValue(new api.ApiError(404, 'not_found', 'nope'))
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    await advance(5 * 60_000)

    expect(mockedTicket).toHaveBeenCalledTimes(1)
    expect(FakeEventSource.instances).toHaveLength(0)
  })

  it('runs catch-up when the page becomes visible', async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })

    expect(handlers.onCatchUp).toHaveBeenCalledTimes(1)
  })
})

describe('backoffDelay', () => {
  it('doubles from 1s toward a 30s cap, with jitter between half and full', () => {
    expect(backoffDelay(0, () => 0)).toBe(500)
    expect(backoffDelay(0, () => 1)).toBe(1_000)
    expect(backoffDelay(2, () => 1)).toBe(4_000)
    expect(backoffDelay(20, () => 1)).toBe(30_000)
    expect(backoffDelay(20, () => 0)).toBe(15_000)
  })
})
```

- [ ] **Step 2: Run to verify failure**

Run: `cd frontend && npx vitest run src/lib/useHouseholdEvents.test.ts`
Expected: FAIL (module `./useHouseholdEvents` does not exist).

- [ ] **Step 3: Implement the hook**

Create `frontend/src/lib/useHouseholdEvents.ts`:

```ts
import { useEffect, useRef } from 'react'
import * as api from './api'

export interface HouseholdEventHandlers {
  onGroceryListChanged: (planId: string) => void
  onGroceryListDeleted: (planId: string) => void
  /** The stream (re)opened or the page became visible: anything may have been missed. */
  onCatchUp: () => void
}

const WATCHDOG_MS = 60_000
const BACKOFF_BASE_MS = 1_000
const BACKOFF_MAX_MS = 30_000

/** Exponential backoff from 1 s to a 30 s cap, with jitter between half and full. */
export function backoffDelay(attempt: number, random: () => number = Math.random): number {
  const ceiling = Math.min(BACKOFF_MAX_MS, BACKOFF_BASE_MS * 2 ** attempt)
  return ceiling / 2 + random() * (ceiling / 2)
}

// Owns the household event stream: ticket fetch, EventSource, reconnect,
// watchdog, and dispatch. It knows nothing about the grocery list itself.
//
// The browser's built-in EventSource reconnect can't be used: it retries the
// same URL, whose single-use ticket is already spent, gets a 401, and gives up.
// So every error closes the stream and reopens with a fresh ticket.
export function useHouseholdEvents(enabled: boolean, handlers: HouseholdEventHandlers) {
  const handlersRef = useRef(handlers)
  useEffect(() => {
    handlersRef.current = handlers
  })

  useEffect(() => {
    // jsdom and very old browsers have no EventSource; live sync is an
    // enhancement, so just don't run.
    if (!enabled || typeof EventSource === 'undefined') return

    let stopped = false
    let source: EventSource | null = null
    let attempt = 0
    let retryTimer: ReturnType<typeof setTimeout> | undefined
    let watchdogTimer: ReturnType<typeof setTimeout> | undefined

    function armWatchdog() {
      clearTimeout(watchdogTimer)
      watchdogTimer = setTimeout(reconnect, WATCHDOG_MS)
    }

    function reconnect() {
      if (stopped) return
      source?.close()
      source = null
      clearTimeout(watchdogTimer)
      clearTimeout(retryTimer)
      retryTimer = setTimeout(connect, backoffDelay(attempt))
      attempt += 1
    }

    function dispatch(e: MessageEvent, kind: 'changed' | 'deleted') {
      armWatchdog()
      let payload: { planId?: string; origin?: string }
      try {
        payload = JSON.parse(e.data)
      } catch {
        return
      }
      if (!payload.planId) return
      // Our own edit echoed back: our mutation already refetches.
      if (payload.origin && payload.origin === api.clientId) return
      if (kind === 'changed') handlersRef.current.onGroceryListChanged(payload.planId)
      else handlersRef.current.onGroceryListDeleted(payload.planId)
    }

    async function connect() {
      if (stopped) return

      let ticket: string
      try {
        ticket = (await api.getEventsTicket()).ticket
      } catch (err) {
        if (err instanceof api.ApiError && err.status === 404) {
          stopped = true // a backend without live sync; don't keep asking
          return
        }
        reconnect()
        return
      }
      if (stopped) return

      const es = new EventSource(api.eventsUrl(ticket))
      source = es
      es.onopen = () => {
        attempt = 0
        armWatchdog()
        handlersRef.current.onCatchUp()
      }
      es.onerror = () => {
        if (source === es) reconnect()
      }
      es.addEventListener('ping', armWatchdog)
      es.addEventListener('groceryList.changed', (e) => dispatch(e as MessageEvent, 'changed'))
      es.addEventListener('groceryList.deleted', (e) => dispatch(e as MessageEvent, 'deleted'))
    }

    // An independent second catch-up trigger: if the OS never fires a focus
    // event on resume, the stream reopening still catches the screen up.
    function onVisibility() {
      if (document.visibilityState === 'visible') handlersRef.current.onCatchUp()
    }
    document.addEventListener('visibilitychange', onVisibility)

    void connect()

    return () => {
      stopped = true
      source?.close()
      clearTimeout(retryTimer)
      clearTimeout(watchdogTimer)
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [enabled])
}
```

- [ ] **Step 4: Run to verify pass**

Run: `cd frontend && npx vitest run src/lib/useHouseholdEvents.test.ts && npx oxlint`
Expected: PASS (13 tests); no lint errors.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/useHouseholdEvents.ts frontend/src/lib/useHouseholdEvents.test.ts
git commit -m "Add useHouseholdEvents hook that owns the live-sync stream

Fetches a single-use ticket, opens the EventSource, reconnects with a fresh
ticket and jittered backoff on any error, watchdogs half-dead connections,
ignores this tab's own echoes, and signals catch-up on open and on the page
becoming visible.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 8: `diffGroceryList` and toast wording

**Files:**
- Create: `frontend/src/lib/diffGroceryList.ts`
- Test: `frontend/src/lib/diffGroceryList.test.ts`

**Interfaces:**
- Consumes: `GroceryList`, `GroceryListItem` types from `./api` (fields used: `items[].id, ingredientName, quantity, unit, isChecked`).
- Produces (used by Tasks 9, 11):
  - `interface GroceryListDiff { added: GroceryListItem[]; removed: GroceryListItem[]; changed: GroceryListItem[] }` — `changed` holds the **new** version of items whose checked state, quantity, or unit changed.
  - `diffGroceryList(prev: GroceryList, next: GroceryList): GroceryListDiff`
  - `describeDiff(diff: GroceryListDiff): string | null` — toast text for adds/removes only; check-offs and quantity changes produce `null`.

- [ ] **Step 1: Write the failing tests**

Create `frontend/src/lib/diffGroceryList.test.ts`:

```ts
import { describe, expect, it } from 'vitest'
import type { GroceryList, GroceryListItem } from './api'
import { describeDiff, diffGroceryList } from './diffGroceryList'

function item(id: string, name: string, overrides: Partial<GroceryListItem> = {}): GroceryListItem {
  return {
    id,
    ingredientName: name,
    quantity: 1,
    unit: 'cup',
    isChecked: false,
    isManual: false,
    quantityUpdatedSinceChecked: false,
    ...overrides,
  }
}

function list(...items: GroceryListItem[]): GroceryList {
  return { id: 'l1', generatedAt: '2026-09-06T12:00:00Z', status: 'unresolved', approvedAt: null, items }
}

describe('diffGroceryList', () => {
  it('finds nothing when the lists are the same', () => {
    const l = list(item('1', 'flour'))
    expect(diffGroceryList(l, l)).toEqual({ added: [], removed: [], changed: [] })
  })

  it('reports added and removed items', () => {
    const diff = diffGroceryList(list(item('1', 'flour')), list(item('2', 'milk')))
    expect(diff.added.map((i) => i.id)).toEqual(['2'])
    expect(diff.removed.map((i) => i.id)).toEqual(['1'])
    expect(diff.changed).toEqual([])
  })

  it('reports a checked-state change, returning the new version of the item', () => {
    const diff = diffGroceryList(list(item('1', 'flour')), list(item('1', 'flour', { isChecked: true })))
    expect(diff.changed).toHaveLength(1)
    expect(diff.changed[0].isChecked).toBe(true)
  })

  it('reports a quantity or unit change', () => {
    expect(diffGroceryList(list(item('1', 'flour')), list(item('1', 'flour', { quantity: 3 }))).changed).toHaveLength(1)
    expect(diffGroceryList(list(item('1', 'flour')), list(item('1', 'flour', { unit: 'gram' }))).changed).toHaveLength(1)
  })

  it('does not report a change for fields it does not track', () => {
    const diff = diffGroceryList(list(item('1', 'flour')), list(item('1', 'flour', { quantityUpdatedSinceChecked: true })))
    expect(diff.changed).toEqual([])
  })
})

describe('describeDiff', () => {
  const none = { added: [], removed: [], changed: [] }

  it('is null when nothing was added or removed', () => {
    expect(describeDiff(none)).toBeNull()
  })

  it('names a single added or removed item, capitalized', () => {
    expect(describeDiff({ ...none, added: [item('1', 'milk')] })).toBe('Milk added')
    expect(describeDiff({ ...none, removed: [item('1', 'eggs')] })).toBe('Eggs removed')
  })

  it('counts several items', () => {
    expect(describeDiff({ ...none, added: [item('1', 'a'), item('2', 'b'), item('3', 'c')] })).toBe('3 items added')
  })

  it('combines adds and removes', () => {
    expect(describeDiff({ ...none, added: [item('1', 'milk')], removed: [item('2', 'a'), item('3', 'b')] })).toBe(
      'Milk added. 2 items removed',
    )
  })

  it('gives no toast for check-offs alone (highlight only)', () => {
    expect(describeDiff({ ...none, changed: [item('1', 'milk', { isChecked: true })] })).toBeNull()
  })
})
```

- [ ] **Step 2: Run to verify failure**

Run: `cd frontend && npx vitest run src/lib/diffGroceryList.test.ts`
Expected: FAIL (module does not exist).

- [ ] **Step 3: Implement**

Create `frontend/src/lib/diffGroceryList.ts`:

```ts
import type { GroceryList, GroceryListItem } from './api'

export interface GroceryListDiff {
  added: GroceryListItem[]
  removed: GroceryListItem[]
  /** The new version of items whose checked state, quantity, or unit changed. */
  changed: GroceryListItem[]
}

export function diffGroceryList(prev: GroceryList, next: GroceryList): GroceryListDiff {
  const before = new Map(prev.items.map((item) => [item.id, item]))
  const after = new Map(next.items.map((item) => [item.id, item]))

  return {
    added: next.items.filter((item) => !before.has(item.id)),
    removed: prev.items.filter((item) => !after.has(item.id)),
    changed: next.items.filter((item) => {
      const old = before.get(item.id)
      return (
        old !== undefined &&
        (old.isChecked !== item.isChecked || old.quantity !== item.quantity || old.unit !== item.unit)
      )
    }),
  }
}

function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1)
}

function phrase(items: GroceryListItem[], verb: string): string | null {
  if (items.length === 0) return null
  if (items.length === 1) return `${capitalize(items[0].ingredientName)} ${verb}`
  return `${items.length} items ${verb}`
}

/**
 * Toast wording for a remote change. Only additions and removals get a toast:
 * two people shopping the same list would otherwise produce a constant stream
 * of "checked off" messages, so check-offs are highlight-only.
 */
export function describeDiff(diff: GroceryListDiff): string | null {
  const parts = [phrase(diff.added, 'added'), phrase(diff.removed, 'removed')].filter(
    (part): part is string => part !== null,
  )
  return parts.length > 0 ? parts.join('. ') : null
}
```

- [ ] **Step 4: Run to verify pass**

Run: `cd frontend && npx vitest run src/lib/diffGroceryList.test.ts && npx oxlint`
Expected: PASS (10 tests).

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/diffGroceryList.ts frontend/src/lib/diffGroceryList.test.ts
git commit -m "Add diffGroceryList and toast wording for remote list changes

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 9: `liveSync` store (highlights and toast state)

**Files:**
- Create: `frontend/src/lib/liveSync.ts`
- Test: `frontend/src/lib/liveSync.test.ts`

**Interfaces:**
- Consumes: `GroceryListDiff`, `describeDiff` (Task 8).
- Produces (used by Tasks 10–13):
  - `const HIGHLIGHT_MS = 2000`
  - `interface LiveSyncSnapshot { highlights: ReadonlyMap<string, ReadonlySet<string>>; toast: { id: number; text: string } | null }` — `highlights` maps `planId` → highlighted item ids.
  - `const liveSync` with: `subscribe`, `getSnapshot`, `announce(planId, diff)`, `showToast(text)`, `dismissToast(id)` (all bound arrow properties, so they can be passed as callbacks), and `reset()` (test helper).
  - `function useLiveSync(): LiveSyncSnapshot`

- [ ] **Step 1: Write the failing tests**

Create `frontend/src/lib/liveSync.test.ts`:

```ts
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { GroceryListItem } from './api'
import { HIGHLIGHT_MS, liveSync } from './liveSync'

function item(id: string, name = 'milk'): GroceryListItem {
  return { id, ingredientName: name, quantity: 1, unit: 'cup', isChecked: false, isManual: false, quantityUpdatedSinceChecked: false }
}

describe('liveSync store', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    liveSync.reset()
  })
  afterEach(() => {
    liveSync.reset()
    vi.useRealTimers()
  })

  it('highlights added and changed items for the plan, then clears them', () => {
    liveSync.announce('p1', { added: [item('a')], removed: [], changed: [item('b')] })

    expect([...(liveSync.getSnapshot().highlights.get('p1') ?? [])].sort()).toEqual(['a', 'b'])

    vi.advanceTimersByTime(HIGHLIGHT_MS)
    expect(liveSync.getSnapshot().highlights.get('p1')?.size ?? 0).toBe(0)
  })

  it('does not highlight removed items (they are gone)', () => {
    liveSync.announce('p1', { added: [], removed: [item('a')], changed: [] })
    expect(liveSync.getSnapshot().highlights.get('p1')?.size ?? 0).toBe(0)
  })

  it('shows a toast for adds and removes, with a fresh id each time', () => {
    liveSync.announce('p1', { added: [item('a', 'milk')], removed: [], changed: [] })
    const first = liveSync.getSnapshot().toast
    expect(first?.text).toBe('Milk added')

    liveSync.announce('p1', { added: [item('b', 'eggs')], removed: [], changed: [] })
    const second = liveSync.getSnapshot().toast
    expect(second?.text).toBe('Eggs added')
    expect(second?.id).not.toBe(first?.id)
  })

  it('shows no toast for a check-off, only a highlight', () => {
    liveSync.announce('p1', { added: [], removed: [], changed: [item('a')] })
    expect(liveSync.getSnapshot().toast).toBeNull()
    expect(liveSync.getSnapshot().highlights.get('p1')?.has('a')).toBe(true)
  })

  it('dismissToast only clears the toast it was given the id of', () => {
    liveSync.showToast('one')
    const id = liveSync.getSnapshot().toast!.id
    liveSync.showToast('two')

    liveSync.dismissToast(id) // stale id: the newer toast must survive
    expect(liveSync.getSnapshot().toast?.text).toBe('two')

    liveSync.dismissToast(liveSync.getSnapshot().toast!.id)
    expect(liveSync.getSnapshot().toast).toBeNull()
  })

  it('notifies subscribers on change, and stops after unsubscribe', () => {
    const listener = vi.fn()
    const unsubscribe = liveSync.subscribe(listener)

    liveSync.showToast('hi')
    expect(listener).toHaveBeenCalledTimes(1)

    unsubscribe()
    liveSync.showToast('again')
    expect(listener).toHaveBeenCalledTimes(1)
  })

  it('returns a new snapshot object on every change (required by useSyncExternalStore)', () => {
    const before = liveSync.getSnapshot()
    liveSync.showToast('hi')
    expect(liveSync.getSnapshot()).not.toBe(before)
  })
})
```

- [ ] **Step 2: Run to verify failure**

Run: `cd frontend && npx vitest run src/lib/liveSync.test.ts`
Expected: FAIL (module does not exist).

- [ ] **Step 3: Implement**

Create `frontend/src/lib/liveSync.ts`:

```ts
import { useSyncExternalStore } from 'react'
import { describeDiff, type GroceryListDiff } from './diffGroceryList'

export const HIGHLIGHT_MS = 2000

export interface LiveSyncSnapshot {
  /** planId -> ids of grocery-list items to highlight right now. */
  highlights: ReadonlyMap<string, ReadonlySet<string>>
  toast: { id: number; text: string } | null
}

function withIds(map: ReadonlyMap<string, ReadonlySet<string>>, planId: string, ids: string[]) {
  const next = new Map(map)
  next.set(planId, new Set([...(map.get(planId) ?? []), ...ids]))
  return next
}

function withoutIds(map: ReadonlyMap<string, ReadonlySet<string>>, planId: string, ids: string[]) {
  const remaining = new Set(map.get(planId) ?? [])
  ids.forEach((id) => remaining.delete(id))
  const next = new Map(map)
  if (remaining.size === 0) next.delete(planId)
  else next.set(planId, remaining)
  return next
}

// A tiny external store: the refresh code (outside React) announces changes,
// and components read them with useLiveSync().
class LiveSyncStore {
  private snapshot: LiveSyncSnapshot = { highlights: new Map(), toast: null }
  private listeners = new Set<() => void>()
  private timers = new Set<ReturnType<typeof setTimeout>>()
  private toastId = 0

  subscribe = (listener: () => void) => {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  getSnapshot = () => this.snapshot

  /** Highlight what a remote change added or changed, and toast adds/removes. */
  announce = (planId: string, diff: GroceryListDiff) => {
    const ids = [...diff.added, ...diff.changed].map((item) => item.id)
    if (ids.length > 0) {
      this.set({ ...this.snapshot, highlights: withIds(this.snapshot.highlights, planId, ids) })
      const timer = setTimeout(() => {
        this.timers.delete(timer)
        this.set({ ...this.snapshot, highlights: withoutIds(this.snapshot.highlights, planId, ids) })
      }, HIGHLIGHT_MS)
      this.timers.add(timer)
    }

    const text = describeDiff(diff)
    if (text) this.showToast(text)
  }

  showToast = (text: string) => {
    this.toastId += 1
    this.set({ ...this.snapshot, toast: { id: this.toastId, text } })
  }

  /** A stale id (an older toast that already timed out) must not clear a newer one. */
  dismissToast = (id: number) => {
    if (this.snapshot.toast?.id === id) this.set({ ...this.snapshot, toast: null })
  }

  /** For tests. */
  reset = () => {
    this.timers.forEach(clearTimeout)
    this.timers.clear()
    this.snapshot = { highlights: new Map(), toast: null }
    this.listeners.forEach((listener) => listener())
  }

  private set(next: LiveSyncSnapshot) {
    this.snapshot = next
    this.listeners.forEach((listener) => listener())
  }
}

export const liveSync = new LiveSyncStore()

export function useLiveSync(): LiveSyncSnapshot {
  return useSyncExternalStore(liveSync.subscribe, liveSync.getSnapshot)
}
```

- [ ] **Step 4: Run to verify pass**

Run: `cd frontend && npx vitest run src/lib/liveSync.test.ts && npx oxlint`
Expected: PASS (7 tests).

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/liveSync.ts frontend/src/lib/liveSync.test.ts
git commit -m "Add liveSync store for remote-change highlights and toast

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 10: Toast component

**Files:**
- Create: `frontend/src/components/Toast.tsx`, `frontend/src/components/Toast.module.css`
- Test: `frontend/src/components/Toast.test.tsx`

**Interfaces:**
- Produces (used by Task 12): `<Toast toast={{id, text} | null} onDismiss={(id) => void} />` — always renders its `role="status"` `aria-live="polite"` region (a live region must exist before its text changes to be announced) and auto-dismisses after 4 s by calling `onDismiss(toast.id)`.

- [ ] **Step 1: Write the failing tests**

Create `frontend/src/components/Toast.test.tsx`:

```tsx
import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Toast } from './Toast'

describe('Toast', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('always renders a polite live region, empty when there is no toast', () => {
    render(<Toast toast={null} onDismiss={vi.fn()} />)

    const region = screen.getByRole('status')
    expect(region).toHaveAttribute('aria-live', 'polite')
    expect(region).toBeEmptyDOMElement()
  })

  it('shows the message', () => {
    render(<Toast toast={{ id: 1, text: 'Milk added' }} onDismiss={vi.fn()} />)
    expect(screen.getByRole('status')).toHaveTextContent('Milk added')
  })

  it('dismisses itself after 4 seconds, naming which toast it was', () => {
    const onDismiss = vi.fn()
    render(<Toast toast={{ id: 7, text: 'Milk added' }} onDismiss={onDismiss} />)

    act(() => {
      vi.advanceTimersByTime(3_999)
    })
    expect(onDismiss).not.toHaveBeenCalled()

    act(() => {
      vi.advanceTimersByTime(1)
    })
    expect(onDismiss).toHaveBeenCalledWith(7)
  })

  it('restarts the timer when a new toast replaces the old one', () => {
    const onDismiss = vi.fn()
    const { rerender } = render(<Toast toast={{ id: 1, text: 'one' }} onDismiss={onDismiss} />)

    act(() => {
      vi.advanceTimersByTime(3_000)
    })
    rerender(<Toast toast={{ id: 2, text: 'two' }} onDismiss={onDismiss} />)
    act(() => {
      vi.advanceTimersByTime(3_000)
    })
    expect(onDismiss).not.toHaveBeenCalled() // the first toast's timer was cancelled

    act(() => {
      vi.advanceTimersByTime(1_000)
    })
    expect(onDismiss).toHaveBeenCalledWith(2)
  })
})
```

- [ ] **Step 2: Run to verify failure**

Run: `cd frontend && npx vitest run src/components/Toast.test.tsx`
Expected: FAIL (module does not exist).

- [ ] **Step 3: Implement**

Create `frontend/src/components/Toast.tsx`:

```tsx
import { useEffect } from 'react'
import styles from './Toast.module.css'

const TOAST_MS = 4000

interface ToastProps {
  toast: { id: number; text: string } | null
  onDismiss: (id: number) => void
}

export function Toast({ toast, onDismiss }: ToastProps) {
  useEffect(() => {
    if (!toast) return
    const id = toast.id
    const timer = setTimeout(() => onDismiss(id), TOAST_MS)
    return () => clearTimeout(timer)
  }, [toast, onDismiss])

  // The live region is always mounted: screen readers only announce text that
  // changes inside a region that already existed.
  return (
    <div className={styles.region} role="status" aria-live="polite">
      {toast && <p className={styles.toast}>{toast.text}</p>}
    </div>
  )
}
```

Create `frontend/src/components/Toast.module.css`:

```css
.region {
  position: fixed;
  left: 0;
  right: 0;
  bottom: calc(var(--space-3, 1rem) + env(safe-area-inset-bottom, 0px));
  display: flex;
  justify-content: center;
  padding: 0 var(--space-3, 1rem);
  pointer-events: none;
  z-index: 50;
}

.toast {
  margin: 0;
  max-width: 28rem;
  padding: 0.6rem 1rem;
  border-radius: 999px;
  background: #4e3a2e;
  color: #ede3d0;
  font-weight: 600;
  box-shadow: 0 4px 14px rgba(0, 0, 0, 0.25);
}
```

- [ ] **Step 4: Run to verify pass**

Run: `cd frontend && npx vitest run src/components/Toast.test.tsx && npx oxlint`
Expected: PASS (4 tests).

- [ ] **Step 5: Commit**

```bash
git add frontend/src/components/Toast.tsx frontend/src/components/Toast.module.css frontend/src/components/Toast.test.tsx
git commit -m "Add Toast component with an aria-live region

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 11: `refreshGroceryList` — the one refresh path

**Files:**
- Create: `frontend/src/lib/groceryRefresh.ts`
- Test: `frontend/src/lib/groceryRefresh.test.ts`

**Interfaces:**
- Consumes: `api.getGroceryList(planId)`, `api.ApiError`, `api.GroceryList`; `diffGroceryList` (Task 8); `liveSync.announce` (Task 9). The list's cache key is `['groceryList', planId]` (from `GroceryListPage`).
- Produces (used by Task 12): `type RefreshResult = 'updated' | 'deleted' | 'skipped'`; `refreshGroceryList(queryClient: QueryClient, planId: string): Promise<RefreshResult>`.
  - `'skipped'`: the list's page isn't open (only marks the cached list stale so opening it later fetches fresh, with no highlight), the fetch failed, or a newer refresh superseded this one.
  - `'deleted'`: the fetch returned 404.
  - `'updated'`: cache replaced, `['ambiguities']`/`['unitConflicts']` invalidated, diff announced.
  - Never calls `generateGroceryList`.

- [ ] **Step 1: Write the failing tests**

Create `frontend/src/lib/groceryRefresh.test.ts`:

```ts
import { QueryClient, QueryObserver } from '@tanstack/react-query'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import * as api from './api'
import { refreshGroceryList } from './groceryRefresh'
import { liveSync } from './liveSync'

vi.mock('./api', async () => {
  const actual = await vi.importActual<typeof api>('./api')
  return { ...actual, getGroceryList: vi.fn(), generateGroceryList: vi.fn() }
})

const mockedGet = vi.mocked(api.getGroceryList)
const mockedGenerate = vi.mocked(api.generateGroceryList)

function item(id: string, name: string, isChecked = false): api.GroceryListItem {
  return { id, ingredientName: name, quantity: 1, unit: 'cup', isChecked, isManual: false, quantityUpdatedSinceChecked: false }
}

function list(...items: api.GroceryListItem[]): api.GroceryList {
  return { id: 'l1', generatedAt: '2026-09-06T12:00:00Z', status: 'unresolved', approvedAt: null, items }
}

const key = (planId: string) => ['groceryList', planId]

// Puts a list in the cache and mounts an observer on it, like an open page.
function openPage(queryClient: QueryClient, planId: string, data: api.GroceryList) {
  queryClient.setQueryData(key(planId), data)
  const observer = new QueryObserver(queryClient, { queryKey: key(planId), queryFn: () => Promise.resolve(data), staleTime: Infinity })
  return observer.subscribe(() => {})
}

describe('refreshGroceryList', () => {
  let queryClient: QueryClient

  beforeEach(() => {
    queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    mockedGet.mockReset()
    mockedGenerate.mockReset()
    liveSync.reset()
  })

  it('replaces the cached list and announces what changed when the page is open', async () => {
    openPage(queryClient, 'p1', list(item('1', 'flour')))
    mockedGet.mockResolvedValue(list(item('1', 'flour'), item('2', 'milk')))
    const announce = vi.spyOn(liveSync, 'announce')

    await expect(refreshGroceryList(queryClient, 'p1')).resolves.toBe('updated')

    expect(queryClient.getQueryData<api.GroceryList>(key('p1'))?.items).toHaveLength(2)
    expect(announce).toHaveBeenCalledTimes(1)
    const [planId, diff] = announce.mock.calls[0]
    expect(planId).toBe('p1')
    expect(diff.added.map((i) => i.id)).toEqual(['2'])
  })

  it('invalidates the secondary ambiguity and unit-conflict queries', async () => {
    openPage(queryClient, 'p1', list(item('1', 'flour')))
    mockedGet.mockResolvedValue(list(item('1', 'flour')))
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries')

    await refreshGroceryList(queryClient, 'p1')

    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['ambiguities'] })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['unitConflicts'] })
  })

  it('does not fetch when the page is not open; it only marks the cached list stale', async () => {
    queryClient.setQueryData(key('p1'), list(item('1', 'flour'))) // cached, but no observer

    await expect(refreshGroceryList(queryClient, 'p1')).resolves.toBe('skipped')

    expect(mockedGet).not.toHaveBeenCalled()
    expect(queryClient.getQueryState(key('p1'))?.isInvalidated).toBe(true)
  })

  it('skips a list that was never loaded', async () => {
    await expect(refreshGroceryList(queryClient, 'nope')).resolves.toBe('skipped')
    expect(mockedGet).not.toHaveBeenCalled()
  })

  it('reports deleted on a 404, leaves the cache alone, and never regenerates', async () => {
    openPage(queryClient, 'p1', list(item('1', 'flour')))
    mockedGet.mockRejectedValue(new api.ApiError(404, 'not_found', 'gone'))

    await expect(refreshGroceryList(queryClient, 'p1')).resolves.toBe('deleted')

    expect(mockedGenerate).not.toHaveBeenCalled()
    expect(queryClient.getQueryData<api.GroceryList>(key('p1'))?.items).toHaveLength(1)
  })

  it('skips quietly on any other error, without announcing', async () => {
    openPage(queryClient, 'p1', list(item('1', 'flour')))
    mockedGet.mockRejectedValue(new Error('network'))
    const announce = vi.spyOn(liveSync, 'announce')

    await expect(refreshGroceryList(queryClient, 'p1')).resolves.toBe('skipped')
    expect(announce).not.toHaveBeenCalled()
  })

  it('lets the newest refresh win when responses arrive out of order', async () => {
    openPage(queryClient, 'p1', list(item('1', 'flour')))
    let resolveFirst!: (l: api.GroceryList) => void
    mockedGet.mockReturnValueOnce(new Promise((resolve) => (resolveFirst = resolve)))
    mockedGet.mockResolvedValueOnce(list(item('1', 'flour'), item('2', 'milk'), item('3', 'eggs')))

    const first = refreshGroceryList(queryClient, 'p1')
    const second = refreshGroceryList(queryClient, 'p1')
    await expect(second).resolves.toBe('updated')

    resolveFirst(list(item('1', 'flour'), item('2', 'milk'))) // older, arrives late
    await expect(first).resolves.toBe('skipped')

    expect(queryClient.getQueryData<api.GroceryList>(key('p1'))?.items).toHaveLength(3)
  })
})
```

- [ ] **Step 2: Run to verify failure**

Run: `cd frontend && npx vitest run src/lib/groceryRefresh.test.ts`
Expected: FAIL (module does not exist).

- [ ] **Step 3: Implement**

Create `frontend/src/lib/groceryRefresh.ts`:

```ts
import type { QueryClient } from '@tanstack/react-query'
import * as api from './api'
import { diffGroceryList } from './diffGroceryList'
import { liveSync } from './liveSync'

export type RefreshResult = 'updated' | 'deleted' | 'skipped'

const latestRefresh = new Map<string, number>()
let refreshCounter = 0

// The single path by which a remote change, a reconnect, or the app returning
// to the foreground brings the on-screen grocery list up to date.
//
// It deliberately calls api.getGroceryList and never the page's
// load-or-generate query function: that function turns a 404 into a POST that
// regenerates the list, which would resurrect a list someone just deleted.
// Here a 404 means "deleted."
export async function refreshGroceryList(queryClient: QueryClient, planId: string): Promise<RefreshResult> {
  const key = ['groceryList', planId] as const
  const query = queryClient.getQueryCache().find({ queryKey: key, exact: true })
  const displayed = queryClient.getQueryData<api.GroceryList>(key)
  if (!query || !displayed) return 'skipped'

  if (query.getObserversCount() === 0) {
    // The page isn't open. Nothing to keep in sync on screen; just make sure
    // opening it later fetches fresh data.
    void queryClient.invalidateQueries({ queryKey: key, refetchType: 'none' })
    return 'skipped'
  }

  const seq = ++refreshCounter
  latestRefresh.set(planId, seq)

  let next: api.GroceryList
  try {
    next = await api.getGroceryList(planId)
  } catch (err) {
    if (latestRefresh.get(planId) !== seq) return 'skipped'
    return err instanceof api.ApiError && err.status === 404 ? 'deleted' : 'skipped'
  }

  // A newer refresh started while this one was in flight; let it win so an
  // older response can never overwrite a newer one.
  if (latestRefresh.get(planId) !== seq) return 'skipped'

  // Diff against what the screen is showing *now*: if this tab's own mutation
  // refetched in the meantime, its change is already in the cache and is not
  // mistaken for a remote one.
  const before = queryClient.getQueryData<api.GroceryList>(key) ?? displayed
  queryClient.setQueryData(key, next)
  void queryClient.invalidateQueries({ queryKey: ['ambiguities'] })
  void queryClient.invalidateQueries({ queryKey: ['unitConflicts'] })
  liveSync.announce(planId, diffGroceryList(before, next))
  return 'updated'
}
```

- [ ] **Step 4: Run to verify pass**

Run: `cd frontend && npx vitest run src/lib/groceryRefresh.test.ts && npx oxlint`
Expected: PASS (7 tests).

- [ ] **Step 5: Commit**

```bash
git add frontend/src/lib/groceryRefresh.ts frontend/src/lib/groceryRefresh.test.ts
git commit -m "Add refreshGroceryList, the single refresh path for live sync

Fetches with getGroceryList only (a 404 means deleted, never regenerate),
guards against out-of-order responses with a sequence number, diffs
against what the screen currently shows, and announces the result.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 12: `LiveSync` component, mounted in `Layout`

**Files:**
- Create: `frontend/src/components/LiveSync.tsx`
- Test: `frontend/src/components/LiveSync.test.tsx`
- Modify: `frontend/src/components/Layout.tsx`

**Interfaces:**
- Consumes: `useHouseholdEvents`, `HouseholdEventHandlers` (Task 7); `refreshGroceryList` (Task 11); `liveSync`, `useLiveSync` (Task 9); `Toast` (Task 10).
- Produces: `<LiveSync />` — renders only the toast. On `groceryList.changed` it refreshes that plan's list. On `groceryList.deleted`, or a refresh reporting `'deleted'`, **if that plan's grocery page is open** it shows "Grocery list deleted" and navigates to `/planner`. On catch-up it refreshes every cached grocery list.

- [ ] **Step 1: Write the failing tests**

Create `frontend/src/components/LiveSync.test.tsx`:

```tsx
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { LiveSync } from './LiveSync'
import { refreshGroceryList } from '../lib/groceryRefresh'
import { liveSync } from '../lib/liveSync'
import { useHouseholdEvents, type HouseholdEventHandlers } from '../lib/useHouseholdEvents'

vi.mock('../lib/useHouseholdEvents', () => ({ useHouseholdEvents: vi.fn() }))
vi.mock('../lib/groceryRefresh', () => ({ refreshGroceryList: vi.fn() }))

const mockedHook = vi.mocked(useHouseholdEvents)
const mockedRefresh = vi.mocked(refreshGroceryList)

// The handlers LiveSync most recently passed to the hook.
function handlers(): HouseholdEventHandlers {
  return mockedHook.mock.calls[mockedHook.mock.calls.length - 1][1]
}

function renderAt(path: string, queryClient = new QueryClient()) {
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[path]}>
        <LiveSync />
        <Routes>
          <Route path="/grocery-list/:planId" element={<p>grocery page</p>} />
          <Route path="/planner" element={<p>planner page</p>} />
          <Route path="/recipes" element={<p>recipes page</p>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
  return queryClient
}

describe('LiveSync', () => {
  beforeEach(() => {
    mockedHook.mockClear()
    mockedRefresh.mockReset()
    mockedRefresh.mockResolvedValue('updated')
    liveSync.reset()
  })

  it('keeps the stream enabled', () => {
    renderAt('/recipes')
    expect(mockedHook.mock.calls[0][0]).toBe(true)
  })

  it('refreshes the plan named by a changed event', async () => {
    const queryClient = renderAt('/recipes')

    await act(async () => {
      handlers().onGroceryListChanged('p1')
    })

    expect(mockedRefresh).toHaveBeenCalledWith(queryClient, 'p1')
  })

  it('on a deleted event for the open list: toasts and returns to the planner', async () => {
    renderAt('/grocery-list/p1')

    await act(async () => {
      handlers().onGroceryListDeleted('p1')
    })

    expect(screen.getByText('planner page')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Grocery list deleted')
  })

  it('on a deleted event for a list that is not open: does nothing visible', async () => {
    renderAt('/grocery-list/p1')

    await act(async () => {
      handlers().onGroceryListDeleted('some-other-plan')
    })

    expect(screen.getByText('grocery page')).toBeInTheDocument()
    expect(screen.getByRole('status')).toBeEmptyDOMElement()
  })

  it('treats a refresh that reports "deleted" the same as a deleted event', async () => {
    mockedRefresh.mockResolvedValue('deleted')
    renderAt('/grocery-list/p1')

    await act(async () => {
      handlers().onGroceryListChanged('p1')
    })

    expect(screen.getByText('planner page')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Grocery list deleted')
  })

  it('on catch-up, refreshes every grocery list in the cache', async () => {
    const queryClient = new QueryClient()
    queryClient.setQueryData(['groceryList', 'p1'], { id: 'l1' })
    queryClient.setQueryData(['groceryList', 'p2'], { id: 'l2' })
    queryClient.setQueryData(['recipes'], [])
    renderAt('/recipes', queryClient)

    await act(async () => {
      handlers().onCatchUp()
    })

    expect(mockedRefresh.mock.calls.map((call) => call[1]).sort()).toEqual(['p1', 'p2'])
  })

  it('shows whatever toast the store holds', () => {
    renderAt('/recipes')

    act(() => {
      liveSync.showToast('Milk added')
    })

    expect(screen.getByRole('status')).toHaveTextContent('Milk added')
  })
})
```

- [ ] **Step 2: Run to verify failure**

Run: `cd frontend && npx vitest run src/components/LiveSync.test.tsx`
Expected: FAIL (module `./LiveSync` does not exist).

- [ ] **Step 3: Implement `LiveSync`**

Create `frontend/src/components/LiveSync.tsx`:

```tsx
import { useMemo } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useMatch, useNavigate } from 'react-router-dom'
import { Toast } from './Toast'
import { refreshGroceryList } from '../lib/groceryRefresh'
import { liveSync, useLiveSync } from '../lib/liveSync'
import { useHouseholdEvents, type HouseholdEventHandlers } from '../lib/useHouseholdEvents'

// Mounted once in the authenticated app shell: connects the household event
// stream, routes its events into the single refresh path, and renders the
// toast. Renders nothing else.
export function LiveSync() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const openPlanId = useMatch('/grocery-list/:planId')?.params.planId
  const { toast } = useLiveSync()

  const handlers = useMemo<HouseholdEventHandlers>(() => {
    // Only the person looking at the deleted list needs to hear about it; on
    // any other screen it would be noise.
    function handleDeleted(planId: string) {
      if (planId !== openPlanId) return
      liveSync.showToast('Grocery list deleted')
      navigate('/planner', { replace: true })
    }

    async function refresh(planId: string) {
      if ((await refreshGroceryList(queryClient, planId)) === 'deleted') handleDeleted(planId)
    }

    return {
      onGroceryListChanged: (planId) => {
        void refresh(planId)
      },
      onGroceryListDeleted: handleDeleted,
      onCatchUp: () => {
        for (const query of queryClient.getQueryCache().findAll({ queryKey: ['groceryList'] })) {
          void refresh(String(query.queryKey[1]))
        }
      },
    }
  }, [queryClient, navigate, openPlanId])

  useHouseholdEvents(true, handlers)

  return <Toast toast={toast} onDismiss={liveSync.dismissToast} />
}
```

- [ ] **Step 4: Run to verify pass**

Run: `cd frontend && npx vitest run src/components/LiveSync.test.tsx`
Expected: PASS (7 tests).

- [ ] **Step 5: Mount it in `Layout`**

In `frontend/src/components/Layout.tsx`, add the import

```tsx
import { LiveSync } from './LiveSync'
```

and change

```tsx
      <main className={styles.main}>
        <Outlet />
      </main>
```

to

```tsx
      <main className={styles.main}>
        <Outlet />
      </main>
      {isAuthenticated && <LiveSync />}
```

(`Layout` also wraps the public signup and login routes, so the stream must only open for a signed-in user.)

- [ ] **Step 6: Run the whole frontend suite, lint, and type-check**

Run: `cd frontend && npx vitest run && npx oxlint && npx tsc -b`
Expected: PASS; no lint or type errors.

- [ ] **Step 7: Commit**

```bash
git add frontend/src/components/LiveSync.tsx frontend/src/components/LiveSync.test.tsx frontend/src/components/Layout.tsx
git commit -m "Mount LiveSync in the app shell to connect the household stream

Routes stream events into the refresh path, shows the toast, and returns a
viewer to the planner when the list they have open is deleted elsewhere.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 13: Highlight rows and stop competing refetches on `GroceryListPage`

**Files:**
- Modify: `frontend/src/pages/GroceryListPage.tsx`, `frontend/src/pages/GroceryListPage.module.css`
- Test: `frontend/src/pages/GroceryListPage.test.tsx`

**Interfaces:**
- Consumes: `useLiveSync` / `liveSync` (Task 9). Highlighted rows carry `data-highlighted="true"`; CSS keys off that attribute.
- Produces: the `['groceryList', planId]` query no longer refetches on window focus or on reconnect (the live-sync catch-up owns both; both would otherwise go through `loadOrGenerateGroceryList` and could regenerate a list that was deleted while the phone was away).

- [ ] **Step 1: Write the failing test**

In `frontend/src/pages/GroceryListPage.test.tsx`:
1. Change the first import to `import { act, render, screen, waitFor } from '@testing-library/react'`.
2. Add `import { liveSync } from '../lib/liveSync'` below the existing `../lib/api` imports.
3. Inside `describe('GroceryListPage', () => {`, after its existing `beforeEach`, add:

```tsx
  it('highlights a row when a remote change added or changed it, and clears it afterward', async () => {
    liveSync.reset()
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    const row = (await screen.findByLabelText('Check off flour')).closest('div') as HTMLElement
    expect(row).not.toHaveAttribute('data-highlighted')

    act(() => {
      liveSync.announce('p1', { added: [], removed: [], changed: [list().items[0]] })
    })
    expect(row).toHaveAttribute('data-highlighted', 'true')

    act(() => {
      liveSync.reset()
    })
    expect(row).not.toHaveAttribute('data-highlighted')
  })

  it("does not highlight another plan's items", async () => {
    liveSync.reset()
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    const row = (await screen.findByLabelText('Check off flour')).closest('div') as HTMLElement
    act(() => {
      liveSync.announce('other-plan', { added: [], removed: [], changed: [list().items[0]] })
    })

    expect(row).not.toHaveAttribute('data-highlighted')
    liveSync.reset()
  })
```

(These sit inside the existing `describe`, so they reuse its `renderAt` and mocks; check the existing `beforeEach` resets the mocked functions, and if it does not reset `mockedListUnits`/`mockedListAmbiguities`/`mockedListUnitConflicts`, set them the same way the neighboring tests do.)

- [ ] **Step 2: Run to verify failure**

Run: `cd frontend && npx vitest run src/pages/GroceryListPage.test.tsx -t highlights`
Expected: FAIL (`expect(row).toHaveAttribute('data-highlighted', 'true')`).

- [ ] **Step 3: Implement in the page**

In `frontend/src/pages/GroceryListPage.tsx`:

1. Add `import { useLiveSync } from '../lib/liveSync'` with the other lib imports.
2. Replace the `useQuery` for the list:

```tsx
  const { data: list, error: loadError } = useQuery({
    queryKey: ['groceryList', planId],
    queryFn: () => loadOrGenerateGroceryList(planId!),
    enabled: Boolean(planId),
  })
```

with

```tsx
  const { data: list, error: loadError } = useQuery({
    queryKey: ['groceryList', planId],
    queryFn: () => loadOrGenerateGroceryList(planId!),
    enabled: Boolean(planId),
    // Live sync's catch-up (stream reopen / page visible) owns these two
    // triggers. Left on, they would refetch through loadOrGenerateGroceryList,
    // which regenerates a list that was deleted while this phone was away.
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })
  const highlighted = useLiveSync().highlights.get(planId ?? '')
```

3. In the item row, replace

```tsx
          <div key={item.id} className={styles.item}>
```

with

```tsx
          <div
            key={item.id}
            className={styles.item}
            data-highlighted={highlighted?.has(item.id) ? 'true' : undefined}
          >
```

In `frontend/src/pages/GroceryListPage.module.css`, append:

```css
@keyframes itemHighlightFade {
  from {
    background: rgba(138, 155, 110, 0.4);
  }
  to {
    background: transparent;
  }
}

.item[data-highlighted='true'] {
  animation: itemHighlightFade 2s ease-out;
  border-radius: 6px;
}

@media (prefers-reduced-motion: reduce) {
  .item[data-highlighted='true'] {
    animation: none;
    outline: 2px solid rgba(138, 155, 110, 0.9);
    outline-offset: 2px;
  }
}
```

- [ ] **Step 4: Run to verify pass, then the full suite**

Run: `cd frontend && npx vitest run && npx oxlint && npx tsc -b`
Expected: PASS everywhere, including every existing `GroceryListPage` test.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/pages/GroceryListPage.tsx frontend/src/pages/GroceryListPage.module.css frontend/src/pages/GroceryListPage.test.tsx
git commit -m "Highlight remotely changed grocery rows; leave refetch triggers to live sync

Rows a remote change added or changed fade a highlight (a static outline
under prefers-reduced-motion). Window-focus and reconnect refetches are
turned off for the list query: live sync's catch-up owns them, and the
default path would regenerate a list deleted while the phone was away.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

---

### Task 14: Docs, manual test pass, and deploy verification

**Files:**
- Modify: `docs/api-contract.md`, `docs/manual-test-checklist.md`, `docs/roadmap.md`

- [ ] **Step 1: Document the endpoints**

Append to `docs/api-contract.md`:

```markdown
## Live events (household stream)

Server-Sent Events that tell a household's open clients "something changed, refetch." Events are invalidation signals only: they never carry list contents, and clients always refetch current state. Writes stay on the ordinary endpoints above.

| Method | Path | Body | Response | Notes |
|---|---|---|---|---|
| POST | /events/ticket | — | `200` `{ ticket: string }` | Authenticated. A random single-use ticket valid for 30 s. `EventSource` cannot send an `Authorization` header, so the stream authenticates with this instead |
| GET | /events?ticket=… | — | `200` `text/event-stream` | The ticket is the credential; `401` if it is unknown, already used, or expired. Scoped to the household the ticket's user belongs to when it is redeemed |

Every request may carry `X-Client-Id: <per-tab id, ≤ 64 bytes>`; it is echoed as `origin` on the events that request causes, so a tab can ignore the echo of its own edits.

Stream events (`event:` name → `data:` JSON):

| Event | Data | Meaning |
|---|---|---|
| `groceryList.changed` | `{ planId, origin }` | That plan's grocery list changed (item added/checked/removed, regenerated, approved, ambiguity or unit conflict resolved); refetch it |
| `groceryList.deleted` | `{ planId, origin }` | That plan's list was deleted; do **not** refetch (the load-or-generate path would recreate it) |
| `ping` | `{}` | Sent immediately on open and every 25 s. Lets the client detect a dead connection |

Streams close after about 30 minutes, when the user's household changes (`accept`/`leave`), or on disconnect; clients reconnect with a fresh ticket. Events to the same plan that arrive before a slow reader wakes are coalesced (the latest type wins; differing origins collapse to `""`).
```

- [ ] **Step 2: Add the manual checklist**

Append to `docs/manual-test-checklist.md`, before the `## Cross-cutting` section:

```markdown
## Live sync (two devices in one household)
- [ ] Both phones open on the same grocery list, foreground: add an item on one → it appears on the other within a couple of seconds, briefly highlighted, with an "… added" toast
- [ ] Check and uncheck an item on one phone → the other phone's row updates and highlights, with no toast
- [ ] Remove an item on one phone → the other phone shows "… removed"
- [ ] Both phones add/check items at the same moment → both end up with the same list; nothing is lost
- [ ] Your own edit is not highlighted or toasted on the phone you made it on
- [ ] Background one phone (switch apps or lock it for a few minutes), change the list on the other, bring the first back → it catches up and highlights what changed
- [ ] Delete the list on one phone while the other has it open → the other shows "Grocery list deleted" and lands on the planner (the list is not regenerated)
- [ ] Leave the household on one phone, then add an item on the other → the leaver's phone does not receive it
- [ ] Turn on reduced motion in the OS → the highlight is a static outline instead of a fade
- [ ] Add a manual item, delete the list, and approve a list as the household member who did **not** create the plan → each works (previously 403)
- [ ] Airplane mode on, then off → the app reconnects and catches up without a manual refresh
```

- [ ] **Step 3: Remove the shipped item from the roadmap**

In `docs/roadmap.md`, delete the whole "**Live sync of shared grocery lists (socket/push)**" bullet (the repo's convention is to remove shipped ideas from the roadmap once they ship, as in commit `4e3eebd`).

- [ ] **Step 4: Commit the docs**

```bash
git add docs/api-contract.md docs/manual-test-checklist.md docs/roadmap.md
git commit -m "Document the live-events API and add a live-sync manual test pass

Also removes the shipped live-sync idea from the roadmap.

Co-Authored-By: Claude Sonnet 5 <noreply@anthropic.com>"
```

- [ ] **Step 5: Deploy the backend first, then the frontend**

Run the local, gitignored `./deploy-api.sh`, then `./deploy-web.sh`, in that order (new endpoints must exist before any client calls them). No migration is needed.

- [ ] **Step 6: Verify the real path through Cloudflare Tunnel and Caddy**

From any machine, with a valid access token in `$TOKEN` (log in and copy it from the app's login response):

```bash
TICKET=$(curl -s -X POST https://tablewise.org/api/v1/events/ticket -H "Authorization: Bearer $TOKEN" | sed 's/.*"ticket":"\([^"]*\)".*/\1/')
curl -N "https://tablewise.org/api/v1/events?ticket=$TICKET"
```

Expected: `event: ping` appears **immediately** (not after a delay), then another `ping` about every 25 seconds, and the connection stays open past two minutes. In another terminal or on the app, change the list and confirm the `groceryList.changed` event arrives at once.

If the first `ping` is delayed or events arrive in bursts, Caddy's `encode zstd gzip` on `:8082` is buffering the stream. On gizmo, either exclude the stream from compression or turn off proxy buffering for it inside the `:8082` block, then reload Caddy:

```caddyfile
    handle /api/v1/events {
        reverse_proxy localhost:8080 {
            flush_interval -1
        }
    }
    handle /api/* {
        reverse_proxy localhost:8080
    }
```

(The more specific `/api/v1/events` handle must come before `/api/*`. `flush_interval -1` disables buffering; if compression is still the problem, add `@stream path /api/v1/events` and an `encode` matcher that excludes it.) Re-run the `curl -N` check after each change.

- [ ] **Step 7: Run the manual checklist**

Work through the "Live sync" section of `docs/manual-test-checklist.md` on the two Android phones, including the background-then-resume case, which is the one behavior the automated tests cannot prove.

---

## Self-Review

**Spec coverage** (each spec requirement → task):
- Goals: other member's open list updates live → Tasks 1–4, 7, 11–12. Catch-up after suspension → Task 7 (open + visibility triggers), 11, 12. Highlight + toast → Tasks 8–10, 13. Household-scoped typed channel reusable for planner → Tasks 1, 3 (Event has a `Type`; only grocery emits).
- Event contract (`changed`/`deleted`/`ping`, `origin`) → Tasks 1, 3, 4. Coalescing → Task 1 (corrected to per-plan). Out-of-order safety → Task 11 sequence guard.
- Deleted lists never regenerated → Tasks 4 (`DeleteList` publishes `deleted`), 11, 12, 13.
- Backend: hub/tickets (1, 2), endpoints/heartbeat/write deadline/max lifetime/CORS (3), publish-after-commit at every listed mutation incl. `DeleteList` resolving the target before deletion (4), `Accept`/`Leave` disconnect (5).
- Frontend: hook mounted once in `Layout` with own reconnect, jittered backoff, watchdog, 404-stop, own-origin ignore (6, 7, 12); one refresh path with three triggers (7, 11, 12); default focus refetch disabled (13, plus reconnect); diff/highlight/toast incl. reduced motion and `aria-live` (8, 9, 10, 13).
- Error handling (silent failures, `Publish` can't fail requests) → Tasks 1, 4, 7. Scaling notes → constants in Task 3's `Config`; jitter in Task 7. Testing list → tests inside each task; manual pass → Task 14. Rollout (backend first, Caddy check) → Task 14.
- Not in the spec but required: Task 0 (permission bug).

**Placeholder scan:** none of "TBD/TODO/similar to Task N/add appropriate handling"; every code step carries the code. One judgment call is stated, not hidden: Task 13 Step 1 tells the executor to check the existing `beforeEach` because I did not read that block's contents.

**Type consistency:** `Event{Type, PlanID, Origin}` and the two `Type*` constants are identical in Tasks 1, 3, 4. `Notifier.Publish(householdID, ev)` (Task 4) matches `(*Hub).Publish` (Task 1); `SessionDisconnector.DisconnectUser` (Task 5) matches `(*Hub).DisconnectUser`. `events.ContextWithOrigin`/`OriginFromContext` defined in Task 3, used in Task 4. Frontend: `HouseholdEventHandlers` (Task 7) is what `LiveSync` builds (Task 12); `GroceryListDiff` (Task 8) is what `liveSync.announce` (Task 9) and `refreshGroceryList` (Task 11) use; `RefreshResult` values match what `LiveSync` compares; `liveSync.dismissToast` is an arrow property so it can be passed straight to `<Toast onDismiss>`; `data-highlighted` is the attribute both the page and its CSS use.

**Known limits of this plan:** the code blocks were written against the files as read but were not compiled or run (no database was reachable and nothing was implemented). The first `go build` / `tsc -b` / test run in each task is the real check; expect small fixes (an import, a nil-vs-empty comparison). Backend tests need Postgres running.
