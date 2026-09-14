import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { RecipesLayout } from './pages/RecipesLayout'
import { RecipesEmptyState } from './pages/RecipesEmptyState'
import { RecipeDetailPane } from './pages/RecipeDetailPane'
import { RecipeFormPage } from './pages/RecipeFormPage'
import { TestQueryProvider } from './test/TestQueryProvider'
import * as api from './lib/api'

// Proves the *route shape* declared in App.tsx is unambiguous: `/recipes/new`
// and `/recipes/:id/edit` are siblings of the `/recipes` layout route (not
// children of it), so they never get treated as a `:id` match inside
// RecipesLayout/RecipeDetailPane. This mirrors App.tsx's real
// AuthProvider > ... > ProtectedRoute > (these routes) nesting verbatim,
// minus the auth/layout chrome, which would otherwise require mocking a
// live api.refresh() call just to render anything.
vi.mock('./lib/api', async () => {
  const actual = await vi.importActual<typeof api>('./lib/api')
  return { ...actual, listRecipes: vi.fn(), getRecipe: vi.fn() }
})

const mockedList = vi.mocked(api.listRecipes)
const mockedGet = vi.mocked(api.getRecipe)

function renderAt(path: string) {
  return render(
    <TestQueryProvider>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/recipes" element={<RecipesLayout />}>
            <Route index element={<RecipesEmptyState />} />
            <Route path=":id" element={<RecipeDetailPane />} />
          </Route>
          <Route path="/recipes/new" element={<RecipeFormPage />} />
          <Route path="/recipes/:id/edit" element={<RecipeFormPage />} />
        </Routes>
      </MemoryRouter>
    </TestQueryProvider>,
  )
}

describe('App route tree: /recipes*', () => {
  it('renders RecipesLayout with the empty state at /recipes', async () => {
    mockedList.mockResolvedValue([])
    renderAt('/recipes')

    expect(await screen.findByRole('heading', { name: 'Recipes', level: 1 })).toBeInTheDocument()
    expect(screen.getByText('Select a recipe to view details.')).toBeInTheDocument()
  })

  it('renders the create form (not the detail pane) at /recipes/new', async () => {
    renderAt('/recipes/new')

    expect(await screen.findByRole('heading', { name: 'New recipe' })).toBeInTheDocument()
    expect(mockedGet).not.toHaveBeenCalled()
  })

  it('renders the edit form (not the detail pane) at /recipes/:id/edit', async () => {
    mockedGet.mockResolvedValue({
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
    })
    renderAt('/recipes/r1/edit')

    expect(await screen.findByRole('heading', { name: 'Edit recipe' })).toBeInTheDocument()
    expect(mockedGet).toHaveBeenCalledWith('r1')
  })
})
