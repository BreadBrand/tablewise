import { QueryClient } from '@tanstack/react-query'

// A deliberate baseline instead of React Query's own default (staleTime: 0,
// i.e. every query is stale the instant it lands, so anything that can
// trigger a refetch -- a remount, a window focus -- does). This app's
// primary consistency mechanism is already explicit: every mutation
// invalidates exactly the query keys it changed (see each page's
// invalidateList/invalidatePlan). A short staleTime on top of that avoids
// redundant refetches of data that hasn't been touched (recipes, units) on
// an incidental remount, without weakening that explicit invalidation --
// invalidateQueries always forces a refetch regardless of staleTime.
// Individual queries still override this where they have their own reason
// to (e.g. GroceryListPage's list query disables window-focus/reconnect
// refetching entirely, for reasons specific to that screen).
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: { staleTime: 30_000 },
  },
})
