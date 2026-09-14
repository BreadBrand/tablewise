import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { RecipeBrowserList, type RecipeBrowserListProps } from './RecipeBrowserList'
import type { Recipe } from '../lib/api'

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

function renderList(overrides: Partial<RecipeBrowserListProps> = {}) {
  const props: RecipeBrowserListProps = {
    recipes: [recipe()],
    isLoading: false,
    error: null,
    search: '',
    onSearchChange: vi.fn(),
    mealType: '',
    onMealTypeChange: vi.fn(),
    activeId: null,
    ...overrides,
  }
  render(
    <MemoryRouter>
      <RecipeBrowserList {...props} />
    </MemoryRouter>,
  )
  return props
}

describe('RecipeBrowserList', () => {
  it('renders a row per recipe with title and meta', () => {
    renderList({ recipes: [recipe({ title: 'Pancakes', servings: 4, mealTypes: ['breakfast', 'snack'] })] })

    expect(screen.getByText('Pancakes')).toBeInTheDocument()
    expect(screen.getByText('Serves 4 · breakfast, snack')).toBeInTheDocument()
  })

  it('shows a starter badge for starter recipes', () => {
    renderList({ recipes: [recipe({ sourceType: 'starter' })] })

    expect(screen.getByText('starter')).toBeInTheDocument()
  })

  it('links each row to /recipes/:id', () => {
    renderList({ recipes: [recipe({ id: 'r42', title: 'Pancakes' })] })

    expect(screen.getByRole('link', { name: /Pancakes/ })).toHaveAttribute('href', '/recipes/r42')
  })

  it('marks the active row with aria-current', () => {
    renderList({
      recipes: [recipe({ id: 'r1', title: 'Oatmeal' }), recipe({ id: 'r2', title: 'Pancakes' })],
      activeId: 'r2',
    })

    expect(screen.getByRole('link', { name: /Oatmeal/ })).not.toHaveAttribute('aria-current')
    expect(screen.getByRole('link', { name: /Pancakes/ })).toHaveAttribute('aria-current', 'page')
  })

  it('calls onSelect when a row is clicked', async () => {
    const user = userEvent.setup()
    const onSelect = vi.fn()
    renderList({ onSelect })

    await user.click(screen.getByRole('link', { name: /Oatmeal/ }))

    expect(onSelect).toHaveBeenCalled()
  })

  it('calls onSearchChange as the user types', async () => {
    const user = userEvent.setup()
    const onSearchChange = vi.fn()
    renderList({ onSearchChange })

    await user.type(screen.getByPlaceholderText('Search by title…'), 'p')

    expect(onSearchChange).toHaveBeenCalledWith('p')
  })

  it('calls onMealTypeChange when a filter is selected', async () => {
    const user = userEvent.setup()
    const onMealTypeChange = vi.fn()
    renderList({ onMealTypeChange })

    await user.selectOptions(screen.getByRole('combobox'), 'breakfast')

    expect(onMealTypeChange).toHaveBeenCalledWith('breakfast')
  })

  it('shows a loading message', () => {
    renderList({ recipes: [], isLoading: true })

    expect(screen.getByText('Loading…')).toBeInTheDocument()
  })

  it('shows an error message', () => {
    renderList({ recipes: [], error: 'Could not load recipes.' })

    expect(screen.getByText('Could not load recipes.')).toBeInTheDocument()
  })

  it('shows an empty message when there are no recipes and it is not loading', () => {
    renderList({ recipes: [], isLoading: false })

    expect(screen.getByText('No recipes found.')).toBeInTheDocument()
  })
})
