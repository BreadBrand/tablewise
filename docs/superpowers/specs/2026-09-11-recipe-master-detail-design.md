# Recipe browsing: master-detail layout

Status: approved, ready for implementation planning
Date: 2026-09-11

## Problem

Browsing recipes today requires a full page navigation for every
recipe you look at: `/recipes` → click "View" → `/recipes/:id` →
click "Back to recipes" → repeat. Investigating several recipes in a
row (e.g. while planning a week's meals) is click-heavy and, prior to
the recent React Query conversion, also re-fetched and flashed a
loading state on every return trip.

## Goals

- Let the user browse many recipes in a row with the fewest possible
  clicks: select a recipe, see it; select another, see that one — no
  intermediate "back" step.
- Keep `/recipes/:id` a real, shareable, refreshable, bookmarkable URL.
- On narrow (mobile) screens, where a permanent two-pane layout doesn't
  fit, keep the list reachable behind a single explicit toggle rather
  than always occupying screen space.

## Non-goals

- Create/edit flows are unchanged — `/recipes/new` and
  `/recipes/:id/edit` stay separate full-page routes, not folded into
  the detail pane.
- No visual/branding borrowing from bread-machine.dev beyond the
  interaction pattern (persistent list + in-place detail pane on
  desktop, drawer-then-reveal on mobile) that inspired this design.
- No change to the Planner's `RecipePicker` component — it has a
  superficially similar search+filter+card list, but a different
  purpose (drag source for assigning slots) and is out of scope here.
- No backend or API changes. This is a frontend routing/layout
  restructure only.

## Route & component architecture

`App.tsx`'s flat `/recipes` + `/recipes/:id` entries become a nested
layout:

```tsx
<Route path="/recipes" element={<RecipesLayout />}>
  <Route index element={<RecipesEmptyState />} />
  <Route path=":id" element={<RecipeDetailPane />} />
</Route>
<Route path="/recipes/new" element={<RecipeFormPage />} />
<Route path="/recipes/:id/edit" element={<RecipeFormPage />} />
```

New/changed components:

- **`RecipesLayout.tsx`** (replaces `RecipeListPage.tsx`'s role) —
  owns `search`/`mealType` state and the existing
  `useQuery(['recipes', {search, mealType}])` list fetch. Renders the
  desktop two-pane shell or the mobile shell (below) depending on
  `useMediaQuery('(max-width: 768px)')`, and an `<Outlet />` for
  whichever child route matched.
- **`RecipesEmptyState.tsx`** (new, small) — "Select a recipe to view
  details" placeholder, rendered at the `index` route.
- **`RecipeDetailPane.tsx`** (adapted from today's
  `RecipeDetailPage.tsx`) — same `useQuery(['recipe', id])` fetch and
  rendering, plus the Edit/Delete controls (moved here from the list
  cards — see UX below).
- **`RecipeBrowserList.tsx`** (new, presentational) — the search
  input, meal-type filter, and card rows. Used by both the desktop
  sidebar and the mobile drawer content, so the two shells differ only
  in surrounding chrome, not list markup.

## Desktop layout & interactions

- `RecipesLayout` renders a fixed-width left sidebar
  (`RecipeBrowserList`) and a flexible right pane (`<Outlet />`),
  proportioned like the bread-machine.dev reference.
- Each row is a `<Link to={`/recipes/${id}`}>`; the row matching the
  current `:id` param gets an active/highlighted style. Selecting a
  different row is a normal client-side navigation — no custom click
  handlers or local "selected" state duplicating the URL.
- `RecipeDetailPane` persists across param changes (React Router does
  not remount a component on a sibling dynamic-segment match) and
  fetches via `useQuery(['recipe', id])`, whose id-keyed query key
  correctly re-fetches for the new id. Already-viewed recipes render
  instantly from the React Query cache while revalidating in the
  background; only a first-ever view shows a brief loading state, and
  only inside the pane — the sidebar never re-renders. Any other
  component state that shouldn't persist across selections (e.g. the
  delete mutation's error/pending state) must be explicitly reset on
  id change, since the component instance itself is not recreated.
- Deleting the currently-viewed recipe (button now in
  `RecipeDetailPane`) navigates to `/recipes` (the empty state) on
  success. The list query gets the same optimistic
  `setQueriesData`-based removal already used by the current delete
  flow, so the sidebar updates immediately too.
- No back button anywhere in the pane. Browser back/forward keep
  working since selection is real URL navigation under the hood — only
  the right pane's content visibly changes.

## Mobile drawer behavior

- Below 768px, `RecipesLayout` renders a different shell (same split
  pattern as `PlannerPage`/`MobilePlannerView`): a full-width area for
  `<Outlet />` (or the empty state) plus a toggle icon that opens a
  drawer.
- Drawer open/closed is local UI state in `RecipesLayout`, not routed.
- Open: `RecipeBrowserList` overlays the current pane (backdrop +
  near-full-screen panel). Tapping a row navigates to `/recipes/:id`
  **and** closes the drawer in the same handler, so the detail pane is
  what's visible immediately after.
- At `/recipes` with no `:id` (fresh visit, or after a delete
  redirect), mobile shows the empty-state prompt ("Tap [icon] to
  browse recipes") rather than auto-opening the drawer.
- Same `/recipes` and `/recipes/:id` paths as desktop — only the shell
  component differs, chosen by `useMediaQuery`, exactly as Planner does
  today.

## Data & error handling

- No new query keys. `RecipesLayout` keeps
  `['recipes', {search, mealType}]`; `RecipeDetailPane` keeps
  `['recipe', id]`. All caching/invalidation from the React Query
  conversion carries over unchanged.
- List-load failure renders inline in the sidebar/drawer, as today.
- Detail-load failure (404, network) renders in the pane only ("Recipe
  not found") without disturbing the list.
- Delete failure (e.g. still planned) shows its error in the pane and
  does **not** redirect, so the user can read the message.

## Migration

`RecipeListPage.tsx`/`.module.css` and the current
`RecipeDetailPage.tsx`/`.module.css` are deleted/renamed into the new
files. `Layout.tsx`'s nav link to `/recipes` needs no change — it still
lands on the index empty-state.

## Testing plan

- `RecipesLayout.test.tsx` (replaces `RecipeListPage.test.tsx`): list
  rendering, search/filter, row selection navigates and highlights the
  active row, drawer open/close on mobile, empty-state at `/recipes`.
- `RecipeDetailPane.test.tsx` (replaces `RecipeDetailPage.test.tsx`):
  detail rendering, edit link, delete success (redirects to
  `/recipes`) and delete failure (stays, shows error), 404 handling.
- `RecipeBrowserList` covered through `RecipesLayout`'s tests unless
  its own logic grows enough to warrant direct unit tests.
