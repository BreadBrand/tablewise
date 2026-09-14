import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { RecipeSearchPicker } from './RecipeSearchPicker'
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

describe('RecipeSearchPicker', () => {
  beforeEach(() => {
    mockedList.mockReset()
  })

  it('renders recipes returned by the API', async () => {
    mockedList.mockResolvedValue([recipe()])
    render(<RecipeSearchPicker onPick={vi.fn()} />)

    expect(await screen.findByText('Oatmeal')).toBeInTheDocument()
  })

  it('calls onPick with the recipe id when a recipe is tapped', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r42', title: 'Pancakes' })])
    const onPick = vi.fn()
    const user = userEvent.setup()
    render(<RecipeSearchPicker onPick={onPick} />)

    await user.click(await screen.findByText('Pancakes'))

    expect(onPick).toHaveBeenCalledWith('r42')
  })

  it('re-queries with the search and meal-type filters', async () => {
    mockedList.mockResolvedValue([])
    const user = userEvent.setup()
    render(<RecipeSearchPicker onPick={vi.fn()} />)

    await waitFor(() => expect(mockedList).toHaveBeenCalledWith({ search: '', mealType: '' }))
    mockedList.mockClear()

    await user.type(screen.getByPlaceholderText('Search by title…'), 'pancakes')
    await user.selectOptions(screen.getByRole('combobox'), 'breakfast')

    await waitFor(
      () => expect(mockedList).toHaveBeenCalledWith({ search: 'pancakes', mealType: 'breakfast' }),
      { timeout: 1000 },
    )
  })
})
