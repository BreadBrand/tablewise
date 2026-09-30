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
// A plain read, same as GroceryListPage's own query -- generating a missing
// or stale list is that page's separate, explicit concern (its own effect),
// never folded into a read. Here a 404 means "deleted," not "not generated
// yet": treating it as the latter would resurrect a list someone just
// deleted.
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
  const diff = diffGroceryList(before, next)
  const needsSecondaryRefresh =
    diff.added.length > 0 || diff.removed.length > 0 || diff.unitChanged.length > 0
  queryClient.setQueryData(key, next)
  if (needsSecondaryRefresh) {
    void queryClient.invalidateQueries({ queryKey: ['ambiguities'] })
    void queryClient.invalidateQueries({ queryKey: ['unitConflicts'] })
  }
  liveSync.announce(planId, diff)
  return 'updated'
}
