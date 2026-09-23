import { useState } from 'react'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { IngredientRow } from './IngredientRow'
import { TestQueryProvider } from '../test/TestQueryProvider'
import * as api from '../lib/api'
import type { Ingredient } from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return { ...actual, searchIngredients: vi.fn() }
})

const mockedSearch = vi.mocked(api.searchIngredients)

// IngredientRow is a controlled component -- a stateful harness lets typed
// input actually "stick" the way it does under the real RecipeFormPage
// parent, instead of the input silently reverting every keystroke.
const UNITS: api.Unit[] = [
  { id: 'u1', name: 'cup', abbreviation: 'c', unitType: 'volume' },
  { id: 'u2', name: 'gram', abbreviation: 'g', unitType: 'weight' },
]

function Harness({ onRemove = vi.fn() }: { onRemove?: () => void }) {
  const [value, setValue] = useState<Ingredient>({ ingredientName: '', quantity: 1, unit: 'cup' })
  return (
    <TestQueryProvider>
      <IngredientRow value={value} onChange={setValue} onRemove={onRemove} units={UNITS} />
    </TestQueryProvider>
  )
}

function renderRow(value: Ingredient, onChange = vi.fn(), onRemove = vi.fn()) {
  return render(
    <TestQueryProvider>
      <IngredientRow value={value} onChange={onChange} onRemove={onRemove} units={UNITS} />
    </TestQueryProvider>,
  )
}

describe('IngredientRow (FR7a)', () => {
  beforeEach(() => {
    mockedSearch.mockReset()
    mockedSearch.mockResolvedValue([])
  })

  it('debounces the search and shows suggestions once resolved', async () => {
    mockedSearch.mockResolvedValue([{ id: 'i1', name: 'all-purpose flour' }])
    const user = userEvent.setup()
    render(<Harness />)

    await user.type(screen.getByPlaceholderText('Ingredient name'), 'flour')

    await waitFor(() => expect(mockedSearch).toHaveBeenCalledWith('flour'), { timeout: 1000 })
    await waitFor(() => expect(screen.getByText('all-purpose flour')).toBeInTheDocument())
  })

  it('does not show stale suggestions when an earlier, slower search resolves after a newer one', async () => {
    let resolveSalt: (v: api.IngredientMatch[]) => void = () => {}
    let resolveFlour: (v: api.IngredientMatch[]) => void = () => {}
    mockedSearch.mockImplementation((name: string) => {
      if (name === 'salt') return new Promise((resolve) => (resolveSalt = resolve))
      if (name === 'flour') return new Promise((resolve) => (resolveFlour = resolve))
      return Promise.resolve([])
    })
    const user = userEvent.setup()
    render(<Harness />)
    const input = screen.getByPlaceholderText('Ingredient name')

    await user.type(input, 'salt')
    await waitFor(() => expect(mockedSearch).toHaveBeenCalledWith('salt'), { timeout: 1000 })

    await user.clear(input)
    await user.type(input, 'flour')
    await waitFor(() => expect(mockedSearch).toHaveBeenCalledWith('flour'), { timeout: 1000 })

    // The newer search (flour) resolves first...
    resolveFlour([{ id: 'i2', name: 'bread flour' }])
    await waitFor(() => expect(screen.getByText('bread flour')).toBeInTheDocument())

    // ...then the stale, slower response for the abandoned search arrives
    // late and must not override what's already showing.
    resolveSalt([{ id: 'i1', name: 'kosher salt' }])
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(screen.queryByText('kosher salt')).not.toBeInTheDocument()
    expect(screen.getByText('bread flour')).toBeInTheDocument()
  })

  it('confirming a suggestion sets ingredientId and clears the suggestion list', async () => {
    mockedSearch.mockResolvedValue([{ id: 'i1', name: 'all-purpose flour' }])
    const user = userEvent.setup()
    render(<Harness />)

    await user.type(screen.getByPlaceholderText('Ingredient name'), 'flour')
    await waitFor(() => expect(screen.getByText('all-purpose flour')).toBeInTheDocument(), {
      timeout: 1000,
    })

    await user.click(screen.getByText('Yes, use this'))

    expect(screen.getByDisplayValue('all-purpose flour')).toBeInTheDocument()
    expect(screen.getByText(/Using existing ingredient/)).toBeInTheDocument()
    expect(screen.queryByText('Yes, use this')).not.toBeInTheDocument()
  })

  it('declining dismisses suggestions and keeps the typed name as-is', async () => {
    mockedSearch.mockResolvedValue([{ id: 'i1', name: 'all-purpose flour' }])
    const user = userEvent.setup()
    render(<Harness />)

    const input = screen.getByPlaceholderText('Ingredient name')
    await user.type(input, 'flour')
    await waitFor(() => expect(screen.getByText('all-purpose flour')).toBeInTheDocument(), {
      timeout: 1000,
    })

    await user.click(screen.getByText('No, this is a new ingredient'))

    expect(screen.queryByText('all-purpose flour')).not.toBeInTheDocument()
    expect(input).toHaveValue('flour')
    expect(screen.queryByText(/Using existing ingredient/)).not.toBeInTheDocument()
  })

  it('editing the name after confirming a suggestion un-confirms it (clears ingredientId)', async () => {
    mockedSearch.mockResolvedValue([{ id: 'i1', name: 'all-purpose flour' }])
    const user = userEvent.setup()
    render(<Harness />)

    const input = screen.getByPlaceholderText('Ingredient name')
    await user.type(input, 'flour')
    await waitFor(() => expect(screen.getByText('all-purpose flour')).toBeInTheDocument(), {
      timeout: 1000,
    })
    await user.click(screen.getByText('Yes, use this'))
    expect(screen.getByText(/Using existing ingredient/)).toBeInTheDocument()

    await user.type(input, ', sifted')

    expect(screen.queryByText(/Using existing ingredient/)).not.toBeInTheDocument()
  })

  it('does not search while an ingredient is already confirmed', async () => {
    mockedSearch.mockResolvedValue([{ id: 'i1', name: 'all-purpose flour' }])
    const user = userEvent.setup()
    render(<Harness />)

    await user.type(screen.getByPlaceholderText('Ingredient name'), 'flour')
    await waitFor(() => expect(screen.getByText('all-purpose flour')).toBeInTheDocument(), {
      timeout: 1000,
    })
    await user.click(screen.getByText('Yes, use this'))

    mockedSearch.mockClear()
    await new Promise((resolve) => setTimeout(resolve, 500))

    expect(mockedSearch).not.toHaveBeenCalled()
  })

  it('calls onRemove when the remove button is clicked', async () => {
    const onRemove = vi.fn()
    const user = userEvent.setup()
    render(<Harness onRemove={onRemove} />)

    await user.click(screen.getByLabelText('Remove ingredient'))

    expect(onRemove).toHaveBeenCalledOnce()
  })
  describe('a row loaded with a saved ingredientId (the edit form)', () => {
    const saved: Ingredient = { ingredientId: 'i-garlic', ingredientName: 'garlic cloves, minced', quantity: 2, unit: 'cup' }

    it('does not announce a link or search for matches, since nothing was just confirmed', async () => {
      renderRow(saved)

      await new Promise((resolve) => setTimeout(resolve, 400)) // longer than the search debounce

      expect(screen.queryByText(/Using existing ingredient/)).not.toBeInTheDocument()
      expect(mockedSearch).not.toHaveBeenCalled()
    })

    it('drops the link as soon as its text is edited', async () => {
      const onChange = vi.fn()
      const user = userEvent.setup()
      renderRow(saved, onChange)

      await user.type(screen.getByPlaceholderText('Ingredient name'), '!')

      expect(onChange).toHaveBeenLastCalledWith(
        expect.objectContaining({ ingredientName: 'garlic cloves, minced!', ingredientId: undefined }),
      )
    })
  })
})
