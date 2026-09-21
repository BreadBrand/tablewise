import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useEffect } from 'react'
import { act, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation, useNavigate } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { LiveSync } from './LiveSync'
import { GroceryListPage } from '../pages/GroceryListPage'
import * as api from '../lib/api'
import { ApiError } from '../lib/api'
import { refreshGroceryList } from '../lib/groceryRefresh'
import { liveSync } from '../lib/liveSync'
import { useHouseholdEvents, type HouseholdEventHandlers } from '../lib/useHouseholdEvents'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return {
    ...actual,
    getGroceryList: vi.fn(),
    generateGroceryList: vi.fn(),
    listAmbiguities: vi.fn(),
    listUnitConflicts: vi.fn(),
    listUnits: vi.fn(),
  }
})
vi.mock('../lib/useHouseholdEvents', () => ({ useHouseholdEvents: vi.fn() }))
vi.mock('../lib/groceryRefresh', () => ({ refreshGroceryList: vi.fn() }))

const mockedHook = vi.mocked(useHouseholdEvents)
const mockedRefresh = vi.mocked(refreshGroceryList)
const mockedGet = vi.mocked(api.getGroceryList)
const mockedGenerate = vi.mocked(api.generateGroceryList)

// The handlers LiveSync most recently passed to the hook.
function handlers(): HouseholdEventHandlers {
  return mockedHook.mock.calls[mockedHook.mock.calls.length - 1][1]
}

// Lets a test move the user around like a click would, and records every
// navigation (each one, replace or not, gets a fresh location key).
let goTo: (path: string) => void = () => {}
let visited: string[] = []
function RouterProbe() {
  const navigate = useNavigate()
  const location = useLocation()
  useEffect(() => {
    goTo = (path) => navigate(path)
    visited.push(location.pathname)
  }, [navigate, location])
  return null
}

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((r) => {
    resolve = r
  })
  return { promise, resolve }
}

function renderAt(path: string, queryClient = new QueryClient()) {
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[path]}>
        <LiveSync />
        <RouterProbe />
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

// Like renderAt, but the grocery route is the real page with its real query,
// so a refetch through the page's load-or-generate function is observable.
function renderWithRealPage(path: string) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[path]}>
        <LiveSync />
        <Routes>
          <Route path="/grocery-list/:planId" element={<GroceryListPage />} />
          <Route path="/planner" element={<p>planner page</p>} />
          <Route path="/recipes" element={<p>recipes page</p>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
  return queryClient
}

const groceryList: api.GroceryList = {
  id: 'l1',
  generatedAt: '2026-09-06T12:00:00Z',
  status: 'unresolved',
  approvedAt: null,
  stale: false,
  autoRegenerate: false,
  autoMerges: [],
  items: [
    { id: 'i1', ingredientName: 'flour', quantity: 2, unit: 'cup', isChecked: false, isManual: false, quantityUpdatedSinceChecked: false },
  ],
}

describe('LiveSync', () => {
  beforeEach(() => {
    mockedGet.mockReset()
    mockedGenerate.mockReset()
    vi.mocked(api.listAmbiguities).mockReset().mockResolvedValue([])
    vi.mocked(api.listUnitConflicts).mockReset().mockResolvedValue([])
    vi.mocked(api.listUnits).mockReset().mockResolvedValue([])
    mockedHook.mockClear()
    mockedRefresh.mockReset()
    mockedRefresh.mockResolvedValue('updated')
    liveSync.reset()
    visited = []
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

  it('on catch-up, a refresh reporting "deleted" for the open list toasts and returns to the planner', async () => {
    const queryClient = new QueryClient()
    queryClient.setQueryData(['groceryList', 'p1'], { id: 'l1' })
    mockedRefresh.mockResolvedValue('deleted')
    renderAt('/grocery-list/p1', queryClient)

    await act(async () => {
      handlers().onCatchUp()
    })

    expect(screen.getByText('planner page')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Grocery list deleted')
  })

  it('on catch-up with an empty cache: refreshes nothing and does not throw', async () => {
    renderAt('/recipes')

    await act(async () => {
      expect(() => handlers().onCatchUp()).not.toThrow()
    })

    expect(mockedRefresh).not.toHaveBeenCalled()
  })

  it('a refresh that resolves "deleted" after the user left the list: no toast, no redirect', async () => {
    const pending = deferred<'deleted'>()
    mockedRefresh.mockReturnValue(pending.promise)
    renderAt('/grocery-list/p1')

    act(() => {
      handlers().onGroceryListChanged('p1')
    })
    act(() => {
      goTo('/recipes')
    })
    await act(async () => {
      pending.resolve('deleted')
    })

    expect(screen.getByText('recipes page')).toBeInTheDocument()
    expect(screen.getByRole('status')).toBeEmptyDOMElement()
    expect(visited).toEqual(['/grocery-list/p1', '/recipes'])
  })

  it('a deleted event followed by an in-flight refresh that also reports "deleted": one toast, one navigation', async () => {
    const pending = deferred<'deleted'>()
    mockedRefresh.mockReturnValue(pending.promise)
    const showToast = vi.spyOn(liveSync, 'showToast')
    renderAt('/grocery-list/p1')

    act(() => {
      handlers().onGroceryListChanged('p1')
    })
    await act(async () => {
      handlers().onGroceryListDeleted('p1')
    })
    await act(async () => {
      pending.resolve('deleted')
    })

    expect(showToast).toHaveBeenCalledTimes(1)
    expect(visited).toEqual(['/grocery-list/p1', '/planner'])
    showToast.mockRestore()
  })

  it('on a deleted event for a list that is not open: drops its cached list without fetching', async () => {
    const queryClient = new QueryClient()
    queryClient.setQueryData(['groceryList', 'p1'], { id: 'l1' })
    queryClient.setQueryData(['groceryList', 'p2'], { id: 'l2' })
    renderAt('/recipes', queryClient)

    await act(async () => {
      handlers().onGroceryListDeleted('p1')
    })

    expect(queryClient.getQueryCache().find({ queryKey: ['groceryList', 'p1'] })).toBeUndefined()
    expect(queryClient.getQueryData(['groceryList', 'p2'])).toEqual({ id: 'l2' })
    expect(mockedGet).not.toHaveBeenCalled()
    expect(mockedGenerate).not.toHaveBeenCalled()
    expect(mockedRefresh).not.toHaveBeenCalled()
  })

  it('on a deleted event for the open list: leaves the page, then drops its cached list, never regenerating it', async () => {
    mockedGet.mockResolvedValue(groceryList)
    const queryClient = renderWithRealPage('/grocery-list/p1')
    await screen.findByText('2 cups flour')
    // From here on, any refetch through the page's query function would POST a
    // regeneration -- the outcome this whole feature must never produce.
    mockedGet.mockRejectedValue(new ApiError(404, 'not_found', 'not found'))
    mockedGenerate.mockResolvedValue(groceryList)

    await act(async () => {
      handlers().onGroceryListDeleted('p1')
    })

    expect(await screen.findByText('planner page')).toBeInTheDocument()
    expect(queryClient.getQueryCache().find({ queryKey: ['groceryList', 'p1'] })).toBeUndefined()
    expect(mockedGet).toHaveBeenCalledTimes(1)
    expect(mockedGenerate).not.toHaveBeenCalled()
  })

  it('a second deleted event while the page is still unmounting does not drop the list under it', async () => {
    mockedGet.mockResolvedValue(groceryList)
    const queryClient = renderWithRealPage('/grocery-list/p1')
    await screen.findByText('2 cups flour')
    mockedGet.mockRejectedValue(new ApiError(404, 'not_found', 'not found'))
    mockedGenerate.mockResolvedValue(groceryList)

    // Both signals land before the navigation commits: the first hands the
    // page over to navigate(), the second finds nothing "open" any more but
    // the page is still mounted and observing.
    await act(async () => {
      handlers().onGroceryListDeleted('p1')
      handlers().onGroceryListDeleted('p1')
    })

    expect(await screen.findByText('planner page')).toBeInTheDocument()
    expect(queryClient.getQueryCache().find({ queryKey: ['groceryList', 'p1'] })).toBeUndefined()
    expect(mockedGet).toHaveBeenCalledTimes(1)
    expect(mockedGenerate).not.toHaveBeenCalled()
  })
})
