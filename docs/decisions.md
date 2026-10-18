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

### Opening the app without a connection keeps a signed-in person signed in

The boot refresh can fail for two different reasons: the server says the session is invalid (a 401 or 403), or the server could not be reached or answered with an error status. Only the first means the person is signed out. Treating both as signed out sent someone who opened the app in a dead zone to the login screen, with a perfectly good session.

The refresh cookie is httpOnly, so the page cannot tell whether one exists. The browser therefore keeps a plain flag in localStorage, set on a successful refresh, login or signup and cleared on logout, on deleting the account and when the server rejects the session. It holds no token or identity, so it does not weaken the rule above that the access token stays in memory. When the boot refresh fails for any reason other than a rejection and the flag is set, the person stays signed in and their pages show their own errors until the connection returns, at which point the next request refreshes the token as usual. Without the flag, a failed refresh means signed out, as it always did, so a first-time visitor on a bad connection is not shown pages they have no session for. If localStorage is unavailable the flag reads as unset and the behaviour is the old one.

Applies to: the boot refresh in the auth provider.

### Deleting an account treats a missing account as done

Deleting an account ends every session for it on the server, so unlike logging out there is nothing to tell the server afterwards. A rejected call (a wrong password) propagates and leaves the session untouched. A 404 means a first attempt already deleted the account and only its response was lost, so the retry counts as success.

Applies to: deleting an account from Settings.

### Every person has a household from the start

A trigger gives every new user a solo household and a membership row when the user is created, so every user has exactly one membership and resolving their household never fails for a real user. The migration that introduced households gave every user who already existed a solo household too, since the trigger only fires for future inserts.

Applies to: household resolution.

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

### The recipe form runs on a page and in a modal, and imports only when creating

The form was extracted from its page so the planner's "add recipe" flow can run it in a modal, and neither caller navigates on its own: both just get the saved recipe back. Import from a URL exists only when creating, because an import creates the recipe directly, so there is no "import into an existing recipe" case. The form fills itself from the loaded recipe exactly once per recipe id and not on every change to the query result, because a refetch that finds the recipe genuinely changed remotely (a household member edited it) would otherwise overwrite what the person is typing. It is keyed by recipe id and not "once ever", so moving the same instance from one recipe to another still loads the new one.

Applies to: creating and editing recipes.

### Ingredient suggestions need an explicit confirmation

Typing an ingredient name searches existing ingredients after a short debounce, and offers a choice to use a match or keep typing. It is not a silent autocomplete. Confirming locks in the ingredient id (the server reuses that row), and editing the name afterwards un-confirms it because the typed text no longer matches what was confirmed. A line can also arrive already carrying an id when the edit form loads a saved recipe; the id is kept so saving does not re-resolve the line by its text, and the "using existing ingredient" note appears only for a link made in this session. The search is keyed by the debounced name, so a slower response to an abandoned search lands in a cache entry the current render never reads and cannot override what is showing, and suggestions are cleared outright once a line is locked or dismissed.

Applies to: entering ingredients in the recipe form.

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

### Dragging has a keyboard path, and cell drags carry their own type

Native drag and drop has no keyboard equivalent, so recipe cards can also be selected by click or Enter, and a slot cell's Add button then assigns the selected recipe without a mouse. The Add button renders only once a recipe is selected: a disabled but visible button was never reachable by Tab anyway, and hiding it stops every empty cell from showing a "not-allowed" cursor to a mouse user who has selected nothing. The drag payload is just the recipe id as plain text, enough for a same-origin same-page drag. Dragging an already-placed slot uses a different drag type from a fresh assignment, so a cell can tell "move me here" from "assign a new recipe here" without inspecting drag state. A cell can hold any number of recipes because plan slots are not unique per day and meal, which is what lets a day's snack cell hold several without special-casing "snack".

Applies to: the planner grid and the recipe picker.

### On a phone the planner is stacked days with sheets

The desktop table does not fit a phone, so the week becomes seven stacked day sections. Tapping "+ Add" on a slot opens a bottom sheet scoped to exactly that slot with a search and pick list, and tapping a recipe assigns it and closes the sheet, with no drag and no separate "select a recipe first" step. Moving a placed recipe works the same way: its Move button opens a sheet showing the whole week as a day-by-meal grid to tap a destination in, with short day labels because the full name does not fit a row on a phone (the label is also what a screen reader reads). Each cell shows how many recipes are already there, and the recipe's own cell is disabled because moving it there is a no-op. Rows are at least 2.5rem tall because the row is what is tapped, not a small icon. The phone's sheet can put the recipe well out of view, so a move is confirmed with a toast, but only once the server has accepted it.

Applies to: the mobile planner.

### Leftovers can only come from other recipes planned this week

A leftovers slot lists the recipes already planned elsewhere this week, deduplicated by recipe id, as a plain tap-to-pick list with no search, since it is short by nature (this week's meals, not the library). Leftovers slots are excluded from that list, so a leftovers slot can never be the source of another. The same list is used inline on desktop and inside a bottom sheet on mobile so "assign a leftovers slot" behaves the same on both.

Applies to: leftovers slots in the planner.

### Servings are edited in a local buffer and committed on blur

A plain input wired to server data with an API call per keystroke races: while the request and the parent's reload are in flight the displayed value does not yet reflect what was typed, so fast typing produces garbled values. Edits are buffered locally and committed, with the value re-synced from the prop, on blur.

Applies to: the servings field on desktop and mobile.

### On desktop the planner pins the page to the window height

On desktop the layout pins the page to the window height, so the recipe list and the week grid scroll inside their own panels and the page itself does not. The planner page is a column that fills the space the layout leaves it; its heading, toolbar and messages keep their height and the panels take the rest, in one row exactly as tall as the remaining space so both panels stop there and scroll. The recipe picker fills its grid cell and only its list scrolls. The layout and the planner switch to this arrangement at the same breakpoint (769px) and must be kept in step.

Applies to: the planner on desktop.

### Recipes in a list week have no day or meal

A week planned as a list holds recipes with no day and no meal, so `plan_slots.day_of_week` and `meal_type` are nullable together: both set (a grid week) or both null (a list week). The database enforces the pairing and the server enforces which one a week accepts, because the check needs the week's mode and a column constraint cannot see another table. A list week also refuses leftover slots and moves, since both depend on a position that does not exist there. A request that gives a day without a meal, or a meal without a day, is rejected instead of guessing, because a missing day used to mean Sunday.

Grocery generation and the staleness fingerprint need no change: they never read the day or the meal, so a list week produces its list exactly as a grid week does.

Applies to: adding, moving and reading plan slots.

### A week's mode locks once it has recipes, or a grocery list built from recipes

A week never mixes grid and list recipes, and the way to keep that true is to refuse a mode change while the week has anything in it that came from its recipes: slots, or grocery list items that were built from recipes (the rows that are not manual). Such a list counts because one left behind from the old mode would be merged into the new one when regenerated, leaving items from recipes that are gone; deleting a list is already the documented way to start over. The server treats a week with recipe-built items but no recipes, which is what Reset plan leaves, as locked too.

A list with no recipe-built items does not lock the week. Opening the grocery list of an empty week creates one, and an empty list, or one holding only manual items, has nothing from the old mode to merge into the new one. Switching such a week changes the mode and keeps the list, manual items included. When the week is planned later the list is stale against the empty-plan fingerprint and fills itself in, as it already does for a list made on an empty week.

Unlocking is one request that clears the recipes and the list and changes the mode together, so the person confirms once and a household member adding a recipe at the same moment cannot leave the week half cleared. The change takes the week's row lock exclusively and adding a recipe takes it shared, so the two serialize: an add that commits first makes the change report that the week is not empty, and a change that commits first makes the add fail because its recipe no longer matches the mode. Deleting the list publishes the same live-sync event as deleting it from the grocery page, so the other phone drops its cached copy. The page that made the switch drops its own cached copy of the list directly, because a client ignores the events it caused, and without that it would keep showing the deleted list for the rest of the cache's freshness window.

Applies to: changing a week's planning mode.

### Several recipes are added to a list week in one request

On a phone the picker lets a person tick several recipes and add them together, so the server has one call for it, `POST /plans/:id/recipes`, and not a client loop over the single-slot call. The batch is all or nothing in one transaction: a loop that failed on the third of five recipes would leave two on the list and a message that does not say which. The server also numbers the new slots, one after the week's highest order in the order given, under an exclusive lock on the week, because a client working from the plan it loaded would give every slot of the batch the same order, and two batches at once would collide. The lock is exclusive where a single add takes a shared one, so two batches cannot both read the same highest order. The request is limited to 50 recipes, and a recipe given twice becomes two slots, as two single adds of it would. The route serves list weeks only; a grid week needs a day and a meal for each recipe, which a plain list of ids cannot carry.

The phone's picker is a multi-select: tapping a recipe ticks or unticks it, and one Add button, counting the selection, sends them all in the order they were ticked. The picker closes only once the server has accepted the batch, so a failure keeps the picker open with the selection for another try, and closing it without adding forgets the selection. The Add button is disabled while a request is in flight so a double tap cannot add the recipes twice. Dragging a recipe and the desktop Add button use the same endpoint with a list of one, so a list week has one way of adding. The grid's slot picker stays single-pick, since a grid slot holds one recipe.

Applies to: adding recipes to a list week.

### The preferred planning style is per person and applies when a week is created

A week is created the first time anyone opens it, and it takes the mode from the person who opened it, read from their `preferred_plan_mode`. Changing the preference later never touches a week that exists, and a household member who opens a week the other member created gets that week's mode whatever they prefer. The preference is per person and not per household because people in one household can plan differently; the cost is that the first to open a new week decides it, which is cheap to fix because either member can change the mode while the week is empty.

The setting says this in its hint, because changing it and then opening a week that already exists shows no change, which reads as the setting being disconnected.

Applies to: creating a week, and the planning style setting.

### The planner shows one view at a time, chosen by a switch in the plan panel's header

The Grid and List control is one two-position switch in the header of the plan panel, with the recipe count and the lock reason beside it. It reads as a single input and sits on the thing it changes, which two tabs above the page did not. The switch shows the week's mode, which is stored on the week, so it stays where it was left across visits and devices. Only one view is rendered. In an empty week using the switch changes the mode at once. In a locked week the switch is disabled and shows a lock, the header says which thing locks the week (recipes, or a grocery list built from recipes on a week with none) and offers one **Switch to List…** (or Grid) button. That button opens a confirmation that lists what will be removed, the recipes with their count and the grocery list including items the person added, because switching removes the recipes and deletes the grocery list. Reset plan in the toolbar stays the gentle action: it removes the recipes and keeps the grocery list and its manual items, and the switch is the only action that also deletes the list. If the server refuses because someone added something meanwhile, the page says so, reloads the week and leaves the mode alone. Placing a recipe or a leftover, or adding one to the list, that the server refuses because the week's mode changed on the other phone also reloads the week, so the page then shows the new mode instead of repeating the same failure. The switch and the view appear only once the week has loaded, so a list week never flashes the grid first and a locked week never shows an enabled switch for a moment.

Both views share one parent layout. On a desktop the recipe list stays on the left, at the same size and filling the height of the window, in both modes, and recipes are added the same way: drag one onto the plan, or select it and use the Add button. In a list week the whole list area is the drop target, and a recipe goes after the last one. Its slot order is one above the highest existing order and not the count of recipes, so removing a recipe from the middle and adding another never reuses an order. On a phone there is no recipe list, so the list view has an Add recipe button that opens the picker the planner already uses for adding a recipe.

Applies to: the planner page.

### The planner's week lives in the URL

The week being planned is the `week` query parameter of the planner page, not component state. Opening the grocery list for a week and coming back, reloading, and sharing the address all land on the same week, where before each of them dropped the person back on the current week. A value that is not a real calendar date is ignored and a date in the middle of a week is moved back to that week's Sunday, because a week is identified by its Sunday and the server would otherwise create a plan for a date that is not a week start. Changing weeks replaces the history entry instead of adding one, so the back button leaves the planner and does not step through every week visited. The planner's link to the grocery list carries the week, and the grocery page uses it for its way back to the planner, including after the list is deleted.

Applies to: the planner page and the grocery list page's way back.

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

### Checking an item off shows at once and is confirmed afterwards

The list is used in a shop, often on a weak connection, and waiting for the server before the box flipped made every tick take two round trips (the change, then a reload of the whole list): about half a second on a slow mobile connection and a second on a poor one, against a few milliseconds locally where it was never noticed. The box now flips the moment it is tapped, and the request follows in the background.

When the server answers, its version of that one item replaces the local one, so a server-computed field such as the changed-quantity flag is correct, and the list is not reloaded. When the request fails, only that item's checked state is put back, not a snapshot of the whole list, so a remote change that arrived in the meantime is not undone, and the usual error is shown. The list is then reloaded once, because a request that failed by timing out may still have reached the server and the screen should show whichever state is true.

A reload that was already in flight is cancelled when the tap happens, so it cannot put the old state back over the new one. The known gap is a live-sync refresh requested before the tap that answers after the server's reply; it would briefly show the old state until the next refresh. Two quick taps on the same item can also flicker, because each decides its direction from what is on screen. Both are rare and neither loses data.

Only checking off works this way. Removing an item, adding one and generating a list still wait for the server, because a wrong guess there costs more than a box snapping back.

Applies to: checking and un-checking grocery list items.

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

### Reading a grocery list never generates one

Loading the list page is a plain read. A missing list (404) triggers an explicit generate, and an existing list flagged for automatic regeneration is regenerated once, so a refetch or cache invalidation can never create a list by accident. Window-focus and reconnect refetching are therefore turned off for this query: live sync's catch-up (stream reopened, page visible) owns those triggers, and left on they could regenerate a list that was deleted while a phone was away.

Applies to: the grocery list page.

### An automatic regenerate fails silently, and a missing list is generated once per plan

Filling in a list made while the plan was empty is a separate automatic action from the Regenerate and Update buttons, because a failure there is silent by design: the stale list stays on screen with its "plan changed" banner and no error appears (only a person-initiated regenerate reports one). A failure filling in a missing list is shown by the "not generated yet" screen and is not also reported as an error banner, which would not get cleared if a list later appeared another way, such as a live-sync update. The automatic generate runs once per plan id, so a later re-render does not retrigger it, and it fires again if the route's plan id changes.

Applies to: the grocery list page.

### Ambiguity and unit-conflict fetches are best-effort

Fetching ambiguities and unit conflicts is independent of whether the list loaded, and a failure there must never be read as "the list does not exist". Doing so used to bounce the person back to a "not generated" screen whenever either secondary fetch failed after an otherwise successful load or resolve.

Applies to: the grocery list page.

### After a delete the page drops the list's cached data and stops reading it

Once the list is deleted the page navigates away, since staying would let the load-or-generate path regenerate a fresh list immediately and defeat the delete. It also removes everything cached for the deleted list and switches its read off first, so clearing the cache while the page is still on screen cannot trigger a refetch of the list just deleted. Without this the cached copy stays fresh for 30 seconds, so going straight back would show the deleted list with no 404 to trigger a regenerate, and every action on it would hit an id that no longer exists.

Applies to: deleting a grocery list.

### The page tolerates an API that has not been deployed with automatic merging

A response without an `autoMerges` field is treated as an empty list, so the web app keeps working when it is deployed before the API that sends it.

Applies to: the grocery list page.

### A regenerate reflects edits made to a recipe after it was planned

Generation joins the recipes' ingredient lines live and does not snapshot them when a recipe is assigned to a slot. Editing a recipe that is already on a week's plan therefore shows up on the next generate or regenerate, just as a change to a slot's servings does.

Applies to: grocery list generation.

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

Each browser tab sends a client id with every request, and the server echoes it on the events a request causes. A tab skips an event carrying its own id because its own mutation already brought the page up to date, by refetching or by applying the server's reply. The id uses `crypto.randomUUID` when available and falls back to a generated one, because that function needs a secure context (https or localhost) and plain-http LAN development would otherwise break every request.

Applies to: live updates of the grocery list.

### Live sync is an enhancement and fails quietly

Where there is no EventSource (jsdom, very old browsers) the hook simply does not run, and when the backend has no live sync it stops asking and does not keep retrying. Reopening the stream is also a second catch-up trigger, in case the operating system never fires a focus event when the app resumes.

Applies to: the household event stream in the browser.

### A deleted list leaves the cache only once no page observes it

A list deleted elsewhere has a stale cached copy for everyone, so it is dropped as soon as that is safe. Removing a query that a mounted page still observes would make the page's next render recreate and refetch it through its load-or-generate function, which would regenerate the list that was just deleted. So the removal waits until after the next navigation has committed, when a page that was left has unmounted. Only the person looking at the deleted list is told about it, since on any other screen it would be noise. Whether a plan's page is open is judged when the deletion is handled and not when the event arrived, because a refresh can resolve long after the person moved on, and leaving the list makes any later deleted signal for it a no-op.

Applies to: live updates when a grocery list is deleted.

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

### Destructive actions use an in-app confirmation that names the action

The native `window.confirm` looks like the browser's and not the app's, and on a phone PWA it cannot be styled or explain what will be lost, so destructive actions use an in-app dialog. Its button names the action ("Delete list", "Clear plan"), not "OK". Escape, the backdrop and the close button all cancel, and focus starts on Cancel so a stray Enter or tap-through cannot destroy anything. The delete-account dialog says whether the shared plans, lists and recipes pass to a partner or are deleted with the account, so nobody is surprised, and it is mounted only while open so the password field starts empty every time. While a delete is in flight, closing the dialog (X, Escape, backdrop) is ignored so it cannot hide the request.

Applies to: confirmations for deleting a list, clearing a plan and deleting an account.

### The modal renders in a portal, and the dialog components are generic

The modal and the bottom sheet (its mobile counterpart) have no planner-specific knowledge, so any "do this in a dialog" or "pick something in a sheet" flow can reuse them. A modal is rendered into the document body and not in place, because a caller with `position: sticky` on its root (the recipe picker, for its sidebar) creates a stacking context that traps a fixed descendant, and a later sibling such as the planner grid then paints over the whole modal whatever its z-index. Portaling sidesteps that whole class of bug, and a test asserts the backdrop is a direct child of the body. A narrow variant suits short prompts and the default suits forms.

Applies to: dialogs and sheets.

### Loaders are decorative and screen readers get a hidden status text

The oven, the flames, the steam dots and the skeletons are decorative. Each loader keeps a status region with hidden "Loading…" text for assistive technology and hides the animation from it. The toast's live region is always mounted, because screen readers announce only text that changes inside a region that already existed.

Applies to: loading states and toasts.

### A signed-in visitor on the landing page goes straight to recipes

The landing page is the public marketing page for a logged-out visitor. A returning signed-in person should not see a sales pitch every time they open the app, so they are sent to their recipes, as for any authenticated route. The landing page is also deliberately smaller than the concept mock: no "How it Works", "Pricing" or "Blog" sections, since those pages do not exist yet and nav links to nowhere would be worse than none.

Applies to: the landing page.

### Recipes use a master-detail layout owned by the layout route

The layout route owns the search and filter state and the list query, and renders a desktop two-pane shell (persistent sidebar and detail) or a mobile shell (drawer-toggled list and full-width detail). Selecting a recipe is real navigation to its id: the layout never unmounts across that change, only the matched child does. There is no "back to recipes" link because the list stays visible (desktop) or one tap away (mobile). The empty state's copy differs by breakpoint since the mobile list is behind a drawer toggle, and it uses the same centered column as the detail pane so the pane does not snap to a narrower layout when a recipe is selected. The detail pane is reused across ids without remounting, so its delete error and pending state are reset whenever the viewed recipe changes, or they would leak from one recipe onto the next.

Applies to: the recipes pages.

### A refetch failure never blanks content that is already on screen

A background refetch that fails keeps showing the recipe already rendered from an earlier fetch. Only a failure with no data at all (a bad id, say) shows "Recipe not found."

Applies to: the recipe detail pane.

### A later success clears an earlier error banner

Every mutation succeeds through one place, so that is also where a previously shown error is cleared. Otherwise a stale error from one failed action lingers after a later, unrelated action succeeds.

Applies to: the planner and grocery list pages.

### The oven loader is a fixed overlay under the header, painted after the header

The full-page oven is a fixed overlay over the window, so it sits in the same place wherever the router renders it (inside the app shell below the nav, or outside it on the landing page). Inside the shell the nav stays visible above it, so the page reads as loading and not blank. `index.html` paints the header and the oat background before any JavaScript runs, so there is never a blank white screen, and React replaces them on mount with the real nav in the same place; the landing page has its own header, so no app nav is painted there. The boot header and the real nav share one height value (the nav with only the brand showing is 12px padding, a 30px brand line and 12px padding). The oven is painted from the HTML as well, so a slow network shows it before any JavaScript runs. It fades in after 200 ms by a CSS animation delay alone, so a fast reload never shows it; this replaces the earlier choice to leave it out of the HTML, which flashed it on fast reloads. The React oven carries the same delay minus the time since navigation start (a negative animation delay), so it continues the HTML oven's fade instead of restarting it when React replaces it. The two drawings are kept identical by a test. Once the oven has appeared it stays for at least 550 ms (until 750 ms after navigation start), so a load that ends just after the delay doesn't flash a half-faded oven; a load that ends before 200 ms never shows it, and a longer load releases it the moment it ends, with no cap. The hold is the only JavaScript in the oven's timing, because CSS can't keep an element up after React unmounts it. It is a fixed minimum shown only when the oven was already visible, which is why it doesn't contradict the earlier rejection of a flat minimum that would slow every load.

Applies to: the loading state while the session is checked.

### Skeletons and flames fade in after a short delay

The skeletons and the flames fade in after about 150 ms, so a fast response never flashes them. A skeleton is built from placeholder blocks with the same box and column as the real content (a recipe row, the detail card) so nothing jumps when data arrives, and its shimmer is a slow oat sweep.

Applies to: loading states for lists, the detail pane, pickers and the recipe form.

### Reduced motion holds loaders still except a slow oven light

With reduced motion requested, the steam, knobs, dots, flames and shimmer hold still, and only the oven light keeps a slow fade.

Applies to: every loader.

### Derived text shades keep contrast on light backgrounds

The raw olive and moss swatches are for backgrounds and fills only. As text or a small icon on the light oat and surface backgrounds olive fails WCAG contrast (as low as 1.8:1), so a darker shade of the same hue and saturation is used wherever olive must read as text (4.5:1). Moss is the brand-guide value designed for contrast against dark walnut, so on light backgrounds two darker shades cover it: one for non-text controls (3:1) and one for text (4.5:1). The muted text color was darkened from `#7d6a5c`, which measured 4.04:1 on the page background, under the 4.5:1 minimum for normal text, because it is real body copy (recipe "Serves N" lines, empty states, hints) and not large text that gets the 3:1 bar. A contrast test guards these pairings.

Applies to: the brand color tokens.

### Scrollbars are styled once, globally

The thin scrollbar is applied globally and not per scrollable element, so every scrollbar (the page, the recipe sidebar, a modal body, any future scrolling region) looks the same without redeclaring it. Firefox inherits `scrollbar-width` and color, so setting them on the root covers every descendant, while the WebKit pseudo-elements have no inheritance and are targeted at the universal selector; they only show on elements that actually scroll.

Applies to: the whole app.

### The landing page device gets its thickness from a back layer, and its glisten pauses

The phone's thickness is a second layer with the same border radius as the phone, sharing its rotation, pushed back in depth and shifted right and down before that rotation. Because the corners match and the layer sits behind, it peeks out as a naturally curved rim; an earlier hinged side face could not follow the corner radius at all, which is what looked wrong. The light streak that sweeps across the screen runs every few seconds and then pauses, so the motion stays subtle and not continuous.

Applies to: the landing page hero.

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

jsdom has no `matchMedia` and no `EventSource`. The media-query hook defaults to false when `matchMedia` is missing, so desktop-oriented tests pass without mocking it, and live sync does not run. Vitest globals stay off in favor of explicit imports, so cleanup after each test is registered explicitly. Each test tree gets its own retry-free query client, so tests neither share cached data nor wait out default retries. A confirmation dialog's button is found through a helper scoped to the open dialog, because the page behind it often has a button with the same label. The test provider leaves focus and reconnect refetching on and the stale time at 0, so a test that needs production behavior builds its own client with the 30 second stale time. Planner tests pin only `Date` to a known Sunday and leave real timers in place, because the default week comes from the real clock and Testing Library's async polling needs real timers; they assert against a label computed by the same helper the component uses.

Applies to: every frontend test.

### Brand palette contrast is asserted by a test

Real foreground and background pairings from the stylesheets are checked against the WCAG 2.1 AA ratios (4.5 for normal text) with the actual formula, so a palette change that quietly drops a pairing below AA fails `npm test` instead of relying on someone eyeballing it. The palette and its accessibility rationale are in `docs/brand/brand-guide.md`.

Applies to: the brand colors.

### Performance is timed in two places, with budgets only on the server

Go tests in `grocery` and `plans` time generating a list and adding three recipes against the dev database and fail past a generous budget (750 ms and 250 ms), so a change that makes either slow is caught. They use three named starter recipes (shrimp pasta, taco rice, maple chicken) so a number can be compared with what a person saw on a phone. `npm run perf` in `frontend` drives the same two actions in headless Chromium at a phone size with 4x CPU slowdown and a chosen network profile (`PERF_PROFILE`: `none`, `fast4g`, `slow4g`, `weak`), and prints the time from tap to content and every API request with its start offset. It needs `PERF_EMAIL` and `PERF_PASSWORD` for a dev account, uses a far-future week (`PERF_WEEK`) and clears that week afterwards. It reports and does not assert, because browser timings vary too much between machines to fail a build on.

Applies to: performance checks of the planner and grocery list.

### Fewer sequential requests on the phone flows, with a loader only where a wait remains

Measured on a throttled phone profile, adding recipes to a list week and opening the grocery list each cost two round trips in a row, and round trips are what a weak connection makes slow. Adding recipes now merges the slots the server returned into the cached week (and marks the week locked) instead of reloading it; a failed add still reloads, so the screen settles on what the server holds. The week response carries `hasGroceryList`, and the grocery page, when the cached week for its `week` parameter says there is no list, generates straight away instead of asking for a list that would come back `404`. If that cached value is out of date the cost is a regenerate of a list that now exists, which the generate rules already make safe, and a cached `true` for a list since deleted still falls through to the old `404` path, so neither direction can show wrong data. Without a cached week the page behaves as before. The page cache is updated after a generate and after a delete so the value stays right within a session. While a list is generated the page shows the flame loader, which already waits 150 ms before appearing, and the picker's confirm button reads "Adding…" while its request is out; neither adds a minimum display time.

Applies to: adding recipes to a list week, opening the grocery list.

### Static files are cached by what their names promise, and Cloudflare must respect the origin's headers

The web server (Caddy on the home server, behind Cloudflare) sends three cache policies for the site's files. Everything under `/assets/` has a content hash in its name, so a changed file always has a new URL and gets `public, max-age=31536000, immutable`. The logo, the favicon and the icons keep fixed names, so they get one day. Everything else, including the page itself (every route falls back to it), the service worker, its register script, its workbox runtime and the manifest, gets `no-cache`, so a deploy reaches phones the next time they open the app instead of after a cache lifetime. The rules are matched on the requested path before the single-page fallback rewrites it, so a deep link such as a grocery list gets the page's `no-cache` and not an asset lifetime. The Caddyfile lives on the server and not in the repository, so this entry is its record.

Cloudflare's Browser Cache TTL is set to respect existing headers. Left at its default it raised any shorter lifetime on script and style files to four hours, which turned the service worker's `no-cache` into four hours. Respecting the origin keeps the policy above exact.

When these headers change, purge everything in Cloudflare and not individual URLs. Cloudflare held a separate cached copy for requests that carry an `Origin` header, which a browser sends for the module script, the stylesheet and the font because they are loaded in CORS mode. A purge by URL cleared the copy that a plain request gets and left that one in place, so browsers kept receiving the old headers while a plain `curl` showed the new ones. Checking a header change therefore needs a request with and without `Origin`.

The logo stays at one day. A longer lifetime on a file whose name does not change would keep an old logo on screen after it was replaced, for a saving of 6 KB, and giving it a hashed name was not worth that either. Cloudflare's analytics script, which it injects into every page, is served with a one day lifetime that the site cannot change, and it also accounts for the "legacy JavaScript" finding in Lighthouse; the site's own bundle has no polyfills, and building for the newest target produced a byte-identical file.

Applies to: the web server's cache headers, the Cloudflare caching settings, the logo images, reading Lighthouse results.

### Links use a darker rust than the buttons

The brand rust measures 3.98:1 on the page background, below the 4.5:1 that normal-size text needs, so links that sit directly on the page (such as "Back to planner") failed the accessibility audit. Links now use the darker rust through their own `--link` token, which measures 5.31:1 on the page background. The brighter rust stays on buttons, borders and focus rings, where the requirement is 3:1 for interface parts, and changing the brand color itself would have changed every one of those. A link's hover color is the same dark rust as its resting color, so a hovered link is told apart by its underline alone. The contrast test has a pair for link text on the page background, so a lighter link color fails the build.

Applies to: link colors, the brand palette.

### The landing page is meant to be found, and the search-engine files live in the frontend

Search engines may index the public landing page. `robots.txt` allows everything except the API, and the sitemap lists only the landing page, since every other page is behind a sign-in and has nothing for a search result to show. The files sit in the frontend's `public` folder, so they ship with every build and need no web server setting: the server serves a real file before it falls back to the app's page.

That fallback is also why the files had to exist. A path that is not a file gets the app's page with a `200`, so before this the site's `robots.txt` was its HTML, which crawlers cannot read, and any made-up address looked like a real page. Answering file-like paths that do not exist with a real `404` is a web server change and has not been made. The meta description sits in the shared page, so it describes the whole site and not individual pages; a test keeps it between 50 and 160 characters and keeps the robots and sitemap files in place.

Applies to: `robots.txt`, the sitemap, the meta description.

### The landing page animates with transform only, serves its screenshot as WebP, and preloads it

A page-load audit of the landing page found a layout shift of 0.251 (a score over 0.1 is poor). It came from the hero phone's shimmer, which moved its `left` offset every frame, so every frame counted as a layout shift. The shimmer now moves with `transform`, which does not touch layout, and looks the same. A test requires the shimmer's keyframes to use transform only and none of the layout properties.

The hero screenshot is the largest thing on the page, so the time until it paints is the page's LCP. It is created by script, so the browser did not discover it until the bundle had run, about 570 ms after the first byte, and it was a 101 KB PNG (the screenshot has since been retaken at 1170 by 2293, a 214 KB PNG, with the blank page color below the form trimmed so the phone has no empty strip). The page now offers a lossless 57 KB WebP, pixel-identical to the original, with the PNG as the fallback inside `<picture>`, marks the image as high priority, and the boot script in `index.html` adds a preload for the WebP only when the path is `/`, so the signed-in pages do not download a screenshot they never show. The first version was a lossy WebP at quality 85, which was a little soft around small text and checkbox edges and was no smaller than the lossless file, so lossless is used for this screenshot. The image also carries its real width and height so its box is reserved before it loads.

The page content sits in a `main` landmark, and the feature cards are `h2` under the `h1` with the size they had as `h3`, so a screen reader finds the main content and no heading level is skipped.

The console `401` from the boot refresh on the landing page is left as it is. It is how a signed-out visitor is told apart from a signed-in one, and skipping the call when no remembered-session flag exists would sign out anyone whose session predates that flag.

Applies to: the landing page.

### On a phone the planner's week buttons show only their arrows

The previous and next week buttons carried their words next to the arrows, which wrapped the toolbar onto a second line on a narrow screen. Below 640 px the words are hidden visually and the arrows remain. The words stay in the page, in their own element, so a screen reader still announces "Previous week" and "Next week" and the buttons keep their accessible names. The buttons keep a minimum width so an arrow alone is still a comfortable tap target.

Applies to: the planner toolbar on a phone.

### On a phone the navigation bar is one row, with the pages in a side drawer

The bar wrapped to three rows on a phone (the logo, the three links, then New recipe and Log out), which took about 190 px of a screen that is mostly a list. Below 640 px, for a signed-in person, the bar is now the logo and a menu button, and the menu opens a drawer from the right with Recipes, Planner and Settings, then New recipe, with Log out at the bottom. A wider screen keeps the single bar as it was, and a signed-out visitor has no menu. The cost is that switching pages takes two taps instead of one, which was accepted for the screen height.

The screen width is read in script and not only in CSS, so the links exist in the page once, either in the bar or in the drawer. The drawer is the navigation bar's walnut with oat text, so it reads as the bar unfolding, and it shows no title: the dialog keeps its name for screen readers through a visually hidden heading. The current page is on a lighter walnut strip with an oat bar, since the moss bar used elsewhere measured only 2.4:1 on that strip, and the contrast test holds the pairs. The drawer follows the other overlays (a backdrop that closes it, Escape, locked page scrolling, a labelled dialog) and also moves focus to its close button when it opens and back to the menu button when it closes. The page you are on is marked, and choosing a link, logging out or closing it all dismiss it. The close and menu buttons raise their hover selectors above the global button hover rule, which would otherwise fill them with the accent color when the pointer rests where the drawer's close button opens.

Applies to: the navigation bar on a phone.

## Tooling

### Claude agents each own one surface, and the rules for editing it live in path-scoped files

The project keeps thirteen agents in `.claude/agents/` and three path-scoped rule files in `.claude/rules/`. An agent exists to keep a large area of reading out of the main conversation, so each one has a disjoint surface and returns a short report with path and line evidence. Seven are domain experts, organized by who owns the data and not by who triggers the work: auth (who is this session), household (who does this person belong with), live-sync (the event transport only), grocery (list contents, merging, units, and how events change the list), planner (plan data and its screens), recipes (including import and the starter seeds), and ingredient-identity (matching and the judge together, since the judge only runs inside the matching pipeline). Four are defined by activity and own no code paths: architect drafts design specs and writes only under `docs/superpowers/specs`, leaving the requirements dialogue to the main session because an agent cannot ask the user questions mid-run; code-reviewer reads diffs, test-fixer is the only agent that edits code and only to fix a failing check, and frontend-design-reviewer owns appearance (CSS, tokens, brand, shared presentational components) while behavior stays with the domain expert. Two own documents: roadmap-keeper owns roadmap, backlog, bugs and this log, and spec-auditor owns the contract and schema documents and sweeps for existing drift, while code-reviewer checks only whether a diff changed code without changing its document.

Seams go to the owner of the data. A live event that changes the grocery list is a grocery question, and a dropped stream is a live-sync question. When a question spans two owners the main session asks both and merges the answers, because agents cannot start other agents. Domain experts answer and audit but never review a diff, and they never edit. A migration belongs to the expert for the table it changes. Code with no owner (the HTTP router, configuration, the database connection, the app shell and routing) is handled in the main conversation or by the owner of the feature being changed.

Every agent's description ends with a "Not for" clause naming its neighbor, and each carries project memory limited to decisions, gotchas and where things live. The three rules cover migrations, the HTTP contract, and frontend styling, because those apply to whichever agent or session touches the matching paths. The no-comments rule stays in the shared developer guidelines. Agents that go unused for a month are deleted rather than kept.

Applies to: working in this repository with Claude Code.
