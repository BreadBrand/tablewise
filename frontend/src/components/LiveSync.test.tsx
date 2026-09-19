import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { LiveSync } from './LiveSync'
import { refreshGroceryList } from '../lib/groceryRefresh'
import { liveSync } from '../lib/liveSync'
import { useHouseholdEvents, type HouseholdEventHandlers } from '../lib/useHouseholdEvents'

vi.mock('../lib/useHouseholdEvents', () => ({ useHouseholdEvents: vi.fn() }))
vi.mock('../lib/groceryRefresh', () => ({ refreshGroceryList: vi.fn() }))

const mockedHook = vi.mocked(useHouseholdEvents)
const mockedRefresh = vi.mocked(refreshGroceryList)

// The handlers LiveSync most recently passed to the hook.
function handlers(): HouseholdEventHandlers {
  return mockedHook.mock.calls[mockedHook.mock.calls.length - 1][1]
}

function renderAt(path: string, queryClient = new QueryClient()) {
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[path]}>
        <LiveSync />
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

describe('LiveSync', () => {
  beforeEach(() => {
    mockedHook.mockClear()
    mockedRefresh.mockReset()
    mockedRefresh.mockResolvedValue('updated')
    liveSync.reset()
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
})
