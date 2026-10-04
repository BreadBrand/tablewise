import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { RecipeSearchPicker } from './RecipeSearchPicker'
import { TestQueryProvider } from '../test/TestQueryProvider'
import * as api from '../lib/api'
import type { Recipe } from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return { ...actual, listRecipes: vi.fn() }
})

const mockedList = vi.mocked(api.listRecipes)

function recipe(overrides: Partial<Recipe> = {}): Recipe {
  return {
    id: 'r1',
    title: 'Oatmeal',
    instructions: ['N/A'],
    instructionsNotNeeded: false,
    servings: 1,
    sourceType: 'starter',
    sourceUrl: null,
    attributionName: null,
    attributionUrl: null,
    mealTypes: ['breakfast'],
    ingredients: [],
    ...overrides,
  }
}

function renderPicker(onPick = vi.fn()) {
  return render(
    <TestQueryProvider>
      <RecipeSearchPicker onPick={onPick} />
    </TestQueryProvider>,
  )
}

describe('RecipeSearchPicker', () => {
  beforeEach(() => {
    mockedList.mockReset()
  })

  it('renders recipes returned by the API', async () => {
    mockedList.mockResolvedValue([recipe()])
    renderPicker()

    expect(await screen.findByText('Oatmeal')).toBeInTheDocument()
  })

  it('calls onPick with the recipe id when a recipe is tapped', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r42', title: 'Pancakes' })])
    const onPick = vi.fn()
    const user = userEvent.setup()
    renderPicker(onPick)

    await user.click(await screen.findByText('Pancakes'))

    expect(onPick).toHaveBeenCalledWith('r42')
  })

  it('shows no selection state when it is not given a selection', async () => {
    mockedList.mockResolvedValue([recipe({ title: 'Pancakes' })])
    renderPicker()

    expect(await screen.findByRole('button', { name: 'Pancakes' })).not.toHaveAttribute('aria-pressed')
  })

  it('marks the selected recipes as pressed when it is given a selection', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r1', title: 'Pancakes' }), recipe({ id: 'r2', title: 'Waffles' })])
    render(
      <TestQueryProvider>
        <RecipeSearchPicker onPick={vi.fn()} selectedIds={['r2']} />
      </TestQueryProvider>,
    )

    expect(await screen.findByRole('button', { name: 'Waffles' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: 'Pancakes' })).toHaveAttribute('aria-pressed', 'false')
  })

  it('re-queries with the search and meal-type filters', async () => {
    mockedList.mockResolvedValue([])
    const user = userEvent.setup()
    renderPicker()

    await waitFor(() => expect(mockedList).toHaveBeenCalledWith({ search: '', mealType: '' }))
    mockedList.mockClear()

    await user.type(screen.getByPlaceholderText('Search by title…'), 'pancakes')
    await user.selectOptions(screen.getByRole('combobox'), 'breakfast')

    await waitFor(
      () => expect(mockedList).toHaveBeenCalledWith({ search: 'pancakes', mealType: 'breakfast' }),
      { timeout: 1000 },
    )
  })

  it('does not show stale results when an earlier, slower search resolves after a newer one', async () => {
    let resolveSalt: (v: Recipe[]) => void = () => {}
    let resolveFlour: (v: Recipe[]) => void = () => {}
    mockedList.mockImplementation(({ search } = {}) => {
      if (search === 'salt') return new Promise((resolve) => (resolveSalt = resolve))
      if (search === 'flour') return new Promise((resolve) => (resolveFlour = resolve))
      return Promise.resolve([])
    })
    const user = userEvent.setup()
    renderPicker()

    const input = screen.getByPlaceholderText('Search by title…')
    await user.type(input, 'salt')
    await waitFor(() => expect(mockedList).toHaveBeenCalledWith({ search: 'salt', mealType: '' }), {
      timeout: 1000,
    })

    await user.clear(input)
    await user.type(input, 'flour')
    await waitFor(() => expect(mockedList).toHaveBeenCalledWith({ search: 'flour', mealType: '' }), {
      timeout: 1000,
    })

    resolveFlour([recipe({ id: 'r-flour', title: 'Bread' })])
    await waitFor(() => expect(screen.getByText('Bread')).toBeInTheDocument())

    resolveSalt([recipe({ id: 'r-salt', title: 'Brine' })])
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(screen.queryByText('Brine')).not.toBeInTheDocument()
    expect(screen.getByText('Bread')).toBeInTheDocument()
  })
})
