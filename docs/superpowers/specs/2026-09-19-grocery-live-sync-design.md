# Live sync of shared grocery lists (household event stream)

## Problem

Household accounts (see `2026-09-13-household-accounts-design.md`) made the
grocery list shared between members, but a member's screen only reflects
the other's changes after a manual refresh. Tested side by side on two
Android phones, with the same list open in the foreground on both, an item
added or checked on one never appeared on the other until a pull-to-refresh.
Nothing pushes changes and nothing polls; TanStack Query only refetches on
focus/reconnect, and neither happens while both screens sit open.

## Goals

- When one household member adds, checks/unchecks, removes, or otherwise
  changes items on the shared grocery list, the other member's open list
  updates without a refresh.
- A phone that was backgrounded/suspended catches up as soon as the app is
  visible again, including changes it missed while its connection was dead.
- The receiving person can see *what* changed: changed rows get a brief
  highlight, and added/removed items produce a short toast ("Milk added").
- The channel is household-scoped and typed, so planner/recipe events can
  reuse it later with no new infrastructure.

## Non-goals (v1)

- Planner and recipe events (the channel supports them; only the grocery
  list emits/consumes in v1).
- Presence ("Amber is shopping now"), typing indicators, or any
  client-to-server messaging over the stream. Writes stay on the existing
  HTTP endpoints.
- Attribution ("Amber added milk"). Toasts name the item only. Attribution
  is a future extension tied to the roadmap's color-coded identity item.
- Multiple backend instances. The hub is in-memory; see "Scaling".
- Conflict handling beyond today's last-write-wins on explicit values.
  `PATCH /grocery-list-items/:id` sends the intended `isChecked` value (not
  a toggle) and the server does a plain `UPDATE`, so simultaneous checks
  resolve to checked and a stale tap cannot undo the other person's check.

## Transport decision: SSE

Server-Sent Events (a long-lived HTTP response the server writes small
messages into; `EventSource` in the browser). Chosen over WebSocket because
every flow is server-to-client: the client already sends changes through the
existing HTTP endpoints, and the stream only tells the other member "this
changed." SSE needs no new Go dependency (stdlib only). WebSocket would only
pay off for high-frequency client-to-server messages (presence/typing),
which nothing on the roadmap needs. The hub and event contract are
transport-agnostic, so switching later means replacing one handler and one
frontend hook.

## Event contract

Events are payload-free invalidation signals: they say *what changed*, never
*how*. Clients always refetch current state, so the server never describes a
change and the client can't hold state that disagrees with the server.

| SSE event name | data | Meaning |
|---|---|---|
| `groceryList.changed` | `{ "planId": uuid, "origin": string }` | Items/status on this plan's list changed; refetch it |
| `groceryList.deleted` | `{ "planId": uuid, "origin": string }` | This plan's list was deleted; do **not** refetch (see below) |
| `ping` | `{}` | Heartbeat every 25 s |

`origin` is the `X-Client-Id` the mutating request carried (empty if
absent). A tab ignores events whose `origin` equals its own client id, so
your own edit isn't highlighted on your own screen while your *other*
devices, with different ids, still see it.

Because events carry no state, ordering and loss don't affect correctness:
any event, in any order, leads to a fetch of the latest list. The refresh
path tags each fetch with a sequence number and discards a response if a
newer refresh started meanwhile, so an older response can never overwrite a
newer one (pinned by a test).

### Deleted lists must not be refetched

`GroceryListPage`'s query function is `loadOrGenerateGroceryList`, which
turns a 404 into a `POST` that regenerates the list. A remote refetch after
a delete would therefore resurrect the list on the other phone. So:

- Deleting a list publishes `groceryList.deleted`, not `changed`.
- On `deleted`, the client drops the cached list, and if that plan's grocery
  page is open, shows a toast ("Grocery list deleted") and navigates to
  `/planner` — the same destination the deleting user is sent to.
- The event/catch-up refresh path uses `api.getGroceryList` only, never the
  load-or-generate function. A 404 during a *refresh* means "deleted," handled
  the same way. Only the initial page load generates.

## Backend

### `internal/events` (new)

- `Hub`: in-memory, keyed by `household_id`.
  - `Subscribe(userID, householdID) (<-chan Event, cancel func())`
  - `Publish(householdID, Event)` — never blocks and returns no error.
    Each subscriber holds at most one pending entry **per plan**, and the
    latest event type wins (delete→regenerate collapses to `changed`,
    change→delete collapses to `deleted`). If two different tabs' events for
    the same plan coalesce, the origin collapses to `""` so neither tab
    ignores the batch as its own echo. A slow client therefore can neither
    stall a request nor grow memory without bound. A signal that arrives
    after the reader consumed the previous one is queued again, so a change
    cannot be missed, only coalesced. (A single one-slot buffer would let an
    event for one plan overwrite an unread event for another.)
  - `DisconnectUser(userID)` — closes all of that user's subscriptions.
- `TicketStore`: in-memory map ticket → userID with expiry. Tickets are
  random 32-byte values, valid 30 s, and deleted on redemption.

### Endpoints

- `POST /api/v1/events/ticket` (behind `requireAuth`) → `{ ticket }`.
- `GET /api/v1/events?ticket=…` (not behind `requireAuth`; the ticket is
  the credential). Redeems the ticket, resolves the household with the
  existing `household.Service.HouseholdIDForUser`, subscribes, and streams:
  - headers: `Content-Type: text/event-stream`, `Cache-Control: no-cache`;
    flush after every write.
  - **Heartbeat:** `event: ping` every 25 s (Cloudflare closes idle
    connections at ~100 s). A named event, not an SSE comment, because
    comments are invisible to `EventSource` JavaScript and the client needs
    them for its watchdog.
  - **Per-write deadline** via `http.ResponseController.SetWriteDeadline`
    (about 10 s): `main.go` uses bare `http.ListenAndServe` with no
    `WriteTimeout`, so without this a stalled client's write could hold its
    goroutine indefinitely.
  - **Max stream lifetime** of about 30 minutes, after which the server
    closes the stream and the client reconnects with a fresh ticket.
    Authorization is otherwise checked only at connect time; this bounds how
    long a stream can outlive a logout-all or membership change.
  - Handler exits on `r.Context().Done()`; a deferred cancel removes the
    subscription.
- The ticket appears in the URL, and Caddy's access log records full URLs.
  A single-use, 30-second ticket is worthless by the time anyone reads the
  log.
- CORS (`httpapi/cors.go`): add `X-Client-Id` to
  `Access-Control-Allow-Headers` (dev serves the frontend and API from
  different ports).

### Publishing from `grocery.Service`

`grocery.Service` takes an optional `Notifier` interface
(`Publish(householdID, Event)`), nil-safe so existing tests are untouched.
Each mutation publishes **after its commit**, so a client cannot refetch
before the write is visible:

- `groceryList.changed`: `Generate`, `SetItemChecked`, `AddManualItem`,
  `RemoveItem`, `Approve`, `ResolveAmbiguity`, `ResolveUnitConflict`.
- `groceryList.deleted`: `DeleteList`.

The origin comes from the `X-Client-Id` request header, copied into the
request context by a small middleware and read by the service with
`events.OriginFromContext`, so no service signature changes. The service
resolves the plan and household for the event with one lookup after the
mutation commits (`DeleteList` does it before deleting, since the row is
gone afterward).

### Prerequisite fix: list-level permissions

`grocery.checkListOwnership` still compares the caller to the plan's
*creator* (`weekly_plans.user_id`) instead of their household, unlike
`checkPlanOwnership` and `checkItemOwnership`, which the household work
broadened. So a household member who did not create the plan gets `403` on
add-manual-item, delete-list, approve, and the ambiguity and unit-conflict
endpoints — live sync would be pointless if the second member cannot write.
The implementation plan fixes it first (Task 0). Merge decisions
(`ingredient_merge_decisions`) remain per-user; that is a separate question.

### Membership changes

`household.Service.Accept` and `Leave` (the two places membership rows move)
call `hub.DisconnectUser(userID)` after commit. The client reconnects with a
fresh ticket, resolves its new household, and catches up. Other members'
streams are unaffected.

## Frontend

### `useHouseholdEvents` hook

Mounted once in the authenticated `Layout` (the stream belongs to the
household, not to a page, so it stays open across navigation and planner
sync can reuse it). It owns:

- the per-tab client id, also sent as `X-Client-Id` by `request()` in
  `lib/api.ts`;
- the ticket fetch through `request()` (which already refreshes an expired
  access token on 401 and retries);
- the `EventSource`, plus **its own reconnect**. The browser's automatic
  reconnect retries the same URL, whose single-use ticket is spent, so the
  retry gets a 401 and the browser gives up. On any error the hook closes the
  stream, fetches a fresh ticket, and reopens with backoff (1 s, 2 s, 4 s …
  capped at 30 s) **with random jitter**;
- a **watchdog**: no event (including `ping`) for 60 s means a half-dead
  mobile connection, so reconnect;
- dispatch: `changed` invalidates/refetches the plan's list; `deleted` runs
  the deleted handling above; events with `origin` equal to this tab's id
  are ignored.

If the ticket endpoint returns 404 (new frontend, old backend), the hook
stops retrying for the session. It also does nothing where `EventSource`
doesn't exist (jsdom, very old browsers).

### One refresh path, three triggers

A refresh is triggered by (1) a remote `changed` event, (2) the stream
opening or reopening, (3) the page becoming visible. Triggers 2 and 3 are
the catch-up for events missed while suspended, and they are independent of
each other: if the focus/visibility event is unreliable on a given phone,
the stream reopening still catches it up. All three refetch with
`api.getGroceryList`, then diff against the last list this screen displayed.
The refresh is a manual fetch (not `invalidateQueries`) because the diff needs
the before and after lists. The grocery query turns off TanStack's default
`refetchOnWindowFocus` **and** `refetchOnReconnect` so two refetch paths don't
race; both would otherwise go through the load-or-generate function and could
regenerate a list that was deleted while the phone was away. If the grocery page isn't open, an event only
marks the cached list stale; opening it later fetches fresh data with no
highlight.

### Diff, highlight, toast

- `diffGroceryList(prev, next)` — a pure function returning added, removed,
  checked-state-changed, and quantity-changed items.
- **Highlight:** added and changed rows get a highlight that fades over about
  2 s. Under `prefers-reduced-motion` it is a static outline instead.
- **Toast:** "Milk added", "Milk removed", or "3 items added" when several
  land together. Check-offs get the highlight only, not a toast, since two
  people shopping would otherwise generate a constant stream of them. There
  is no toast component today, so this adds a small `Toast` using an
  `aria-live="polite"` region.
- Mid-action updates: local form state (add-item, unit-conflict form)
  survives re-renders; an ambiguity another member already resolved simply
  disappears.
- **Known imperfection:** if your own edit's refetch and a remote refetch
  overlap, your own change can occasionally get a stray highlight. The list
  itself is never wrong; removing this would take bookkeeping disproportionate
  to a cosmetic glitch.

## Error handling

Live sync is an enhancement; its failure must never break the list.

- Stream and ticket failures are silent (`console.warn`), with capped
  jittered backoff. The app then behaves as it does today, with pull-to-refresh
  as the fallback.
- `Publish` cannot fail a request: it is non-blocking and returns no error.
- A backend restart (every deploy) drops all streams. Clients reconnect and
  catch up through the same path as a phone waking from sleep.

## Scaling

Estimates, not measurements from gizmo.

- **Connections:** one goroutine plus a few KB per open stream, and no
  database connection is held (the hub is in-memory; connect does one
  household lookup). Even 10,000 streams would be tens of MB.
- **Heartbeat:** one ~20-byte write per stream every 25 s — 1,000 streams is
  about 40 writes/s. It is not a latency risk. A slow or dead client blocks
  only its own goroutine, and the per-write deadline drops it.
- **Fan-out is bounded:** households have at most two members, so a change
  causes at most one extra list refetch.
- **The real spike is reconnection**, not heartbeats: a backend restart
  makes every client reconnect at once (ticket `POST`, stream `GET`, catch-up
  refetch). Jittered backoff spreads it out.
- **First real limits:** file descriptors and memory on the machine (Go raises
  its own soft `RLIMIT_NOFILE` to the hard limit at startup; check Caddy's and
  cloudflared's), not the heartbeat.
- **Hard ceiling:** one backend instance. With two, a mutation handled by
  instance A can't reach a stream held by instance B. The fix, when needed, is
  Postgres `LISTEN/NOTIFY` behind the hub's `Publish`. Deliberately not built
  now.
- **Battery:** the 25 s heartbeat only runs while a stream is open, i.e. while
  the app is in the foreground; backgrounded tabs are suspended.

## Testing

- **Hub:** coalescing, household isolation, cancel, `DisconnectUser`.
- **Tickets:** single-use, expiry.
- **Stream handler (`httptest`):** 401 on a bad or spent ticket; receives an
  event when another member of the same household mutates; receives nothing
  from a different household; `origin` propagates; heartbeat and max lifetime
  use injectable durations so tests don't wait.
- **Publish points:** a fake `Notifier` verifies each grocery mutation
  publishes after commit (and `DeleteList` publishes `deleted`), and that
  `Accept`/`Leave` disconnect the user.
- **`diffGroceryList`:** pure unit tests.
- **Hook:** a fake `EventSource` (jsdom has none) covering reconnect with a
  fresh ticket, jittered backoff, the watchdog, ignoring own origin, catch-up
  on open and on visibility, and 404-on-ticket stops retrying.
- **Grocery page:** a remote event produces highlight and toast; an own echo
  produces neither; `deleted` (and a 404 during refresh) navigates to
  `/planner` and does **not** call `generateGroceryList`; a second invalidate
  cancels the in-flight refetch.
- **Manual (add to `docs/manual-test-checklist.md`):** both Android phones —
  repeat the side-by-side add and check/uncheck test with both lists open;
  then background one phone, change the list from the other, and bring the
  first back to the foreground; delete the list from one phone while the
  other has it open.

## Rollout

- No migration, no schema change, no feature flag.
- Deploy the backend before the frontend so the endpoints exist before any
  client calls them.
- After deploying, verify the real path through Cloudflare Tunnel and Caddy:
  `curl -N` the stream; events must arrive immediately and the connection
  must survive well past two minutes on heartbeats alone. Caddy's
  `encode zstd gzip` on `:8082` may buffer an event stream; if it does,
  exclude `/api/v1/events` from `encode` or add `flush_interval -1` on that
  `reverse_proxy` (gizmo Caddyfile; deploy config is local and gitignored).

## Suggested commit units

Matching the commit-per-FR preference: (1) hub, ticket store, and stream
endpoint; (2) publish from grocery mutations, including the `deleted` event
and the CORS header; (3) disconnect on household change; (4) frontend hook
and client id; (5) diff, highlight, toast, and deleted handling.

## Follow-ups (not in v1)

Planner and recipe events on the same channel; toast attribution (needs the
color-coded identity work); presence (would justify revisiting WebSocket);
`LISTEN/NOTIFY` fan-out if the backend ever runs multiple instances; an
optional "live updates paused" indicator if silent failures prove confusing.
