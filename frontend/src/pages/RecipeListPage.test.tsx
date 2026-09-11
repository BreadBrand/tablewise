import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { RecipeListPage } from './RecipeListPage'
import * as api from '../lib/api'
import type { Recipe } from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return { ...actual, listRecipes: vi.fn(), deleteRecipe: vi.fn() }
})

const mockedList = vi.mocked(api.listRecipes)
const mockedDelete = vi.mocked(api.deleteRecipe)

function recipe(overrides: Partial<Recipe> = {}): Recipe {
  return {
    id: 'r1',
    title: 'Oatmeal',
    instructions: ['Cook it.'],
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

describe('RecipeListPage', () => {
  beforeEach(() => {
    mockedList.mockReset()
    mockedDelete.mockReset()
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders the recipes returned by the API', async () => {
    mockedList.mockResolvedValue([recipe()])
    render(
      <MemoryRouter>
        <RecipeListPage />
      </MemoryRouter>,
    )

    expect(await screen.findByText('Oatmeal')).toBeInTheDocument()
  })

  it('shows attribution with a link when a URL is present', async () => {
    mockedList.mockResolvedValue([
      recipe({ attributionName: 'EatingWell', attributionUrl: 'https://example.com/oatmeal' }),
    ])
    render(
      <MemoryRouter>
        <RecipeListPage />
      </MemoryRouter>,
    )

    const link = await screen.findByRole('link', { name: 'EatingWell' })
    expect(link).toHaveAttribute('href', 'https://example.com/oatmeal')
  })

  it('does not show edit/delete controls for starter recipes', async () => {
    mockedList.mockResolvedValue([recipe({ sourceType: 'starter' })])
    render(
      <MemoryRouter>
        <RecipeListPage />
      </MemoryRouter>,
    )

    await screen.findByText('Oatmeal')
    expect(screen.queryByText('Edit')).not.toBeInTheDocument()
    expect(screen.queryByText('Delete')).not.toBeInTheDocument()
    expect(screen.getByText(/starter recipe/)).toBeInTheDocument()
  })

  it('re-fetches with the search term after the debounce', async () => {
    mockedList.mockResolvedValue([])
    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <RecipeListPage />
      </MemoryRouter>,
    )

    await waitFor(() => expect(mockedList).toHaveBeenCalledWith({ search: '', mealType: '' }))
    mockedList.mockClear()

    await user.type(screen.getByPlaceholderText('Search by title…'), 'pancakes')

    await waitFor(() => expect(mockedList).toHaveBeenCalledWith({ search: 'pancakes', mealType: '' }), {
      timeout: 1000,
    })
  })

  it('deletes a recipe after confirmation and removes it from the list', async () => {
    mockedList.mockResolvedValue([recipe()])
    mockedDelete.mockResolvedValue(undefined)
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <RecipeListPage />
      </MemoryRouter>,
    )

    await screen.findByText('Oatmeal')
    await user.click(screen.getByText('Delete'))

    expect(mockedDelete).toHaveBeenCalledWith('r1')
    await waitFor(() => expect(screen.queryByText('Oatmeal')).not.toBeInTheDocument())
  })

  it('shows the server error and keeps the recipe listed when delete fails (e.g. still planned)', async () => {
    mockedList.mockResolvedValue([recipe()])
    mockedDelete.mockRejectedValue(
      new api.ApiError(409, 'recipe_in_use', 'This recipe is used in a weekly plan. Remove it from your plan before deleting it.'),
    )
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <RecipeListPage />
      </MemoryRouter>,
    )

    await screen.findByText('Oatmeal')
    await user.click(screen.getByText('Delete'))

    expect(await screen.findByText(/used in a weekly plan/)).toBeInTheDocument()
    expect(screen.getByText('Oatmeal')).toBeInTheDocument()
  })

  it('does not delete when the user cancels the confirmation', async () => {
    mockedList.mockResolvedValue([recipe()])
    vi.spyOn(window, 'confirm').mockReturnValue(false)
    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <RecipeListPage />
      </MemoryRouter>,
    )

    await screen.findByText('Oatmeal')
    await user.click(screen.getByText('Delete'))

    expect(mockedDelete).not.toHaveBeenCalled()
    expect(screen.getByText('Oatmeal')).toBeInTheDocument()
  })
})
