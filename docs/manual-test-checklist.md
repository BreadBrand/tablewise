# Manual Test Checklist

Manual QA pass for catching bugs and UX issues, weighted toward the most
recently-touched areas (mobile planner, grocery-list error handling/quantity
drift, brand/contrast, keyboard accessibility). Test on both a desktop-width
browser window and a narrow one (or a real phone) — the planner has separate
desktop/mobile UIs that swap at 768px.

## Auth (Signup/Login)
- [ ] Sign up with a new email/password → lands in-app, session persists on refresh
- [ ] Signup with an already-used email → clear error message, not a raw API error
- [ ] Invalid input (empty password, malformed email) → validation fires before request
- [ ] Log out, hit a protected route (e.g. `/planner`) directly by URL → redirected to login
- [ ] Log in with wrong password → error shown, form not silently cleared

## Recipes
- [ ] Create a recipe with mixed-unit ingredients (volume + weight) and steps → saves, appears in list
- [ ] Edit an existing recipe's ingredient quantity → reflects in an already-planned week using it
- [ ] Save a recipe with no title / no ingredients → validation blocks it
- [ ] Delete a recipe assigned to a planner slot → check what happens to the slot
- [ ] Search/filter recipe list with no matches → clean "no results" state, not a stuck spinner

## Weekly Planner — Desktop (≥769px)
- [ ] Assign a recipe via drag-and-drop
- [ ] Assign a recipe via keyboard-only path (select recipe, Tab to slot's Add button, Enter) — no mouse
- [ ] Change servings multiplier (0, negative, decimal, very large) → sane clamping/validation
- [ ] Remove a slot, navigate Previous → Next → back → removal persisted
- [ ] Assign multiple recipes to same slot → ordering stays stable on reload

## Weekly Planner — Mobile (≤768px)
- [ ] Resize across 768px breakpoint mid-plan-load → no odd state reset/re-fetch
- [ ] Tap "+ Add" on a slot → bottom sheet scoped to correct day/meal, pick a recipe, sheet closes and slot updates
- [ ] Open bottom sheet, dismiss without picking → no slot accidentally assigned
- [ ] Open two different slots' sheets in quick succession → second sheet scoped to second slot, not stale
- [ ] Long recipe title → mobile slot row doesn't overflow/clip
- [ ] Test on a real iOS/Android browser → check safe-area/scroll-lock issues

## Grocery List — generation & recent fixes
- [ ] Generate list for a plan with overlapping ingredients (e.g. two recipes use "onion") → quantities merge correctly
- [ ] Quantity drift: check off an item, edit the recipe/plan so quantity changes, reload → "updated" badge appears; confirm unchecking/regenerating behaves sensibly
- [ ] Error surfacing: simulate a backend failure, try toggle/remove/add-manual/resolve-ambiguity/resolve-unit-conflict/approve → each shows a visible error, not a silent no-op
- [ ] Ambiguity prompt (similar ingredient names) → test merge as A, merge as B, keep separate; reload confirms it stuck
- [ ] Unit conflict form → edge values (0, negative, non-numeric, huge) blocked; good save resolves and removes from conflict list
- [ ] Approve while conflicts remain → blocked with clear message, button actually disabled
- [ ] Add then remove a manual item → gone, doesn't reappear via unrelated reloads
- [ ] Regenerate list after checking off items → confirm checked-state behavior (preserved/reset/merged) matches expectations

## Landing Page & Visual/Brand
- [ ] Landing page logged-out → CTA leads to signup
- [ ] Olive/moss brand color contrast in bright conditions / dark mode if present
- [ ] Landing page layout across mobile/tablet/desktop breakpoints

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

## Grocery list vs. plan changes
- [ ] Open a week with no recipes, open the grocery list, add a manual item (e.g. ketchup). Go back, drag recipes into the week, open the grocery list → the recipes' ingredients appear and the manual item is still there, with no banner
- [ ] With that list showing plan items, add another recipe to the week and open the list → a banner says the plan changed; the list is unchanged until you press "Update from plan"; afterwards the banner is gone and the new ingredients are there
- [ ] Move a recipe to a different day and open the list → no banner
- [ ] Edit a planned recipe's ingredient quantity and open the list → banner
- [ ] Approve a list, then add a recipe to the week → banner (the list is not regenerated on its own)
- [ ] Remove every planned item from a list by hand, then add a recipe to the week → banner, and the removed items are not brought back until you press "Update from plan"
- [ ] With the list open on a second device, fill in the plan on the first and open the list there → the second device highlights the newly added rows

## Moving a recipe on a phone
- [ ] On a phone, every placed recipe has a "Move" button; empty slots don't
- [ ] Tap Move → a sheet titled "Move <recipe>" shows a 7-day × 4-meal grid, with the recipe's current cell greyed out ("here") and a number in each cell that already has recipes
- [ ] Tap another cell → the sheet closes, the recipe is now under that day and meal (at the end if others were there), and a toast reads "Moved <recipe> to <day> <meal>"
- [ ] Close the sheet with ✕, the backdrop, or Escape → nothing moves and no toast appears
- [ ] Airplane mode on, then try a move → "Could not move that recipe." and no "Moved…" toast
- [ ] The grid fits without sideways scrolling on a small phone, and each cell is easy to hit with a thumb
- [ ] After a move, open the grocery list → no "plan changed" banner (moving a recipe does not change what to buy)
- [ ] With the other phone open on the planner, the move shows up there after a refresh (the planner itself is not live-synced)

## Confirmation dialogs
- [ ] Recipe → Delete, Planner → Reset plan, Grocery list → Delete list: each opens an in-app dialog (never the browser's own popup) with a clear title and a red confirm button that names the action
- [ ] The Delete list dialog says items you added yourself are deleted too
- [ ] Cancel, ✕, tapping outside the dialog and Escape all close it and leave everything as it was
- [ ] Cancel is already focused when the dialog opens (on a keyboard, pressing Enter does not delete anything)
- [ ] Confirming actually does it: the recipe is gone and you land on Recipes; the plan is cleared; the list is deleted and you land on the Planner
- [ ] On a phone the dialog fits the screen and both buttons are easy to tap

## Recipe ingredient text
- [ ] Create a recipe with an ingredient typed as "garlic cloves, minced" → the recipe page shows exactly that text
- [ ] Choose "use this" on a "did you mean…?" suggestion → the line shows the suggested name, as before
- [ ] Open a recipe, press Edit, then Save without touching the ingredients → every line reads the same, and searching for that ingredient while adding another still finds a single match (no duplicate was created)
- [ ] Import a recipe from a URL → the ingredient lines read as they do on the source page
- [ ] Open a saved recipe for editing → no line shows "Using existing ingredient" (that note appears only right after you choose "use this" on a suggestion); edit the text of one line and save → only that line is looked up again by its new text
- [ ] Plan a recipe and open the grocery list → its ingredients appear under their usual names

## Automatic merging (rules)
- [ ] Add two recipes whose ingredient lines differ only in preparation ("garlic cloves, minced" and "garlic cloves, roasted"), plan both, open the grocery list → one garlic line with the quantities added, and a "Combined automatically" section naming the folded one
- [ ] Press Undo on it → the two lines come back, the section disappears, and regenerating keeps them apart
- [ ] With Amber's account (same household), regenerate the list → the undone pair is still apart there too
- [ ] "butter" and "butter or oil", and "boneless, skinless chicken breasts" against "chicken breasts", are NOT combined automatically
- [ ] A list with automatic merges can still be approved
- [ ] With two phones on the same list, Undo on one → the other updates by itself

## Automatic merging (judge)
- [ ] Add two recipes whose ingredient lines are a name variant the rules don't catch (e.g. "green onions" and "scallions"), plan both, open the grocery list soon after saving (give the background judge a few seconds) → one line, with "Combined automatically" naming the folded one and source shown as coming from the judge (no separate UI distinction from a rules merge is expected — same section)
- [ ] Two names the judge should call different (e.g. "ground beef" and "ground pork") → never combined, and never prompted about once judged
- [ ] Two names the judge is unsure about (e.g. "salt" and "kosher salt") → still prompted, but with a short italic hint under the question explaining why
- [ ] With the grocery list already open on a phone, save a new recipe elsewhere that creates an ingredient similar to one already on the list → within a few seconds the open list updates itself (no manual refresh) if the judge settled it
- [ ] Settings page shows "Automatic merging: on"
- [ ] Temporarily set an invalid ANTHROPIC_API_KEY and restart the server → Settings shows "Automatic merging: off (key rejected)", and new saves fall back to asking a person (no crash, no hang)
- [ ] Set JUDGE_ENABLED=false and restart → Settings shows "Automatic merging: off", rules-based merging still works

## Delete account
- [ ] Settings → Delete account opens a dialog; the confirm button stays disabled until a password is typed
- [ ] A wrong password shows the error inline and the dialog stays open; you are still signed in
- [ ] With a partner, the dialog says the partner keeps the shared data; alone, it says everything is deleted
- [ ] Confirming with the right password returns to the landing page, and logging in again with that email fails
- [ ] Right after deleting, the page lands on the landing page (not the login page)
- [ ] Partner's phone: still signed in, plans, grocery list and recipes all still there; the recipes can be opened and edited
- [ ] Deleted user's second device stops receiving live updates and is signed out on its next request

## Planner list mode
- [ ] An empty week shows a Grid / List switch in the plan panel header; flipping it switches at once and the choice is still List after a reload
- [ ] Desktop: the recipe list stays on the left and fills the window height in both modes; dragging a recipe onto a list week adds a row, selecting one then using Add works, and there are no day or meal labels anywhere
- [ ] Phone: a list week has an Add recipe button that opens a picker and no recipe sidebar
- [ ] Phone: in the picker, tapping recipes ticks and unticks them, the button counts the selection ("Add 3 recipes"), and it is disabled with nothing selected; adding puts every ticked recipe on the list in the order you ticked them, then closes the picker
- [ ] Phone: with the connection off, adding ticked recipes fails with "Could not add those recipes." and the picker stays open with the selection kept; closing the picker without adding forgets the selection
- [ ] Phone: double-tapping the Add button does not add the recipes twice
- [ ] Stack more than 10 recipes in the list → no limit, no layout break on a phone-width window
- [ ] Change a servings multiplier and remove a recipe from the list
- [ ] Generate the grocery list from a list week → the items match the recipes, and Update from plan works after changing the list
- [ ] In a week that has recipes, the switch is disabled with a lock, the header says "This week has recipes.", and the Switch to List… button opens a confirmation that lists the recipes (with a count) and the grocery list it will remove, before doing anything
- [ ] Cancelling the confirmation changes nothing; confirming empties the week, deletes its grocery list, and shows the other view
- [ ] After Reset plan on a week whose grocery list has recipe items, the switch is still locked and the header says "This week has a grocery list built from recipes." until the list is deleted
- [ ] Opening Grocery list on an empty week and coming back does not lock the week; switching it keeps the list and any manual items
- [ ] Two devices in one household: switch an empty week on one, the other shows the new mode after a reload or on refocus
- [ ] Two devices: add a recipe on one while the other tries to switch → the second sees the "Someone just added" message and keeps the week
- [ ] The next week starts in the preferred style, and an existing week does not change when the preference changes

## Planner week in the URL
- [ ] Go to a week three ahead, open Grocery list, press Back to planner → the same week is shown, not the current one
- [ ] Reload the planner on a future week → still that week
- [ ] Edit the address to a date in the middle of a week, and to nonsense → the first shows that week's Sunday, the second the current week
- [ ] Delete a grocery list → you return to the planner on that list's week

## Cross-cutting
- [ ] Refresh mid-flow (mid-bottom-sheet, mid-form) → no crash, reasonable recovery
- [ ] Browser back/forward through planner → grocery list → recipe detail → no stale state/duplicate requests
- [ ] Full keyboard-only pass through the whole app (Tab/Enter/Escape only)
- [ ] Throttle to slow network (3G) → every async action shows a loading state, not frozen
