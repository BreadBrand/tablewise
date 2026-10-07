import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { Link, MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { GroceryListPage } from './GroceryListPage'
import styles from './GroceryListPage.module.css'
import { TestQueryProvider } from '../test/TestQueryProvider'
import { dialogButton } from '../test/dialog'
import * as api from '../lib/api'
import { ApiError } from '../lib/api'
import { liveSync } from '../lib/liveSync'
import { weeklyPlanKey } from '../lib/useWeeklyPlan'
import type { AmbiguousPair, GroceryList, UnitConflict, WeeklyPlan } from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return {
    ...actual,
    getGroceryList: vi.fn(),
    generateGroceryList: vi.fn(),
    listAmbiguities: vi.fn(),
    resolveAmbiguity: vi.fn(),
    listUnitConflicts: vi.fn(),
    resolveUnitConflict: vi.fn(),
    listUnits: vi.fn(),
    approveGroceryList: vi.fn(),
    setGroceryItemChecked: vi.fn(),
    addManualGroceryItem: vi.fn(),
    removeGroceryItem: vi.fn(),
    deleteGroceryList: vi.fn(),
    undoAutoMerge: vi.fn(),
  }
})

const mockedGet = vi.mocked(api.getGroceryList)
const mockedGenerate = vi.mocked(api.generateGroceryList)
const mockedListAmbiguities = vi.mocked(api.listAmbiguities)
const mockedResolve = vi.mocked(api.resolveAmbiguity)
const mockedListUnitConflicts = vi.mocked(api.listUnitConflicts)
const mockedResolveUnitConflict = vi.mocked(api.resolveUnitConflict)
const mockedListUnits = vi.mocked(api.listUnits)
const mockedApprove = vi.mocked(api.approveGroceryList)
const mockedSetChecked = vi.mocked(api.setGroceryItemChecked)
const mockedRemove = vi.mocked(api.removeGroceryItem)
const mockedAddManual = vi.mocked(api.addManualGroceryItem)
const mockedDeleteList = vi.mocked(api.deleteGroceryList)
const mockedUndo = vi.mocked(api.undoAutoMerge)

function list(overrides: Partial<GroceryList> = {}): GroceryList {
  return {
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
    ...overrides,
  }
}

function renderAt(planId: string) {
  return render(
    <TestQueryProvider>
      <MemoryRouter initialEntries={[`/grocery-list/${planId}`]}>
        <Routes>
          <Route path="/grocery-list/:planId" element={<GroceryListPage />} />
          <Route path="/planner" element={<p>planner page</p>} />
        </Routes>
      </MemoryRouter>
    </TestQueryProvider>,
  )
}

function setVisibility(state: 'visible' | 'hidden') {
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
  document.dispatchEvent(new Event('visibilitychange', { bubbles: true }))
}

describe('GroceryListPage', () => {
  afterEach(() => {
    delete (document as { visibilityState?: unknown }).visibilityState
  })

  beforeEach(() => {
    mockedGet.mockReset()
    mockedGenerate.mockReset()
    mockedListAmbiguities.mockReset().mockResolvedValue([])
    mockedResolve.mockReset().mockResolvedValue(undefined)
    mockedListUnitConflicts.mockReset().mockResolvedValue([])
    mockedResolveUnitConflict.mockReset().mockResolvedValue(undefined)
    mockedListUnits.mockReset().mockResolvedValue([
      { id: 'u-cup', name: 'cup', abbreviation: 'c', unitType: 'volume' },
      { id: 'u-tbsp', name: 'tablespoon', abbreviation: 'tbsp', unitType: 'volume' },
      { id: 'u-gram', name: 'gram', abbreviation: 'g', unitType: 'weight' },
    ])
    mockedApprove.mockReset()
    mockedUndo.mockReset()
    mockedSetChecked.mockReset()
    mockedRemove.mockReset().mockResolvedValue(undefined)
    mockedAddManual.mockReset()
    mockedDeleteList.mockReset().mockResolvedValue(undefined)
  })

  it('highlights a row when a remote change added or changed it, and clears it afterward', async () => {
    liveSync.reset()
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    const row = (await screen.findByLabelText('Check off flour')).closest('div') as HTMLElement
    expect(row).not.toHaveAttribute('data-highlighted')

    act(() => {
      liveSync.announce('p1', { added: [], removed: [], changed: [list().items[0]], unitChanged: [] })
    })
    expect(row).toHaveAttribute('data-highlighted', 'true')

    act(() => {
      liveSync.reset()
    })
    expect(row).not.toHaveAttribute('data-highlighted')
  })

  it("does not highlight another plan's items", async () => {
    liveSync.reset()
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    const row = (await screen.findByLabelText('Check off flour')).closest('div') as HTMLElement
    act(() => {
      liveSync.announce('other-plan', { added: [], removed: [], changed: [list().items[0]], unitChanged: [] })
    })

    expect(row).not.toHaveAttribute('data-highlighted')
    liveSync.reset()
  })

  it('auto-generates the list on first visit, with no manual click required', async () => {
    mockedGet.mockRejectedValue(new ApiError(404, 'not_found', 'not found'))
    mockedGenerate.mockResolvedValue(list())
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
    expect(mockedGenerate).toHaveBeenCalledWith('p1')
  })

  it('shows an error if auto-generation fails, without misreporting it as unresolved-ambiguities noise', async () => {
    mockedGet.mockRejectedValue(new ApiError(404, 'not_found', 'not found'))
    mockedGenerate.mockRejectedValue(new Error('boom'))
    renderAt('p1')

    expect(await screen.findByText('Could not generate the grocery list.')).toBeInTheDocument()
  })

  it('does not bounce back to "not generated" when an unrelated fetch (e.g. unit conflicts) fails after loading the list', async () => {
    mockedGet.mockResolvedValue(list())
    mockedListUnitConflicts.mockReset().mockRejectedValue(new ApiError(404, 'not_found', 'not found'))
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
    expect(screen.queryByText('Could not load the grocery list.')).not.toBeInTheDocument()
  })

  it('renders an existing list directly', async () => {
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
  })

  it('regenerates on its own when the list was made before the plan was filled in', async () => {
    mockedGet.mockResolvedValue(list({ stale: true, autoRegenerate: true, items: [] }))
    mockedGenerate.mockResolvedValue(list())
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
    expect(mockedGenerate).toHaveBeenCalledWith('p1')
    expect(screen.queryByText(/plan has changed since this list was made/)).not.toBeInTheDocument()
  })

  it('shows a banner instead of regenerating when the list is stale but not safe to fill in silently', async () => {
    mockedGet.mockResolvedValue(list({ stale: true }))
    renderAt('p1')

    expect(await screen.findByText(/plan has changed since this list was made/)).toBeInTheDocument()
    expect(screen.getByText('2 cups flour')).toBeInTheDocument()
    expect(mockedGenerate).not.toHaveBeenCalled()
  })

  it('updates the list from the plan when the banner button is pressed', async () => {
    mockedGet.mockResolvedValue(list({ stale: true }))
    mockedGenerate.mockResolvedValue(list())
    const user = userEvent.setup()
    renderAt('p1')

    await user.click(await screen.findByRole('button', { name: 'Update from plan' }))

    await waitFor(() => expect(screen.queryByText(/plan has changed since this list was made/)).not.toBeInTheDocument())
    expect(mockedGenerate).toHaveBeenCalledWith('p1')
  })

  it('keeps the list and shows the banner when the automatic regeneration fails', async () => {
    mockedGet.mockResolvedValue(list({ stale: true, autoRegenerate: true }))
    mockedGenerate.mockRejectedValue(new Error('boom'))
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
    expect(screen.getByText(/plan has changed since this list was made/)).toBeInTheDocument()
  })

  it('shows no banner for a fresh list', async () => {
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
    expect(screen.queryByText(/plan has changed since this list was made/)).not.toBeInTheDocument()
    expect(mockedGenerate).not.toHaveBeenCalled()
  })

  it('lists what was combined automatically, with an Undo for each', async () => {
    mockedGet.mockResolvedValue(
      list({
        autoMerges: [
          { foldedIngredientId: 'f1', foldedName: 'large eggs', keptName: 'eggs', source: 'rules' },
          { foldedIngredientId: 'f2', foldedName: 'garlic cloves, minced', keptName: 'garlic cloves', source: 'rules' },
        ],
      }),
    )
    renderAt('p1')

    expect(await screen.findByText('Combined automatically')).toBeInTheDocument()
    expect(screen.getByText(/“large eggs” was combined into “eggs”/)).toBeInTheDocument()
    expect(screen.getByText(/“garlic cloves, minced” was combined into “garlic cloves”/)).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Undo' })).toHaveLength(2)
  })

  it('shows no "Combined automatically" section when nothing was combined', async () => {
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
    expect(screen.queryByText('Combined automatically')).not.toBeInTheDocument()
  })

  it('still renders when the API predates automatic merging and sends no autoMerges', async () => {
    mockedGet.mockResolvedValue({ ...list(), autoMerges: undefined } as unknown as GroceryList)
    renderAt('p1')

    expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
    expect(screen.queryByText('Combined automatically')).not.toBeInTheDocument()
  })

  it('undoes one automatic merge and shows the list the server returns', async () => {
    mockedGet.mockResolvedValue(
      list({ autoMerges: [{ foldedIngredientId: 'f1', foldedName: 'large eggs', keptName: 'eggs', source: 'rules' }] }),
    )
    mockedUndo.mockResolvedValue(list({ autoMerges: [] }))
    const user = userEvent.setup()
    renderAt('p1')

    await user.click(await screen.findByRole('button', { name: 'Undo' }))

    expect(mockedUndo).toHaveBeenCalledWith('l1', 'f1')
    await waitFor(() => expect(screen.queryByText('Combined automatically')).not.toBeInTheDocument())
  })

  it('shows an error and keeps the section when the undo fails', async () => {
    mockedGet.mockResolvedValue(
      list({ autoMerges: [{ foldedIngredientId: 'f1', foldedName: 'large eggs', keptName: 'eggs', source: 'rules' }] }),
    )
    mockedUndo.mockRejectedValue(new Error('boom'))
    const user = userEvent.setup()
    renderAt('p1')

    await user.click(await screen.findByRole('button', { name: 'Undo' }))

    expect(await screen.findByText('Could not undo that. Try again.')).toBeInTheDocument()
    expect(screen.getByText('Combined automatically')).toBeInTheDocument()
  })

  it('does not refetch (or regenerate) the list when the tab returns to the foreground', async () => {
    mockedGet.mockResolvedValue(list())
    renderAt('p1')
    await screen.findByText('2 cups flour')
    expect(mockedGet).toHaveBeenCalledTimes(1)

    await act(async () => {
      setVisibility('hidden')
      setVisibility('visible')
      window.dispatchEvent(new Event('focus'))
    })

    expect(mockedGet).toHaveBeenCalledTimes(1)
    expect(mockedGenerate).not.toHaveBeenCalled()
  })

  it('does not refetch (or regenerate) the list when the network reconnects', async () => {
    mockedGet.mockResolvedValue(list())
    renderAt('p1')
    await screen.findByText('2 cups flour')
    expect(mockedGet).toHaveBeenCalledTimes(1)

    await act(async () => {
      window.dispatchEvent(new Event('offline'))
      window.dispatchEvent(new Event('online'))
    })

    expect(mockedGet).toHaveBeenCalledTimes(1)
    expect(mockedGenerate).not.toHaveBeenCalled()
  })

  it('deletes the list after confirmation and navigates to the planner', async () => {
    mockedGet.mockResolvedValue(list())
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByText('Delete list'))
    await user.click(dialogButton('Delete list'))

    expect(mockedDeleteList).toHaveBeenCalledWith('l1')
    expect(await screen.findByText('planner page')).toBeInTheDocument()
  })

  it('does not show the deleted list again when the user comes straight back', async () => {
    mockedGet.mockResolvedValueOnce(list())
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: 30_000 }, mutations: { retry: false } },
    })
    const user = userEvent.setup()
    render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={['/grocery-list/p1']}>
          <Routes>
            <Route path="/grocery-list/:planId" element={<GroceryListPage />} />
            <Route path="/planner" element={<Link to="/grocery-list/p1">back to the grocery list</Link>} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    )

    await screen.findByText('2 cups flour')
    await user.click(screen.getByText('Delete list'))
    await user.click(dialogButton('Delete list'))
    mockedGet.mockRejectedValue(new ApiError(404, 'not_found', 'not found'))
    mockedGenerate.mockResolvedValue(list({ id: 'l2', items: [] }))
    await screen.findByText('back to the grocery list')
    expect(mockedGet).toHaveBeenCalledTimes(1)
    expect(mockedGenerate).not.toHaveBeenCalled()
    await user.click(screen.getByText('back to the grocery list'))

    expect(screen.queryByText('2 cups flour')).not.toBeInTheDocument()
    await waitFor(() => expect(mockedGenerate).toHaveBeenCalledWith('p1'))
    expect(mockedGet).toHaveBeenCalledTimes(2)
    await waitFor(() => expect(mockedListAmbiguities.mock.calls.map(([id]) => id)).toEqual(['l1', 'l2']))
  })

  it('warns that items added by hand are deleted with the list', async () => {
    mockedGet.mockResolvedValue(list())
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByText('Delete list'))

    expect(screen.getByRole('dialog', { name: 'Delete this grocery list?' })).toHaveTextContent(
      /including items you added yourself/,
    )
    expect(mockedDeleteList).not.toHaveBeenCalled()
  })

  it('does not delete the list when the user cancels the confirmation', async () => {
    mockedGet.mockResolvedValue(list())
    const nativeConfirm = vi.spyOn(window, 'confirm')
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByText('Delete list'))
    await user.click(dialogButton('Cancel'))

    expect(nativeConfirm).not.toHaveBeenCalled()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

    expect(mockedDeleteList).not.toHaveBeenCalled()
    expect(screen.getByText('2 cups flour')).toBeInTheDocument()
  })

  it('shows an error and stays put when deleting the list fails', async () => {
    mockedGet.mockResolvedValue(list())
    mockedDeleteList.mockRejectedValue(new Error('boom'))
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByText('Delete list'))
    await user.click(dialogButton('Delete list'))

    expect(await screen.findByText('Could not delete the grocery list. Try again.')).toBeInTheDocument()
    expect(screen.getByText('2 cups flour')).toBeInTheDocument()
  })

  const settle = () => act(() => new Promise<void>((resolve) => setTimeout(resolve, 20)))

  it('flips the box at once and does not wait for the server', async () => {
    mockedGet.mockResolvedValue(list())
    mockedSetChecked.mockReturnValue(new Promise(() => undefined))
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByLabelText('Check off flour'))

    expect(screen.getByLabelText('Check off flour')).toBeChecked()
    expect(mockedSetChecked).toHaveBeenCalledWith('i1', true)
  })

  it('keeps the checked state from the server response without reloading the list', async () => {
    mockedGet.mockResolvedValue(list())
    mockedSetChecked.mockResolvedValue({ ...list().items[0], isChecked: true })
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByLabelText('Check off flour'))
    await settle()

    expect(screen.getByLabelText('Check off flour')).toBeChecked()
    expect(mockedGet).toHaveBeenCalledTimes(1)
  })

  it('shows what the server returned for the item once it answers', async () => {
    mockedGet.mockResolvedValue(list())
    mockedSetChecked.mockResolvedValue({ ...list().items[0], isChecked: true, quantityUpdatedSinceChecked: true })
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByLabelText('Check off flour'))

    expect(await screen.findByText('updated')).toBeInTheDocument()
  })

  it('does not refetch ambiguities or unit conflicts when an item is checked off', async () => {
    mockedGet.mockResolvedValue(list())
    mockedSetChecked.mockResolvedValue({ ...list().items[0], isChecked: true })
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByLabelText('Check off flour'))
    await settle()

    expect(mockedListAmbiguities).toHaveBeenCalledTimes(1)
    expect(mockedListUnitConflicts).toHaveBeenCalledTimes(1)
  })

  it('does not refetch ambiguities or unit conflicts when a manual item is added', async () => {
    mockedGet.mockResolvedValue(list())
    mockedAddManual.mockResolvedValue({
      id: 'i2',
      ingredientName: 'Napkins',
      quantity: 1,
      unit: '',
      isChecked: false,
      isManual: true,
      quantityUpdatedSinceChecked: false,
    })
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.type(screen.getByPlaceholderText('Add an item…'), 'Napkins')
    await user.click(screen.getByText('Add'))

    await waitFor(() => expect(mockedGet).toHaveBeenCalledTimes(2))
    expect(mockedListAmbiguities).toHaveBeenCalledTimes(1)
    expect(mockedListUnitConflicts).toHaveBeenCalledTimes(1)
  })

  it('labels the quantity field of the add-item form', async () => {
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    await screen.findByText('2 cups flour')

    expect(screen.getByLabelText('Quantity')).toHaveValue(1)
  })

  it('refetches ambiguities and unit conflicts when an item is removed', async () => {
    mockedGet.mockResolvedValue(list())
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByLabelText('Remove flour'))

    await waitFor(() => expect(mockedListAmbiguities).toHaveBeenCalledTimes(2))
    expect(mockedListUnitConflicts).toHaveBeenCalledTimes(2)
  })

  it('shows an "updated" badge when a checked item\'s quantity changed since it was checked off', async () => {
    mockedGet.mockResolvedValue(list({ items: [{ ...list().items[0], isChecked: true, quantityUpdatedSinceChecked: true }] }))
    renderAt('p1')

    await screen.findByText('2 cups flour')
    expect(screen.getByText('updated')).toBeInTheDocument()
  })

  it('puts the box back and shows an error if saving the check-off fails', async () => {
    mockedGet.mockResolvedValue(list())
    mockedSetChecked.mockRejectedValue(new Error('boom'))
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByLabelText('Check off flour'))

    expect(await screen.findByText('Could not update that item. Try again.')).toBeInTheDocument()
    expect(screen.getByText('2 cups flour')).toBeInTheDocument()
    expect(screen.getByLabelText('Check off flour')).not.toBeChecked()
  })

  it('reloads the list after a failed check-off, since the server may have saved it anyway', async () => {
    mockedGet.mockResolvedValue(list())
    mockedSetChecked.mockRejectedValue(new Error('boom'))
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByLabelText('Check off flour'))

    await waitFor(() => expect(mockedGet).toHaveBeenCalledTimes(2))
  })

  it('shows the server state after a failed check-off when the server had saved it', async () => {
    mockedGet.mockResolvedValueOnce(list())
    mockedGet.mockResolvedValue(list({ items: [{ ...list().items[0], isChecked: true }] }))
    mockedSetChecked.mockRejectedValue(new Error('timed out'))
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByLabelText('Check off flour'))

    await waitFor(() => expect(screen.getByLabelText('Check off flour')).toBeChecked())
  })

  it('removes an item', async () => {
    mockedGet.mockResolvedValue(list())
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByLabelText('Remove flour'))

    expect(mockedRemove).toHaveBeenCalledWith('i1')
  })

  it('clears a shown error once a later action succeeds', async () => {
    mockedGet.mockResolvedValue(list())
    mockedSetChecked.mockRejectedValue(new Error('boom'))
    mockedRemove.mockResolvedValue(undefined)
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByLabelText('Check off flour'))
    expect(await screen.findByText('Could not update that item. Try again.')).toBeInTheDocument()

    await user.click(screen.getByLabelText('Remove flour'))

    await waitFor(() => expect(mockedRemove).toHaveBeenCalled())
    expect(screen.queryByText('Could not update that item. Try again.')).not.toBeInTheDocument()
  })

  it('adds a manual item via the form', async () => {
    mockedGet.mockResolvedValue(list())
    mockedAddManual.mockResolvedValue({
      id: 'i2',
      ingredientName: 'Napkins',
      quantity: 1,
      unit: '',
      isChecked: false,
      isManual: true,
      quantityUpdatedSinceChecked: false,
    })
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.type(screen.getByPlaceholderText('Add an item…'), 'Napkins')
    await user.click(screen.getByText('Add'))

    expect(mockedAddManual).toHaveBeenCalledWith('l1', 'Napkins', 1, '')
  })

  it('offers the DB-backed unit list for the manual-add item, not free text', async () => {
    mockedGet.mockResolvedValue(list())
    mockedAddManual.mockResolvedValue({
      id: 'm2',
      ingredientName: 'Napkins',
      quantity: 1,
      unit: 'tablespoon',
      isChecked: false,
      isManual: true,
      quantityUpdatedSinceChecked: false,
    })
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    const unitSelect = screen.getByLabelText('Unit (optional)')
    expect(unitSelect.tagName).toBe('SELECT')
    expect(screen.getByRole('option', { name: 'cup' })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: 'tablespoon' })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: 'gram' })).toBeInTheDocument()

    await user.type(screen.getByPlaceholderText('Add an item…'), 'Napkins')
    await user.selectOptions(unitSelect, 'tablespoon')
    await user.click(screen.getByText('Add'))

    expect(mockedAddManual).toHaveBeenCalledWith('l1', 'Napkins', 1, 'tablespoon')
  })

  it('shows an error and keeps the form input if adding a manual item fails', async () => {
    mockedGet.mockResolvedValue(list())
    mockedAddManual.mockRejectedValue(new Error('network error'))
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.type(screen.getByPlaceholderText('Add an item…'), 'Napkins')
    await user.click(screen.getByText('Add'))

    expect(await screen.findByText('Could not add that item. Try again.')).toBeInTheDocument()
  })

  it('shows ambiguities and resolves one as merge, keeping the chosen name', async () => {
    mockedGet.mockResolvedValue(list())
    const pair: AmbiguousPair = {
      id: 'a1_b1',
      ingredientA: { id: 'a1', name: 'olive oil' },
      ingredientB: { id: 'b1', name: 'extra virgin olive oil' },
    }
    mockedListAmbiguities.mockResolvedValueOnce([pair]).mockResolvedValue([])
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('Are these the same ingredient?')
    await user.click(screen.getByText('Merge as “extra virgin olive oil”'))

    expect(mockedResolve).toHaveBeenCalledWith('l1', 'a1_b1', 'merge', 'b1')
  })

  it("shows the judge's hint under a prompt when the pair has one", async () => {
    mockedGet.mockResolvedValue(list())
    const pair: AmbiguousPair = {
      id: 'a1_b1',
      ingredientA: { id: 'a1', name: 'olive oil' },
      ingredientB: { id: 'b1', name: 'extra virgin olive oil' },
      hint: 'table vs kosher salt; often swapped',
    }
    mockedListAmbiguities.mockResolvedValueOnce([pair]).mockResolvedValue([])
    renderAt('p1')

    expect(await screen.findByText('table vs kosher salt; often swapped')).toBeInTheDocument()
  })

  it('shows nothing extra when a pair has no hint', async () => {
    mockedGet.mockResolvedValue(list())
    const pair: AmbiguousPair = {
      id: 'a1_b1',
      ingredientA: { id: 'a1', name: 'olive oil' },
      ingredientB: { id: 'b1', name: 'extra virgin olive oil' },
    }
    mockedListAmbiguities.mockResolvedValueOnce([pair]).mockResolvedValue([])
    const { container } = renderAt('p1')

    await screen.findByText('Are these the same ingredient?')
    expect(container.querySelector(`.${styles.ambiguityHint}`)).not.toBeInTheDocument()
  })

  it('shows unit conflicts and resolves one with a density entry', async () => {
    mockedGet.mockResolvedValue(list())
    const conflict: UnitConflict = { ingredientId: 'milk1', ingredientName: 'milk' }
    mockedListUnitConflicts.mockResolvedValueOnce([conflict]).mockResolvedValue([])
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('milk')
    await user.selectOptions(screen.getByLabelText('Reference unit for milk'), 'cup')
    await user.type(screen.getByLabelText('Weight in grams for milk'), '240')
    await user.selectOptions(screen.getByLabelText('Unit to keep for milk'), 'gram')
    await user.click(screen.getByText('Save'))

    expect(mockedResolveUnitConflict).toHaveBeenCalledWith('l1', 'milk1', 'cup', 240, 'gram')
  })

  it('offers only volume units for the reference unit, and volume+weight (not count) for the unit to keep', async () => {
    mockedGet.mockResolvedValue(list())
    const conflict: UnitConflict = { ingredientId: 'milk1', ingredientName: 'milk' }
    mockedListUnitConflicts.mockResolvedValueOnce([conflict]).mockResolvedValue([])
    mockedListUnits.mockResolvedValue([
      { id: 'u-cup', name: 'cup', abbreviation: 'c', unitType: 'volume' },
      { id: 'u-gram', name: 'gram', abbreviation: 'g', unitType: 'weight' },
      { id: 'u-piece', name: 'piece', abbreviation: 'piece', unitType: 'count' },
    ])
    renderAt('p1')

    await screen.findByText('milk')

    const referenceSelect = screen.getByLabelText('Reference unit for milk') as HTMLSelectElement
    const referenceOptionLabels = Array.from(referenceSelect.options).map((o) => o.value)
    expect(referenceOptionLabels).toEqual(['cup'])

    const preferredSelect = screen.getByLabelText('Unit to keep for milk') as HTMLSelectElement
    const preferredOptionLabels = Array.from(preferredSelect.options).map((o) => o.value)
    expect(preferredOptionLabels).toEqual(['', 'cup', 'gram'])
  })

  it('shows the total conflict count next to the unresolved status', async () => {
    mockedGet.mockResolvedValue(list())
    mockedListAmbiguities.mockResolvedValue([
      { id: 'a1_b1', ingredientA: { id: 'a1', name: 'olive oil' }, ingredientB: { id: 'b1', name: 'extra virgin olive oil' } },
    ])
    mockedListUnitConflicts.mockResolvedValue([{ ingredientId: 'milk1', ingredientName: 'milk' }])
    renderAt('p1')

    expect(await screen.findByText('2 unresolved')).toBeInTheDocument()
  })

  it('omits the count once no conflicts remain', async () => {
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    expect(await screen.findByText('unresolved')).toBeInTheDocument()
  })

  it('disables the Approve button while conflicts remain unresolved', async () => {
    mockedGet.mockResolvedValue(list())
    mockedListAmbiguities.mockResolvedValue([
      { id: 'a1_b1', ingredientA: { id: 'a1', name: 'olive oil' }, ingredientB: { id: 'b1', name: 'extra virgin olive oil' } },
    ])
    renderAt('p1')

    await screen.findByText('Approve')
    await waitFor(() => expect(screen.getByText('Approve')).toBeDisabled())
  })

  it('enables the Approve button once no conflicts remain', async () => {
    mockedGet.mockResolvedValue(list())
    renderAt('p1')

    expect(await screen.findByText('Approve')).toBeEnabled()
  })

  it('shows a 409 error message when approving with unresolved ambiguities', async () => {
    mockedGet.mockResolvedValue(list())
    mockedApprove.mockRejectedValue(new ApiError(409, 'conflict', 'unresolved ambiguous pairs remain'))
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByText('Approve'))

    expect(await screen.findByText(/Resolve all flagged ambiguous ingredients/)).toBeInTheDocument()
  })

  it('approves successfully and updates the status shown', async () => {
    mockedGet.mockResolvedValue(list())
    mockedApprove.mockResolvedValue(list({ status: 'approved', approvedAt: '2026-09-06T12:00:00Z' }))
    const user = userEvent.setup()
    renderAt('p1')

    await screen.findByText('2 cups flour')
    await user.click(screen.getByText('Approve'))

    await waitFor(() => expect(screen.getByText('approved')).toBeInTheDocument())
  })

  describe('returning to the planner', () => {
    function Where() {
      const location = useLocation()
      return <p data-testid="where">{location.pathname + location.search}</p>
    }

    function renderAtUrl(url: string) {
      return render(
        <TestQueryProvider>
          <MemoryRouter initialEntries={[url]}>
            <Routes>
              <Route path="/grocery-list/:planId" element={<GroceryListPage />} />
              <Route path="/planner" element={<Where />} />
            </Routes>
          </MemoryRouter>
        </TestQueryProvider>,
      )
    }

    it('links back to the planner week it was opened from', async () => {
      mockedGet.mockResolvedValue(list())
      renderAtUrl('/grocery-list/p1?week=2026-11-08')

      expect(await screen.findByRole('link', { name: /Back to planner/ })).toHaveAttribute('href', '/planner?week=2026-11-08')
    })

    it('links to the plain planner when no week was given', async () => {
      mockedGet.mockResolvedValue(list())
      renderAtUrl('/grocery-list/p1')

      expect(await screen.findByRole('link', { name: /Back to planner/ })).toHaveAttribute('href', '/planner')
    })

    it('ignores a malformed week', async () => {
      mockedGet.mockResolvedValue(list())
      renderAtUrl('/grocery-list/p1?week=nonsense')

      expect(await screen.findByRole('link', { name: /Back to planner/ })).toHaveAttribute('href', '/planner')
    })

    it('goes back to that week after the list is deleted', async () => {
      mockedGet.mockResolvedValue(list())
      const user = userEvent.setup()
      renderAtUrl('/grocery-list/p1?week=2026-11-08')

      await screen.findByText('2 cups flour')
      await user.click(screen.getByText('Delete list'))
      await user.click(dialogButton('Delete list'))

      expect(await screen.findByTestId('where')).toHaveTextContent('/planner?week=2026-11-08')
    })
  })

  describe('when the planner already knows whether the week has a list', () => {
    const WEEK = '2026-09-06'

    function cachedPlan(hasGroceryList: boolean): WeeklyPlan {
      return { id: 'p1', weekStartDate: WEEK, mode: 'list', modeLocked: true, hasGroceryList, slots: [] }
    }

    function renderWithCachedPlan(plan: WeeklyPlan) {
      const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 30_000 }, mutations: { retry: false } } })
      client.setQueryData(weeklyPlanKey(WEEK), plan)
      render(
        <QueryClientProvider client={client}>
          <MemoryRouter initialEntries={[`/grocery-list/p1?week=${WEEK}`]}>
            <Routes>
              <Route path="/grocery-list/:planId" element={<GroceryListPage />} />
            </Routes>
          </MemoryRouter>
        </QueryClientProvider>,
      )
      return client
    }

    it('generates straight away without asking for a list that is not there', async () => {
      mockedGenerate.mockResolvedValue(list())
      renderWithCachedPlan(cachedPlan(false))

      expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
      expect(mockedGenerate).toHaveBeenCalledWith('p1')
      expect(mockedGet).not.toHaveBeenCalled()
    })

    it('records on the cached week that the list now exists', async () => {
      mockedGenerate.mockResolvedValue(list())
      const client = renderWithCachedPlan(cachedPlan(false))

      await screen.findByText('2 cups flour')

      expect(client.getQueryData<WeeklyPlan>(weeklyPlanKey(WEEK))?.hasGroceryList).toBe(true)
    })

    it('loads the existing list without generating when the week has one', async () => {
      mockedGet.mockResolvedValue(list())
      renderWithCachedPlan(cachedPlan(true))

      expect(await screen.findByText('2 cups flour')).toBeInTheDocument()
      expect(mockedGenerate).not.toHaveBeenCalled()
    })

    it('shows a loader while the list is being generated', async () => {
      mockedGenerate.mockReturnValue(new Promise(() => {}))
      renderWithCachedPlan(cachedPlan(false))

      expect(await screen.findByRole('status')).toHaveTextContent('Loading…')
      expect(screen.getByText('Generating your grocery list…')).toBeInTheDocument()
    })
  })
})
