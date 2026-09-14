import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ReactElement } from 'react'
import { RecipePicker, RECIPE_DRAG_MIME } from './RecipePicker'
import { TestQueryProvider } from '../test/TestQueryProvider'
import * as api from '../lib/api'
import type { Recipe, Unit } from '../lib/api'

function renderPicker(ui: ReactElement) {
  return render(<TestQueryProvider>{ui}</TestQueryProvider>)
}

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return { ...actual, listRecipes: vi.fn(), createRecipe: vi.fn(), searchIngredients: vi.fn(), listUnits: vi.fn() }
})

const mockedList = vi.mocked(api.listRecipes)
const mockedCreate = vi.mocked(api.createRecipe)
const mockedSearchIngredients = vi.mocked(api.searchIngredients)
const mockedListUnits = vi.mocked(api.listUnits)

const UNITS: Unit[] = [{ id: 'u1', name: 'cup', abbreviation: 'c', unitType: 'volume' }]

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

describe('RecipePicker', () => {
  beforeEach(() => {
    mockedList.mockReset()
    mockedCreate.mockReset()
    mockedSearchIngredients.mockReset().mockResolvedValue([])
    mockedListUnits.mockReset().mockResolvedValue(UNITS)
  })

  it('renders recipes returned by the API as draggable cards', async () => {
    mockedList.mockResolvedValue([recipe()])
    renderPicker(<RecipePicker />)

    const card = await screen.findByText('Oatmeal')
    expect(card.closest('[draggable]')).toHaveAttribute('draggable', 'true')
  })

  it('sets the recipe id as the drag payload on dragstart', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r42' })])
    renderPicker(<RecipePicker />)

    const card = (await screen.findByText('Oatmeal')).closest('[draggable]') as Element
    const setData = vi.fn()
    fireEvent.dragStart(card, { dataTransfer: { setData, effectAllowed: '' } })

    expect(setData).toHaveBeenCalledWith(RECIPE_DRAG_MIME, 'r42')
  })

  it('clicking a card selects it (keyboard-accessible alternative to drag-and-drop)', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r42', title: 'Oatmeal' })])
    const onSelect = vi.fn()
    const user = userEvent.setup()
    renderPicker(<RecipePicker selectedRecipeId={null} onSelect={onSelect} />)

    const card = await screen.findByText('Oatmeal')
    await user.click(card)

    expect(onSelect).toHaveBeenCalledWith({ id: 'r42', title: 'Oatmeal' })
  })

  it('clicking an already-selected card deselects it', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r42', title: 'Oatmeal' })])
    const onSelect = vi.fn()
    const user = userEvent.setup()
    renderPicker(<RecipePicker selectedRecipeId="r42" onSelect={onSelect} />)

    await user.click(await screen.findByText('Oatmeal'))

    expect(onSelect).toHaveBeenCalledWith(null)
  })

  it('is focusable and activatable with the keyboard (Enter)', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r42', title: 'Oatmeal' })])
    const onSelect = vi.fn()
    const user = userEvent.setup()
    renderPicker(<RecipePicker selectedRecipeId={null} onSelect={onSelect} />)

    const card = (await screen.findByText('Oatmeal')).closest('[draggable]') as HTMLElement
    card.focus()
    await user.keyboard('{Enter}')

    expect(onSelect).toHaveBeenCalledWith({ id: 'r42', title: 'Oatmeal' })
  })

  it('marks the selected card with aria-pressed', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r42', title: 'Oatmeal' })])
    renderPicker(<RecipePicker selectedRecipeId="r42" onSelect={vi.fn()} />)

    const card = (await screen.findByText('Oatmeal')).closest('[draggable]') as HTMLElement
    expect(card).toHaveAttribute('aria-pressed', 'true')
  })

  it('re-queries with the search and meal-type filters (FR13a)', async () => {
    mockedList.mockResolvedValue([])
    const user = userEvent.setup()
    renderPicker(<RecipePicker />)

    await waitFor(() => expect(mockedList).toHaveBeenCalledWith({ search: '', mealType: '' }))
    mockedList.mockClear()

    await user.type(screen.getByPlaceholderText('Search by title…'), 'pancakes')
    await user.selectOptions(screen.getByRole('combobox'), 'breakfast')

    await waitFor(
      () => expect(mockedList).toHaveBeenCalledWith({ search: 'pancakes', mealType: 'breakfast' }),
      { timeout: 1000 },
    )
  })

  it('"+ New recipe" opens a modal with the recipe form, without leaving the planner', async () => {
    mockedList.mockResolvedValue([])
    const user = userEvent.setup()
    renderPicker(<RecipePicker />)

    await user.click(screen.getByText('+ New recipe'))

    expect(screen.getByRole('dialog', { name: 'New recipe' })).toBeInTheDocument()
    expect(screen.getByLabelText('Title')).toBeInTheDocument()
  })

  it('creating a recipe from the modal selects it and closes the modal (FR13-adjacent: ready to place immediately)', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r1', title: 'Oatmeal' })])
    mockedCreate.mockResolvedValue(recipe({ id: 'new-id', title: 'Pancakes' }))
    const onSelect = vi.fn()
    const user = userEvent.setup()
    renderPicker(<RecipePicker onSelect={onSelect} />)

    await screen.findByText('Oatmeal')
    await user.click(screen.getByText('+ New recipe'))

    await user.type(screen.getByLabelText('Title'), 'Pancakes')
    await user.type(screen.getByPlaceholderText('Ingredient name'), 'flour')
    await user.type(screen.getByPlaceholderText('Qty'), '2')
    await user.selectOptions(await screen.findByLabelText('Unit'), 'cup')
    await user.type(screen.getByLabelText('Step 1'), 'Mix and fry.')
    await user.click(screen.getByRole('button', { name: /create recipe/i }))

    await waitFor(() => expect(mockedCreate).toHaveBeenCalled())
    expect(onSelect).toHaveBeenCalledWith({ id: 'new-id', title: 'Pancakes' })
    expect(screen.queryByRole('dialog', { name: 'New recipe' })).not.toBeInTheDocument()
  })

  it('closing the modal without saving does not select anything', async () => {
    mockedList.mockResolvedValue([])
    const onSelect = vi.fn()
    const user = userEvent.setup()
    renderPicker(<RecipePicker onSelect={onSelect} />)

    await user.click(screen.getByText('+ New recipe'))
    await user.click(screen.getByRole('button', { name: /close/i }))

    expect(screen.queryByRole('dialog', { name: 'New recipe' })).not.toBeInTheDocument()
    expect(onSelect).not.toHaveBeenCalled()
    expect(mockedCreate).not.toHaveBeenCalled()
  })
})
