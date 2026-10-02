# Decisions

The reasons behind how Tablewise works. Contract and data rules are in `api-contract.md` and `db-schema.md`; this log holds everything else. Each entry states the decision, why, and the feature it applies to.

## Auth and accounts

### Account deletion depends on invite lock order and tolerates three races

Two partners deleting at the same moment avoid a deadlock only because their accepted invite row survives and both take the invite row locks first, in id order. Any future invite-cleanup job must not silently change that. Two other races are accepted because they fail safe: members of a former household who receive plans or recipes in the hand-off are not locked, so deleting one of them concurrently makes the transaction fail on a foreign key, roll back and be retried; and sending an invite takes no locks, so an invite racing a delete can make one side fail on a foreign key without affecting any data.

Applies to: deleting an account.

### Deleting an account while the partner leaves ends in one of two consistent states

If the delete wins, it hands the shared plans and recipes to the partner, then the partner's leave moves them to a fresh household, and the shared household stays behind with no members (leaving always gives the leaver a fresh household). If the leave wins, the delete sees the person alone and removes the shared household with everything in it. Both are correct, and the race test forces each by holding the partner's membership lock and queueing the two operations behind it.

Applies to: deleting an account and leaving a household.

### Tokens are HS256 only and must carry an expiry

Only HS256 is ever issued, and verification rejects any other method. A token must also carry an expiry, because the JWT library otherwise accepts a signed token with none, and such a token would never lapse.

Applies to: access token verification.

### Handlers re-check the caller id even behind the auth middleware

Every authenticated route is wrapped by the auth middleware, which sets the caller id before the handler runs and returns its own 401 otherwise. Handlers still read the id through a helper that answers 401 when it is missing. This is a defensive second check, not the main enforcement, so a handler can never proceed without an id.

Applies to: every authenticated handler.

### Accepting an invite takes its locks in a fixed order and re-checks everything

Accept locks the invite row, the invitee's membership row and the target household row, in that order, so concurrent accepts serialize: a second accept of the same invite finds it no longer pending, and two different invitees cannot both take the last seat. Everything is re-checked under those locks, because an invite can outlive the circumstances it was sent in (the inviter may have moved to another household since). Account deletion takes its locks in the same order for the same reason.

Applies to: household invites.

### Leaving a household voids the invites the person sent from it

Pending invites a person sent name the household they are leaving, and they can no longer speak for it, so leaving cancels them.

Applies to: leaving a household.

### Local development needs credentialed CORS that allows PATCH and X-Client-Id

The Vite dev server and the Go API run on different ports, which a browser treats as different origins, so the API allows the configured frontend origin to send cookies cross-origin. The allowed methods must include PATCH (the grocery item checkbox) and the allowed headers must include `X-Client-Id` (sent on every request for live-sync origin tagging). Leaving either out breaks those calls in every browser while curl and server-to-server callers, which do not enforce CORS, would never notice, which is why the CORS test asserts both.

Applies to: running the frontend against a local API.

### The access token lives in memory only

The access token is never put in localStorage. What survives a page reload is the httpOnly refresh cookie, and on load the app restores the in-memory token by calling refresh. Refresh returns only a new access token and not the person's profile, so after a reload the person is known to be signed in but their email is not known; it is present only after signing up or logging in in that tab.

Applies to: the signed-in session in the browser.

### Deleting an account treats a missing account as done

Deleting an account ends every session for it on the server, so unlike logging out there is nothing to tell the server afterwards. A rejected call (a wrong password) propagates and leaves the session untouched. A 404 means a first attempt already deleted the account and only its response was lost, so the retry counts as success.

Applies to: deleting an account from Settings.

## Recipes

### A URL import extracts what it can and never blocks on the rest

Real-world recipe pages have nothing closer to a structured meal type than a free-form category, ingredient lines are free text, and instructions can be nested in sections. So the import guesses meal types from the category, splits each ingredient line into quantity, unit and name with a lightweight heuristic (not a general recipe-text parser, which is a separate and larger effort, see `docs/roadmap.md`), and does not unpack nested instruction sections. The result is an ordinary recipe the person owns and can fix through the normal edit flow, which is why a rough import is acceptable.

Applies to: importing a recipe from a URL.

### An unknown unit is created as a count unit

Cooking vocabulary is open-ended (slice, clove, can, stick, sprig), and requiring every term to be seeded meant recipe entry kept failing on the next uncommon word (BUG-5 in `docs/bugs.md`). An unrecognized unit is therefore created on the fly as a count unit with a conversion factor of 1, the same way an unrecognized ingredient name creates an ingredient. A name alone says nothing about conversion, and count units never take part in volume and weight merging, so if one later needs to merge across types, a density can be set through the grocery list's unit-conflict resolution. Two requests creating the same new unit at once resolve to one row.

Applies to: creating and editing recipes.

### The recipe list loads ingredients in one follow-up query

The list fetches its ingredients with a single query keyed on the returned recipe ids, not one query per recipe, so the cost does not grow with the size of the library.

Applies to: listing recipes.

### A URL import saves the recipe straight away

The backend fetches the page itself, extracts the recipe and creates it (201) with no separate review step. The returned recipe is already saved and, like any owned recipe, can be fixed through the normal edit flow. A 422 carries one of two fixed messages the backend chooses (the page could not be fetched, or no recipe was found on it), so it is safe to show to the person as it is.

Applies to: importing a recipe from a URL.

## Planner

### Household members share one plan per week

There is one plan row per household per week. Every person belongs to exactly one household (solo until they accept an invite), so plans are looked up and written through the household and not the person. Whichever member asks for a week first creates it, and every other member sees the same plan.

Applies to: the weekly planner.

### Moving a slot is separate from changing its servings

Dragging a placed recipe to another cell is a different action from adjusting a serving size, so they are two operations: neither caller has to pass fields it is not changing, and a move does not mean removing the recipe and adding it again.

Applies to: the planner grid.

### Resetting a week clears its slots and keeps the plan

The "start over" action deletes every slot but keeps the plan row, so its id and week stay stable for anything that references it. A grocery list is the main case, and its next regenerate sees an empty plan and clears or detaches its lines under the normal regenerate rules, so nothing special is needed for it.

Applies to: resetting a week in the planner.

### Weeks are calendar dates in UTC, not moments in time

A week is a calendar concept: day 0 is Sunday, matching the backend's day of week, and it must not drift with the viewer's timezone. Every date helper therefore works on UTC calendar fields and never on local time.

Applies to: the planner and its day labels.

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

### A remote refresh treats a missing list as deleted, and the newest response wins

One path brings the on-screen list up to date after a remote change, a reconnect or the app returning to the foreground. It is a plain read: generating a missing or stale list is the page's separate, explicit job and is never folded into a read. Here a 404 therefore means "deleted" and not "not generated yet", since treating it as the latter would resurrect a list someone just deleted. When a newer refresh starts while an older one is in flight, the older response is discarded so it can never overwrite a newer one.

Applies to: live updates of the grocery list.

## Live sync

### Publishing a live event never fails the change that caused it

Events are published only after the change has committed, and best effort: a publish failure, or a caller that already gave up, must not fail the request. The publish context is detached from cancellation but keeps its values, so the client origin tag still reaches the event. The household and plan an event is addressed to are resolved before a deleted list's row is gone.

Applies to: every grocery list change.

### The event stream sets its own write deadline, not a server-wide timeout

The server sets no write timeout, because a stream is a response that stays open for minutes. Without a limit a dead phone could hold a goroutine forever, so each write to a stream carries its own short deadline. Not every response writer supports deadlines, so failing to set one is not fatal: the write still reports real errors. At shutdown, open streams never finish on their own, so a shutdown that ends in a timeout is expected and not logged as a failure.

Applies to: the household event stream and server shutdown.

### Middleware in front of the event stream must not wrap the response writer

The origin middleware and the panic-recovery middleware pass the response writer through untouched, because wrapping it would hide its flusher and streaming handlers further down could no longer flush events to the client. Recovery turns a handler panic into a logged 500 JSON response, since otherwise the server drops the connection with no body and the client sees a network failure.

Applies to: the request middleware chain.

### The browser's own EventSource reconnect is not used

EventSource retries the same URL, whose single-use ticket is already spent, gets a 401 and gives up. So every error closes the stream and reopens it with a fresh ticket, with exponential backoff from 1 second to a 30 second cap and jitter between half and full. The hook owns the ticket, the stream, reconnecting, the watchdog and dispatch, and knows nothing about the grocery list itself.

Applies to: the household event stream in the browser.

### A tab ignores the echo of its own edits

Each browser tab sends a client id with every request, and the server echoes it on the events a request causes. A tab skips an event carrying its own id because its own mutation already refetched. The id uses `crypto.randomUUID` when available and falls back to a generated one, because that function needs a secure context (https or localhost) and plain-http LAN development would otherwise break every request.

Applies to: live updates of the grocery list.

### Live sync is an enhancement and fails quietly

Where there is no EventSource (jsdom, very old browsers) the hook simply does not run, and when the backend has no live sync it stops asking and does not keep retrying. Reopening the stream is also a second catch-up trigger, in case the operating system never fires a focus event when the app resumes.

Applies to: the household event stream in the browser.

## Ingredient identity

### Grocery matching uses the canonical ingredient name, not a recipe's line text

A recipe that says "butter, melted" still puts "butter" on the list: grocery lines are matched on the canonical `ingredients.name`, and the recipe's own wording is display text only.

Applies to: grocery list generation.

### Identity work is queued only after a recipe save commits

Newly created ingredients are handed to the background judge only after the save transaction commits, so the judge never sees an ingredient from a save that rolled back. Without a queue configured, queuing does nothing.

Applies to: saving or importing a recipe.

### The judge's token budget leaves room for the model's own thinking

A full 40-pair batch needs real headroom: the model spends part of its output budget on its own thinking before it answers, and a reply cut off by the limit fails to parse as JSON, which looks the same as a malformed reply and silently loses the whole batch. The budget is 16000 tokens, and the call logs when the stop reason confirms a truncation, so a batch that still runs out can be diagnosed.

Applies to: calls to the judge.

### A rules verdict outranks a judge verdict

Rules are deterministic, so a stored rules verdict is never overwritten by the judge. A judge verdict can be replaced, which is how re-judging with a newer prompt version or model works, and a row from any non-rules source is replaced when the rules reach the same pair.

Applies to: storing identity verdicts.

### The identity backfill reads the whole catalogue before it writes

The backfill loads every ingredient first so that no result set is still open when the inserts run. A database connection cannot execute a write while a query's rows are open on it.

Applies to: the identity backfill command.

## UI and loading

### Fetched data stays fresh for 30 seconds

Queries use a 30 second stale time instead of React Query's default of zero, which would refetch on every remount or window focus. Mutations still invalidate exactly the queries they change, and invalidation forces a refetch whatever the stale time, so freshness after a write does not depend on the timer; the timer only avoids redundant refetches of data nobody touched (recipes, units) after an incidental remount. A query can override it for its own reason, as the grocery list page does by turning off window-focus and reconnect refetching.

Applies to: every page that reads from the API.

### Ingredient lines are formatted for reading, not stored that way

Grocery merge math (density conversion, base-unit sums) produces float noise such as 430.19399999999996, so quantities are rounded for display only and the stored or summed value is untouched. The count units "piece" and "each" are dropped from the line ("6 large eggs", not "6 piece large eggs"). Units are pluralized with a small suffix rule and not by adding an s, because unit names are not all plain words: one that already ends in s ("tbls", "cloves", "lbs") is left alone, one ending in x, z, ch or sh gets "es", and the rest get "s", only at the end of a multi-word name. The cost is that "glass" stays "glass".

Applies to: recipe and grocery list ingredient lines.

### The landing page sits outside the app shell

The landing page has its own header and footer, so it sits outside the app shell with its dark navigation and authenticated links, which would make no sense for a logged-out visitor. The same holds while the session check runs: the shell's header is painted only on app routes, not on the landing page.

Applies to: the landing page and its loading state.

### Recipe form routes are siblings of the recipes layout

The new and edit recipe routes are siblings of the recipes layout route, not children of it, so a path like `/recipes/new` is never treated as an id match inside the recipe list layout and detail pane. A route-shape test reproduces the real nesting without the auth and layout chrome, which would otherwise need a live refresh call just to render.

Applies to: recipe routing.

## Testing

### The grocery generation timing test allows twice the performance target

Generating a list for a full week of about 15 to 20 recipes should take under 1 second (NFR1). The test fails only at 2 seconds, so a slow or loaded runner does not turn a performance margin into flakiness, and it logs the elapsed time every run so a real regression toward the target stays visible.

Applies to: the grocery list generation load test.

### Database tests run against the dev database and leave nothing behind

Recipe, plan, grocery and identity behavior is tested end to end against the real schema (constraints, unique names, cascades) in the shared dev database, not mocked. Tests therefore either run inside a transaction that is rolled back, or register cleanup for what they create, in reverse order of creation because cleanups run last-in first-out and several foreign keys restrict deletion (recipe lines to units, plan slots to recipes). A test that must delete a row held by such a key clears the referencing rows first, because the delete would otherwise fail silently and leak the row. Assertions about shared data (such as starter recipes) check membership, not exact counts, since the dev database also holds real rows. Fixtures live at the same depth under `backend/internal/`, so they reach the repo-root `.env` the same way.

Applies to: every backend package test that uses the database.

### Import tests reach a local server through a test-only importer

The production importer always blocks loopback and private addresses. Tests that point it at a local test server use a test-only variant that allows them, which production wiring never uses, and one test exercises the production importer against an unreachable port to cover the same failure path without the override.

Applies to: recipe import tests.

### Race tests order operations by watching the database's own lock queue

A race test holds a row lock, starts the first operation, waits until the database reports a backend blocked behind that lock (`pg_blocking_pids`), starts the second, waits for a second blocked backend, then releases the lock. Postgres grants a row lock to waiters in queue order, so the order is forced and not left to timing. Counting only backends blocked behind the test's own transactions keeps the result independent of unrelated lock waiters from other tests and packages in the shared database. The release is registered as cleanup after the row cleanup, so it runs first (last-in first-out) on every exit path, including a fatal in a wait loop, before any delete runs.

Applies to: concurrency tests for invites and account deletion.

### Frontend tests run in jsdom with explicit setup

jsdom has no `matchMedia` and no `EventSource`. The media-query hook defaults to false when `matchMedia` is missing, so desktop-oriented tests pass without mocking it, and live sync does not run. Vitest globals stay off in favor of explicit imports, so cleanup after each test is registered explicitly. Each test tree gets its own retry-free query client, so tests neither share cached data nor wait out default retries. A confirmation dialog's button is found through a helper scoped to the open dialog, because the page behind it often has a button with the same label.

Applies to: every frontend test.

### Brand palette contrast is asserted by a test

Real foreground and background pairings from the stylesheets are checked against the WCAG 2.1 AA ratios (4.5 for normal text) with the actual formula, so a palette change that quietly drops a pairing below AA fails `npm test` instead of relying on someone eyeballing it. The palette and its accessibility rationale are in `docs/brand/brand-guide.md`.

Applies to: the brand colors.
