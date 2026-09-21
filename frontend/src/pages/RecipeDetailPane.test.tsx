import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { RecipeDetailPane } from './RecipeDetailPane'
import { TestQueryProvider } from '../test/TestQueryProvider'
import * as api from '../lib/api'
import { dialogButton } from '../test/dialog'
import type { Recipe } from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return { ...actual, getRecipe: vi.fn(), deleteRecipe: vi.fn() }
})

const mockedGet = vi.mocked(api.getRecipe)
const mockedDelete = vi.mocked(api.deleteRecipe)

function recipe(overrides: Partial<Recipe> = {}): Recipe {
  return {
    id: 'r1',
    title: 'Chicken Francese',
    instructions: ['Dredge and fry.'],
    instructionsNotNeeded: false,
    servings: 4,
    sourceType: 'starter',
    sourceUrl: null,
    attributionName: null,
    attributionUrl: null,
    mealTypes: ['dinner'],
    ingredients: [{ ingredientName: 'chicken', quantity: 1, unit: 'lb' }],
    ...overrides,
  }
}

function renderAt(id: string) {
  return render(
    <TestQueryProvider>
      <MemoryRouter initialEntries={[`/recipes/${id}`]}>
        <Routes>
          <Route path="/recipes/:id" element={<RecipeDetailPane />} />
          <Route path="/recipes" element={<p>recipes root</p>} />
        </Routes>
      </MemoryRouter>
    </TestQueryProvider>,
  )
}

describe('RecipeDetailPane', () => {
  beforeEach(() => {
    mockedGet.mockReset()
    mockedDelete.mockReset()
  })

  it('renders title, ingredients, and instructions', async () => {
    mockedGet.mockResolvedValue(recipe())
    renderAt('r1')

    expect(await screen.findByRole('heading', { name: 'Chicken Francese' })).toBeInTheDocument()
    expect(screen.getByText(/1 lb chicken/)).toBeInTheDocument()
    expect(screen.getByText('Dredge and fry.')).toBeInTheDocument()
  })

  it('shows attribution as a link when a URL is present (FR7b)', async () => {
    mockedGet.mockResolvedValue(
      recipe({ attributionName: 'Sip & Feast', attributionUrl: 'https://example.com/francese' }),
    )
    renderAt('r1')

    const link = await screen.findByRole('link', { name: 'Sip & Feast' })
    expect(link).toHaveAttribute('href', 'https://example.com/francese')
  })

  it('hides Edit/Delete for starter recipes', async () => {
    mockedGet.mockResolvedValue(recipe({ sourceType: 'starter' }))
    renderAt('r1')

    await screen.findByRole('heading', { name: 'Chicken Francese' })
    expect(screen.queryByText('Edit')).not.toBeInTheDocument()
    expect(screen.queryByText('Delete')).not.toBeInTheDocument()
  })

  it('shows Edit/Delete for a manually-created recipe', async () => {
    mockedGet.mockResolvedValue(recipe({ sourceType: 'manual' }))
    renderAt('r1')

    expect(await screen.findByText('Edit')).toBeInTheDocument()
    expect(screen.getByText('Delete')).toBeInTheDocument()
  })

  it('shows an error when the recipe cannot be loaded', async () => {
    mockedGet.mockRejectedValue(new Error('not found'))
    renderAt('does-not-exist')

    expect(await screen.findByText('Recipe not found.')).toBeInTheDocument()
  })

  it('deletes the recipe after confirmation and navigates to /recipes', async () => {
    mockedGet.mockResolvedValue(recipe({ sourceType: 'manual' }))
    mockedDelete.mockResolvedValue(undefined)
    const user = userEvent.setup()
    renderAt('r1')

    await screen.findByText('Delete')
    await user.click(screen.getByText('Delete'))
    await user.click(dialogButton('Delete recipe'))

    expect(mockedDelete).toHaveBeenCalledWith('r1')
    expect(await screen.findByText('recipes root')).toBeInTheDocument()
  })

  it('shows the server error and stays put when delete fails (e.g. still planned)', async () => {
    mockedGet.mockResolvedValue(recipe({ sourceType: 'manual' }))
    mockedDelete.mockRejectedValue(
      new api.ApiError(409, 'recipe_in_use', 'This recipe is used in a weekly plan. Remove it from your plan before deleting it.'),
    )
    const user = userEvent.setup()
    renderAt('r1')

    await screen.findByText('Delete')
    await user.click(screen.getByText('Delete'))
    await user.click(dialogButton('Delete recipe'))

    expect(await screen.findByText(/used in a weekly plan/)).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Chicken Francese' })).toBeInTheDocument()
  })

  it('keeps showing an already-loaded recipe through a transient revalidation error', async () => {
    // A background refetch failure shouldn't blank out a recipe that's
    // already rendered from a prior successful fetch -- only a failure with
    // no data at all (e.g. a bad id) should show "Recipe not found."
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    client.setQueryData(['recipe', 'r1'], recipe())
    mockedGet.mockRejectedValue(new Error('network blip'))

    render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={['/recipes/r1']}>
          <Routes>
            <Route path="/recipes/:id" element={<RecipeDetailPane />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    )

    expect(screen.getByRole('heading', { name: 'Chicken Francese' })).toBeInTheDocument()
    await waitFor(() => expect(mockedGet).toHaveBeenCalled())
    expect(screen.getByRole('heading', { name: 'Chicken Francese' })).toBeInTheDocument()
    expect(screen.queryByText('Recipe not found.')).not.toBeInTheDocument()
  })

  it('does not delete when the user cancels the confirmation', async () => {
    mockedGet.mockResolvedValue(recipe({ sourceType: 'manual' }))
    const nativeConfirm = vi.spyOn(window, 'confirm')
    const user = userEvent.setup()
    renderAt('r1')

    await screen.findByText('Delete')
    await user.click(screen.getByText('Delete'))
    await user.click(dialogButton('Cancel'))

    expect(nativeConfirm).not.toHaveBeenCalled()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

    expect(mockedDelete).not.toHaveBeenCalled()
    expect(screen.getByRole('heading', { name: 'Chicken Francese' })).toBeInTheDocument()
  })
})
