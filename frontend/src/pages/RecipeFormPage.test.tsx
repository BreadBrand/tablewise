import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { RecipeFormPage } from './RecipeFormPage'
import { TestQueryProvider } from '../test/TestQueryProvider'
import * as api from '../lib/api'
import type { Recipe, Unit } from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return {
    ...actual,
    createRecipe: vi.fn(),
    updateRecipe: vi.fn(),
    getRecipe: vi.fn(),
    searchIngredients: vi.fn(),
    importRecipeFromURL: vi.fn(),
    listUnits: vi.fn(),
  }
})

const mockedCreate = vi.mocked(api.createRecipe)
const mockedUpdate = vi.mocked(api.updateRecipe)
const mockedGet = vi.mocked(api.getRecipe)
const mockedSearch = vi.mocked(api.searchIngredients)
const mockedImport = vi.mocked(api.importRecipeFromURL)
const mockedListUnits = vi.mocked(api.listUnits)

const UNITS: Unit[] = [
  { id: 'u1', name: 'cup', abbreviation: 'c', unitType: 'volume' },
  { id: 'u2', name: 'each', abbreviation: 'ea', unitType: 'count' },
]

function existingRecipe(): Recipe {
  return {
    id: 'r1',
    title: 'Oatmeal',
    instructions: ['Cook it.'],
    instructionsNotNeeded: false,
    servings: 2,
    sourceType: 'manual',
    sourceUrl: null,
    attributionName: 'Grandma',
    attributionUrl: null,
    mealTypes: ['breakfast'],
    ingredients: [{ ingredientName: 'oats', quantity: 1, unit: 'cup' }],
  }
}

function renderCreate() {
  return render(
    <TestQueryProvider>
      <MemoryRouter initialEntries={['/recipes/new']}>
        <Routes>
          <Route path="/recipes/new" element={<RecipeFormPage />} />
          <Route path="/recipes/:id" element={<p>detail page</p>} />
        </Routes>
      </MemoryRouter>
    </TestQueryProvider>,
  )
}

function renderEdit(id: string) {
  return render(
    <TestQueryProvider>
      <MemoryRouter initialEntries={[`/recipes/${id}/edit`]}>
        <Routes>
          <Route path="/recipes/:id/edit" element={<RecipeFormPage />} />
          <Route path="/recipes/:id" element={<p>detail page</p>} />
        </Routes>
      </MemoryRouter>
    </TestQueryProvider>,
  )
}

describe('RecipeFormPage', () => {
  beforeEach(() => {
    mockedCreate.mockReset()
    mockedUpdate.mockReset()
    mockedGet.mockReset()
    mockedSearch.mockReset().mockResolvedValue([])
    mockedImport.mockReset()
    mockedListUnits.mockReset().mockResolvedValue(UNITS)
  })

  it('submits a new recipe with the entered fields and navigates to its detail page', async () => {
    mockedCreate.mockResolvedValue({ ...existingRecipe(), id: 'new-id', title: 'Pancakes' })
    const user = userEvent.setup()
    renderCreate()

    await user.type(screen.getByLabelText('Title'), 'Pancakes')
    await user.clear(screen.getByLabelText('Servings'))
    await user.type(screen.getByLabelText('Servings'), '4')
    await user.click(screen.getByLabelText('breakfast'))
    await user.type(screen.getByPlaceholderText('Ingredient name'), 'flour')
    await user.type(screen.getByPlaceholderText('Qty'), '2')
    await user.selectOptions(await screen.findByLabelText('Unit'), 'cup')
    await user.type(screen.getByLabelText('Step 1'), 'Mix and fry.')

    await user.click(screen.getByRole('button', { name: /create recipe/i }))

    await waitFor(() => expect(mockedCreate).toHaveBeenCalled())
    expect(mockedCreate).toHaveBeenCalledWith(
      expect.objectContaining({
        title: 'Pancakes',
        servings: 4,
        mealTypes: ['breakfast'],
        instructions: ['Mix and fry.'],
        ingredients: [expect.objectContaining({ ingredientName: 'flour', quantity: 2, unit: 'cup' })],
        attributionName: null,
        attributionUrl: null,
      }),
    )
    expect(await screen.findByText('detail page')).toBeInTheDocument()
  })

  it('preloads existing fields in edit mode and submits an update', async () => {
    mockedGet.mockResolvedValue(existingRecipe())
    mockedUpdate.mockResolvedValue(existingRecipe())
    const user = userEvent.setup()
    renderEdit('r1')

    expect(await screen.findByDisplayValue('Oatmeal')).toBeInTheDocument()
    expect(screen.getByDisplayValue('Cook it.')).toBeInTheDocument()
    expect(screen.getByLabelText('breakfast')).toBeChecked()
    expect(screen.getByDisplayValue('Grandma')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: /save changes/i }))

    await waitFor(() => expect(mockedUpdate).toHaveBeenCalledWith('r1', expect.objectContaining({ title: 'Oatmeal' })))
  })

  it('keeps a saved line\'s ingredient link when it is saved untouched, and drops it for a line whose text was edited', async () => {
    mockedGet.mockResolvedValue({
      ...existingRecipe(),
      ingredients: [
        { ingredientId: 'i-oats', ingredientName: 'oats', quantity: 1, unit: 'cup' },
        { ingredientId: 'i-sugar', ingredientName: 'brown sugar', quantity: 2, unit: 'cup' },
      ],
    })
    mockedUpdate.mockResolvedValue(existingRecipe())
    mockedSearch.mockResolvedValue([])
    const user = userEvent.setup()
    renderEdit('r1')

    await screen.findByDisplayValue('Oatmeal')
    // Loaded lines are not "just confirmed", so no per-line note.
    expect(screen.queryByText(/Using existing ingredient/)).not.toBeInTheDocument()

    await user.type(screen.getByDisplayValue('brown sugar'), ', packed')
    await user.click(screen.getByRole('button', { name: /save changes/i }))

    await waitFor(() => expect(mockedUpdate).toHaveBeenCalled())
    const sent = mockedUpdate.mock.calls[0][1].ingredients
    expect(sent[0]).toMatchObject({ ingredientId: 'i-oats', ingredientName: 'oats' })
    expect(sent[1]).toMatchObject({ ingredientName: 'brown sugar, packed' })
    expect(sent[1].ingredientId).toBeUndefined()
  })

  it('shows the server validation error and does not navigate away', async () => {
    mockedCreate.mockRejectedValue(new api.ApiError(400, 'validation_error', 'unknown unit "handful"'))
    const user = userEvent.setup()
    renderCreate()

    // A form that's valid client-side (all required fields filled) but the
    // server still rejects it -- to exercise the server-error display path
    // independent of browser-level validation.
    await user.type(screen.getByLabelText('Title'), 'Some Recipe')
    await user.type(screen.getByLabelText('Step 1'), 'N/A')
    await user.click(screen.getByLabelText('snack'))
    await user.type(screen.getByPlaceholderText('Ingredient name'), 'salt')
    await user.type(screen.getByPlaceholderText('Qty'), '1')
    await user.selectOptions(await screen.findByLabelText('Unit'), 'cup')
    await user.click(screen.getByRole('button', { name: /create recipe/i }))

    expect(await screen.findByText('unknown unit "handful"')).toBeInTheDocument()
    expect(screen.queryByText('detail page')).not.toBeInTheDocument()
  })

  it('imports a recipe from a URL and navigates to its detail page', async () => {
    mockedImport.mockResolvedValue({ ...existingRecipe(), id: 'imported-id', title: 'Imported Waffles', sourceType: 'imported' })
    const user = userEvent.setup()
    renderCreate()

    await user.click(screen.getByRole('button', { name: /import from url/i }))
    await user.type(screen.getByLabelText(/recipe url/i), 'https://example.com/waffles')
    await user.click(screen.getByRole('button', { name: /^import$/i }))

    await waitFor(() => expect(mockedImport).toHaveBeenCalledWith('https://example.com/waffles'))
    expect(await screen.findByText('detail page')).toBeInTheDocument()
  })

  it('shows the import failure message and stays on the form', async () => {
    mockedImport.mockRejectedValue(new api.ApiError(422, 'no_recipe_found', "That page doesn't publish its recipe in a format we can read automatically. You'll need to enter it manually."))
    const user = userEvent.setup()
    renderCreate()

    await user.click(screen.getByRole('button', { name: /import from url/i }))
    await user.type(screen.getByLabelText(/recipe url/i), 'https://example.com/no-recipe')
    await user.click(screen.getByRole('button', { name: /^import$/i }))

    expect(await screen.findByText(/enter it manually/i)).toBeInTheDocument()
    expect(screen.queryByText('detail page')).not.toBeInTheDocument()
  })

  it('checking "no instructions needed" hides the step inputs and submits without instructions', async () => {
    mockedCreate.mockResolvedValue({ ...existingRecipe(), id: 'new-id', title: 'Dino Nuggets', instructionsNotNeeded: true, instructions: [] })
    const user = userEvent.setup()
    renderCreate()

    await user.type(screen.getByLabelText('Title'), 'Dino Nuggets')
    await user.click(screen.getByLabelText('snack'))
    await user.type(screen.getByPlaceholderText('Ingredient name'), 'dino nuggets')
    await user.type(screen.getByPlaceholderText('Qty'), '1')
    await user.selectOptions(await screen.findByLabelText('Unit'), 'each')

    await user.click(screen.getByLabelText(/no instructions needed/i))
    expect(screen.queryByLabelText('Step 1')).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: /create recipe/i }))

    await waitFor(() => expect(mockedCreate).toHaveBeenCalled())
    expect(mockedCreate).toHaveBeenCalledWith(
      expect.objectContaining({
        title: 'Dino Nuggets',
        instructions: [],
        instructionsNotNeeded: true,
      }),
    )
  })

  it('does not show the import toggle in edit mode', async () => {
    mockedGet.mockResolvedValue(existingRecipe())
    renderEdit('r1')

    expect(await screen.findByDisplayValue('Oatmeal')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /import from url/i })).not.toBeInTheDocument()
  })

  // A background refetch (e.g. the tab regaining focus, which React Query
  // refetches on by default) must never stomp what the user is mid-typing --
  // only the first successful load should populate the form. React Query's
  // structural sharing already keeps the same object reference across a
  // refetch that returns identical data, so this only shows up when the
  // remote data has genuinely changed in the meantime (e.g. a household
  // member edited the recipe elsewhere while this form was open) -- exactly
  // the case a hand-maintained "sync from the query" effect gets wrong.
  it('keeps unsaved edits when the recipe query refetches with changed remote data', async () => {
    mockedGet
      .mockResolvedValueOnce(existingRecipe())
      .mockResolvedValueOnce({ ...existingRecipe(), title: 'Oatmeal (edited on another device)' })
    const user = userEvent.setup()
    renderEdit('r1')

    expect(await screen.findByDisplayValue('Oatmeal')).toBeInTheDocument()
    await user.clear(screen.getByLabelText('Title'))
    await user.type(screen.getByLabelText('Title'), 'Oatmeal, my way')

    // React Query's focusManager checks document.visibilityState, so flip
    // it like a real backgrounded tab regaining focus.
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'visible' })
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange', { bubbles: true }))
      window.dispatchEvent(new Event('focus'))
    })

    await waitFor(() => expect(mockedGet).toHaveBeenCalledTimes(2))
    expect(screen.getByDisplayValue('Oatmeal, my way')).toBeInTheDocument()
  })
})
