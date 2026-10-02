import type { QueryClient } from '@tanstack/react-query'
import * as api from './api'
import { diffGroceryList } from './diffGroceryList'
import { liveSync } from './liveSync'

export type RefreshResult = 'updated' | 'deleted' | 'skipped'

const latestRefresh = new Map<string, number>()
let refreshCounter = 0

export async function refreshGroceryList(queryClient: QueryClient, planId: string): Promise<RefreshResult> {
  const key = ['groceryList', planId] as const
  const query = queryClient.getQueryCache().find({ queryKey: key, exact: true })
  const displayed = queryClient.getQueryData<api.GroceryList>(key)
  if (!query || !displayed) return 'skipped'

  if (query.getObserversCount() === 0) {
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

  if (latestRefresh.get(planId) !== seq) return 'skipped'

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
