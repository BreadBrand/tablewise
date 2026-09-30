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
  return { id: 'l1', generatedAt: '2026-09-06T12:00:00Z', status: 'unresolved', approvedAt: null, stale: false, autoRegenerate: false, autoMerges: [], items }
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

  describe('secondary ambiguity and unit-conflict queries', () => {
    async function refreshWith(before: api.GroceryList, after: api.GroceryList) {
      openPage(queryClient, 'p1', before)
      mockedGet.mockResolvedValue(after)
      const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
      await refreshGroceryList(queryClient, 'p1')
      return invalidate
    }

    it('are invalidated when an item is added', async () => {
      const invalidate = await refreshWith(list(item('1', 'flour')), list(item('1', 'flour'), item('2', 'milk')))

      expect(invalidate).toHaveBeenCalledWith({ queryKey: ['ambiguities'] })
      expect(invalidate).toHaveBeenCalledWith({ queryKey: ['unitConflicts'] })
    })

    it('are invalidated when an item is removed', async () => {
      const invalidate = await refreshWith(list(item('1', 'flour'), item('2', 'milk')), list(item('1', 'flour')))

      expect(invalidate).toHaveBeenCalledWith({ queryKey: ['ambiguities'] })
      expect(invalidate).toHaveBeenCalledWith({ queryKey: ['unitConflicts'] })
    })

    it('are invalidated when an existing item changes unit', async () => {
      const invalidate = await refreshWith(list(item('1', 'flour')), list({ ...item('1', 'flour'), unit: 'gram' }))

      expect(invalidate).toHaveBeenCalledWith({ queryKey: ['ambiguities'] })
      expect(invalidate).toHaveBeenCalledWith({ queryKey: ['unitConflicts'] })
    })

    it('are left alone when an item is only checked off', async () => {
      const invalidate = await refreshWith(list(item('1', 'flour')), list(item('1', 'flour', true)))

      expect(invalidate).not.toHaveBeenCalledWith({ queryKey: ['ambiguities'] })
      expect(invalidate).not.toHaveBeenCalledWith({ queryKey: ['unitConflicts'] })
    })

    it('are left alone when an item only changes quantity', async () => {
      const invalidate = await refreshWith(list(item('1', 'flour')), list({ ...item('1', 'flour'), quantity: 5 }))

      expect(invalidate).not.toHaveBeenCalledWith({ queryKey: ['ambiguities'] })
      expect(invalidate).not.toHaveBeenCalledWith({ queryKey: ['unitConflicts'] })
    })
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
