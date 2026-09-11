import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { RecipeDetailPage } from './RecipeDetailPage'
import { TestQueryProvider } from '../test/TestQueryProvider'
import * as api from '../lib/api'
import type { Recipe } from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return { ...actual, getRecipe: vi.fn() }
})

const mockedGet = vi.mocked(api.getRecipe)

function recipe(overrides: Partial<Recipe> = {}): Recipe {
  return {
    id: 'r1',
    title: 'Chicken Francese',
    instructions: ['Dredge and fry.'],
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
          <Route path="/recipes/:id" element={<RecipeDetailPage />} />
        </Routes>
      </MemoryRouter>
    </TestQueryProvider>,
  )
}

describe('RecipeDetailPage', () => {
  beforeEach(() => {
    mockedGet.mockReset()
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

  it('shows attribution as plain text when there is no URL (e.g. a cookbook)', async () => {
    mockedGet.mockResolvedValue(recipe({ attributionName: "The Bashein's Cookbook", attributionUrl: null }))
    renderAt('r1')

    expect(await screen.findByText(/The Bashein's Cookbook/)).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /Bashein/ })).not.toBeInTheDocument()
  })

  it('hides the Edit link for starter recipes', async () => {
    mockedGet.mockResolvedValue(recipe({ sourceType: 'starter' }))
    renderAt('r1')

    await screen.findByRole('heading', { name: 'Chicken Francese' })
    expect(screen.queryByText('Edit')).not.toBeInTheDocument()
  })

  it('shows an Edit link for a manually-created recipe', async () => {
    mockedGet.mockResolvedValue(recipe({ sourceType: 'manual' }))
    renderAt('r1')

    expect(await screen.findByText('Edit')).toBeInTheDocument()
  })

  it('shows an error when the recipe cannot be loaded', async () => {
    mockedGet.mockRejectedValue(new Error('not found'))
    renderAt('does-not-exist')

    expect(await screen.findByText('Recipe not found.')).toBeInTheDocument()
  })
})
