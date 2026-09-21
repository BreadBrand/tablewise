import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { RecipesLayout } from './RecipesLayout'
import { RecipesEmptyState } from './RecipesEmptyState'
import { RecipeDetailPane } from './RecipeDetailPane'
import { TestQueryProvider } from '../test/TestQueryProvider'
import { useMediaQuery } from '../lib/useMediaQuery'
import * as api from '../lib/api'
import { dialogButton } from '../test/dialog'
import type { Recipe } from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return { ...actual, listRecipes: vi.fn(), getRecipe: vi.fn(), deleteRecipe: vi.fn() }
})

vi.mock('../lib/useMediaQuery', () => ({ useMediaQuery: vi.fn().mockReturnValue(false) }))

const mockedList = vi.mocked(api.listRecipes)
const mockedGet = vi.mocked(api.getRecipe)
const mockedDelete = vi.mocked(api.deleteRecipe)
const mockedUseMediaQuery = vi.mocked(useMediaQuery)

function recipe(overrides: Partial<Recipe> = {}): Recipe {
  return {
    id: 'r1',
    title: 'Oatmeal',
    instructions: ['Cook it.'],
    instructionsNotNeeded: false,
    servings: 2,
    sourceType: 'manual',
    sourceUrl: null,
    attributionName: null,
    attributionUrl: null,
    mealTypes: ['breakfast'],
    ingredients: [],
    ...overrides,
  }
}

function renderAt(path: string) {
  return render(
    <TestQueryProvider>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/recipes" element={<RecipesLayout />}>
            <Route index element={<RecipesEmptyState />} />
            <Route path=":id" element={<RecipeDetailPane />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </TestQueryProvider>,
  )
}

describe('RecipesLayout', () => {
  beforeEach(() => {
    mockedList.mockReset()
    mockedGet.mockReset()
    mockedDelete.mockReset()
    mockedUseMediaQuery.mockReset().mockReturnValue(false)
  })

  it('renders the recipe list and the empty state at /recipes', async () => {
    mockedList.mockResolvedValue([recipe()])
    renderAt('/recipes')

    expect(await screen.findByText('Oatmeal')).toBeInTheDocument()
    expect(screen.getByText('Select a recipe to view details.')).toBeInTheDocument()
  })

  it('selecting a recipe shows its detail pane and highlights the row, without unmounting the list', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r1', title: 'Oatmeal' }), recipe({ id: 'r2', title: 'Pancakes' })])
    mockedGet.mockResolvedValue(recipe({ id: 'r2', title: 'Pancakes' }))
    const user = userEvent.setup()
    renderAt('/recipes')

    await screen.findByText('Oatmeal')
    await user.click(screen.getByRole('link', { name: /Pancakes/ }))

    expect(await screen.findByRole('heading', { name: 'Pancakes' })).toBeInTheDocument()
    expect(screen.getByText('Oatmeal')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Pancakes/ })).toHaveAttribute('aria-current', 'page')
    expect(mockedList).toHaveBeenCalledTimes(1)
  })

  it('re-fetches with the search term after the debounce', async () => {
    mockedList.mockResolvedValue([])
    const user = userEvent.setup()
    renderAt('/recipes')

    await waitFor(() => expect(mockedList).toHaveBeenCalledWith({ search: '', mealType: '' }))
    mockedList.mockClear()

    await user.type(screen.getByPlaceholderText('Search by title…'), 'pancakes')

    await waitFor(() => expect(mockedList).toHaveBeenCalledWith({ search: 'pancakes', mealType: '' }), {
      timeout: 1000,
    })
  })

  it('on mobile, hides the list behind a browse button and shows the empty state', async () => {
    mockedUseMediaQuery.mockReturnValue(true)
    mockedList.mockResolvedValue([recipe({ title: 'Oatmeal' })])
    renderAt('/recipes')

    expect(await screen.findByRole('button', { name: 'Browse recipes' })).toBeInTheDocument()
    expect(screen.getByText('Tap the recipes icon to browse and select a recipe.')).toBeInTheDocument()
    expect(screen.queryByText('Oatmeal')).not.toBeInTheDocument()
  })

  it('on mobile, opening the browse button reveals the list, and selecting a recipe closes it and shows the detail', async () => {
    mockedUseMediaQuery.mockReturnValue(true)
    mockedList.mockResolvedValue([recipe({ id: 'r1', title: 'Oatmeal' })])
    mockedGet.mockResolvedValue(recipe({ id: 'r1', title: 'Oatmeal' }))
    const user = userEvent.setup()
    renderAt('/recipes')

    await user.click(await screen.findByRole('button', { name: 'Browse recipes' }))
    await user.click(await screen.findByRole('link', { name: /Oatmeal/ }))

    expect(await screen.findByRole('heading', { name: 'Oatmeal' })).toBeInTheDocument()
    expect(screen.queryByTestId('bottom-sheet-backdrop')).not.toBeInTheDocument()
  })

  it('renders the "Recipes" page heading regardless of whether a recipe is selected', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r1', title: 'Oatmeal' })])
    mockedGet.mockResolvedValue(recipe({ id: 'r1', title: 'Oatmeal' }))
    const user = userEvent.setup()
    renderAt('/recipes')

    expect(await screen.findByRole('heading', { name: 'Recipes', level: 1 })).toBeInTheDocument()

    await user.click(await screen.findByRole('link', { name: /Oatmeal/ }))

    await screen.findByRole('heading', { name: 'Oatmeal' })
    expect(screen.getByRole('heading', { name: 'Recipes', level: 1 })).toBeInTheDocument()
  })

  // Regression for: RecipeDetailPane isn't remounted by React Router across
  // sibling /recipes/:id matches, so its delete-mutation error state used to
  // leak from a previously-viewed recipe onto whichever recipe is selected
  // next. RecipesLayout is the right place for this test since it's the only
  // place a real navigation between two :id matches can happen within one
  // render tree.
  it('clears a stale delete error from a previous recipe when a different recipe is selected', async () => {
    const recipeA = recipe({ id: 'r1', title: 'Oatmeal', sourceType: 'manual' })
    const recipeB = recipe({ id: 'r2', title: 'Pancakes', sourceType: 'manual' })
    mockedList.mockResolvedValue([recipeA, recipeB])
    mockedGet.mockImplementation((id: string) => Promise.resolve(id === 'r1' ? recipeA : recipeB))
    mockedDelete.mockRejectedValue(
      new api.ApiError(409, 'recipe_in_use', 'This recipe is used in a weekly plan. Remove it from your plan before deleting it.'),
    )
    const user = userEvent.setup()
    renderAt('/recipes')

    await user.click(await screen.findByRole('link', { name: /Oatmeal/ }))
    await screen.findByRole('heading', { name: 'Oatmeal' })
    await user.click(screen.getByText('Delete'))
    await user.click(dialogButton('Delete recipe'))
    expect(await screen.findByText(/used in a weekly plan/)).toBeInTheDocument()

    await user.click(screen.getByRole('link', { name: /Pancakes/ }))

    expect(await screen.findByRole('heading', { name: 'Pancakes' })).toBeInTheDocument()
    expect(screen.queryByText(/used in a weekly plan/)).not.toBeInTheDocument()
  })
})
