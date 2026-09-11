# Recipe Master-Detail Layout Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the current click-through `/recipes` (list) → `/recipes/:id` (detail, with a "back" link) flow with a master-detail layout: a persistent search/filter/card-list sidebar on desktop and a toggleable drawer on mobile, where selecting a recipe updates the detail pane in place with no navigation round-trip.

**Architecture:** `/recipes` becomes a React Router nested layout route (`RecipesLayout`, owning the list query and search/filter state) with two children: `index` (`RecipesEmptyState`) and `:id` (`RecipeDetailPane`, adapted from today's `RecipeDetailPage` with Edit/Delete moved into it). A new presentational `RecipeBrowserList` component (search input, filter, card rows) is shared by the desktop sidebar and the mobile drawer (built on the existing `BottomSheet` component). Selection is real `<Link>` navigation, so the URL, browser back/forward, and refresh all keep working; the sidebar/drawer list itself never unmounts on selection change.

**Tech Stack:** React 19, React Router 7 (nested routes, `useMatch`), TanStack React Query 5 (existing `['recipes', {search, mealType}]` and `['recipe', id]` query keys, reused unchanged), Vitest + Testing Library.

**Spec:** `docs/superpowers/specs/2026-09-11-recipe-master-detail-design.md`

## Global Constraints

- No backend or API changes — this is a frontend routing/layout restructure only.
- `/recipes/new` and `/recipes/:id/edit` stay separate full-page routes, unchanged.
- Reuse the existing `useMediaQuery('(max-width: 768px)')` hook and breakpoint (see `PlannerPage.tsx`) for the desktop/mobile split — do not introduce a new breakpoint or hook.
- Reuse the existing `BottomSheet` component (`frontend/src/components/BottomSheet.tsx`) for the mobile drawer — do not build a new overlay/drawer primitive.
- No new query keys — `RecipesLayout` keeps `['recipes', {search, mealType}]`; `RecipeDetailPane` keeps `['recipe', id]`.
- Delete's optimistic cache update stays exactly as it works today: `queryClient.setQueriesData<api.Recipe[]>({ queryKey: ['recipes'] }, (old) => old?.filter((r) => r.id !== id))` — no `invalidateQueries` call (a prior session found invalidating causes stale-mock-driven test flakiness and is redundant with the optimistic update).

---

## Task 1: `RecipeBrowserList` — presentational search/filter/card-list component

**Files:**
- Create: `frontend/src/components/RecipeBrowserList.tsx`
- Create: `frontend/src/components/RecipeBrowserList.module.css`
- Test: `frontend/src/components/RecipeBrowserList.test.tsx`

**Interfaces:**
- Consumes: `api.Recipe` type from `frontend/src/lib/api.ts` (existing: `{ id, title, servings, mealTypes, sourceType, ... }`).
- Produces: `RecipeBrowserListProps` (exported) and `RecipeBrowserList` component, consumed by `RecipesLayout` in Task 4:
  ```ts
  export interface RecipeBrowserListProps {
    recipes: api.Recipe[]
    isLoading: boolean
    error: string | null
    search: string
    onSearchChange: (value: string) => void
    mealType: string
    onMealTypeChange: (value: string) => void
    activeId: string | null
    onSelect?: () => void
  }
  ```

- [ ] **Step 1: Write the failing test**

Create `frontend/src/components/RecipeBrowserList.test.tsx`:

```tsx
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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npx vitest run src/components/RecipeBrowserList.test.tsx`
Expected: FAIL — `Cannot find module './RecipeBrowserList'` (file doesn't exist yet).

- [ ] **Step 3: Write minimal implementation**

Create `frontend/src/components/RecipeBrowserList.tsx`:

```tsx
import { Link } from 'react-router-dom'
import * as api from '../lib/api'
import styles from './RecipeBrowserList.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

export interface RecipeBrowserListProps {
  recipes: api.Recipe[]
  isLoading: boolean
  error: string | null
  search: string
  onSearchChange: (value: string) => void
  mealType: string
  onMealTypeChange: (value: string) => void
  activeId: string | null
  onSelect?: () => void
}

// Presentational search + filter + card-list. Shared by RecipesLayout's
// desktop sidebar and mobile drawer (see Task 4) -- it owns no fetching or
// filter state itself so both shells can wrap it identically.
export function RecipeBrowserList({
  recipes,
  isLoading,
  error,
  search,
  onSearchChange,
  mealType,
  onMealTypeChange,
  activeId,
  onSelect,
}: RecipeBrowserListProps) {
  return (
    <div className={styles.root}>
      <div className={styles.filters}>
        <input
          type="search"
          placeholder="Search by title…"
          value={search}
          onChange={(e) => onSearchChange(e.target.value)}
        />
        <select value={mealType} onChange={(e) => onMealTypeChange(e.target.value)}>
          <option value="">All meal types</option>
          {MEAL_TYPES.map((mt) => (
            <option key={mt} value={mt}>
              {mt}
            </option>
          ))}
        </select>
      </div>

      {error && <p className="error-text">{error}</p>}
      {isLoading && <p>Loading…</p>}
      {!isLoading && recipes.length === 0 && <p>No recipes found.</p>}

      <ul className={styles.list}>
        {recipes.map((recipe) => (
          <li key={recipe.id}>
            <Link
              to={`/recipes/${recipe.id}`}
              onClick={onSelect}
              aria-current={recipe.id === activeId ? 'page' : undefined}
              className={`${styles.row} ${recipe.id === activeId ? styles.rowActive : ''}`}
            >
              <span className={styles.rowTitle}>
                {recipe.title}
                {recipe.sourceType === 'starter' && <span className={styles.badge}>starter</span>}
              </span>
              <span className={styles.rowMeta}>
                Serves {recipe.servings} · {recipe.mealTypes.join(', ')}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </div>
  )
}
```

Create `frontend/src/components/RecipeBrowserList.module.css`:

```css
.root {
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.filters {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-bottom: var(--space-3);
}

.filters input {
  flex: 1 1 140px;
  min-width: 0;
}

.filters select {
  flex: 0 1 130px;
}

.list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  overflow-y: auto;
  padding: 0;
  margin: 0;
  list-style: none;
}

.row {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  background: var(--color-oat-light);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: var(--space-2) var(--space-3);
  color: var(--text);
  text-decoration: none;
}

.row:hover {
  border-color: var(--accent);
}

.rowActive {
  background: var(--color-oat);
  border-color: var(--accent);
  box-shadow: inset 0 0 0 2px var(--accent);
}

.rowTitle {
  font-weight: 700;
}

.badge {
  display: inline-block;
  background: var(--color-olive);
  color: var(--color-walnut);
  border-radius: 999px;
  padding: 0.1rem 0.6rem;
  font-size: 0.7rem;
  font-weight: 700;
  margin-left: var(--space-2);
}

.rowMeta {
  color: var(--text-muted);
  font-size: 0.85rem;
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npx vitest run src/components/RecipeBrowserList.test.tsx`
Expected: PASS (10 tests)

- [ ] **Step 5: Typecheck**

Run: `cd frontend && npx tsc --noEmit`
Expected: no errors

- [ ] **Step 6: Commit**

```bash
git add frontend/src/components/RecipeBrowserList.tsx frontend/src/components/RecipeBrowserList.module.css frontend/src/components/RecipeBrowserList.test.tsx
git commit -m "Add RecipeBrowserList presentational search/filter/card-list component"
```

---

## Task 2: `RecipesEmptyState` — index-route placeholder

**Files:**
- Create: `frontend/src/pages/RecipesEmptyState.tsx`
- Create: `frontend/src/pages/RecipesEmptyState.module.css`
- Test: `frontend/src/pages/RecipesEmptyState.test.tsx`

**Interfaces:**
- Consumes: `useMediaQuery` from `frontend/src/lib/useMediaQuery.ts` (existing, signature `useMediaQuery(query: string): boolean`).
- Produces: `RecipesEmptyState` component (no props), rendered at the `/recipes` index route in Task 5.

- [ ] **Step 1: Write the failing test**

Create `frontend/src/pages/RecipesEmptyState.test.tsx`:

```tsx
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { RecipesEmptyState } from './RecipesEmptyState'
import { useMediaQuery } from '../lib/useMediaQuery'

vi.mock('../lib/useMediaQuery', () => ({ useMediaQuery: vi.fn().mockReturnValue(false) }))

const mockedUseMediaQuery = vi.mocked(useMediaQuery)

describe('RecipesEmptyState', () => {
  it('prompts to select a recipe on desktop', () => {
    mockedUseMediaQuery.mockReturnValue(false)
    render(<RecipesEmptyState />)

    expect(screen.getByText('Select a recipe to view details.')).toBeInTheDocument()
  })

  it('prompts to open the browse drawer on mobile', () => {
    mockedUseMediaQuery.mockReturnValue(true)
    render(<RecipesEmptyState />)

    expect(screen.getByText('Tap the recipes icon to browse and select a recipe.')).toBeInTheDocument()
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npx vitest run src/pages/RecipesEmptyState.test.tsx`
Expected: FAIL — `Cannot find module './RecipesEmptyState'`

- [ ] **Step 3: Write minimal implementation**

Create `frontend/src/pages/RecipesEmptyState.tsx`:

```tsx
import { useMediaQuery } from '../lib/useMediaQuery'
import styles from './RecipesEmptyState.module.css'

// Rendered at the /recipes index route (no :id selected yet). Copy differs
// by breakpoint since mobile's list is hidden behind a drawer toggle (see
// RecipesLayout) rather than always visible.
export function RecipesEmptyState() {
  const isMobile = useMediaQuery('(max-width: 768px)')
  return (
    <p className={styles.empty}>
      {isMobile ? 'Tap the recipes icon to browse and select a recipe.' : 'Select a recipe to view details.'}
    </p>
  )
}
```

Create `frontend/src/pages/RecipesEmptyState.module.css`:

```css
.empty {
  color: var(--text-muted);
  text-align: center;
  padding: var(--space-8) var(--space-4);
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npx vitest run src/pages/RecipesEmptyState.test.tsx`
Expected: PASS (2 tests)

- [ ] **Step 5: Commit**

```bash
git add frontend/src/pages/RecipesEmptyState.tsx frontend/src/pages/RecipesEmptyState.module.css frontend/src/pages/RecipesEmptyState.test.tsx
git commit -m "Add RecipesEmptyState placeholder for the recipes index route"
```

---

## Task 3: `RecipeDetailPane` — detail view with Edit/Delete moved in

**Files:**
- Create: `frontend/src/pages/RecipeDetailPane.tsx`
- Create: `frontend/src/pages/RecipeDetailPane.module.css`
- Create: `frontend/src/pages/RecipeDetailPane.test.tsx`
- Delete (in Task 5, once `RecipeDetailPane` is wired into routing): `frontend/src/pages/RecipeDetailPage.tsx`, `frontend/src/pages/RecipeDetailPage.module.css`, `frontend/src/pages/RecipeDetailPage.test.tsx`

**Interfaces:**
- Consumes: `api.getRecipe(id: string): Promise<Recipe>`, `api.deleteRecipe(id: string): Promise<void>`, `api.ApiError` (all existing, `frontend/src/lib/api.ts`); `formatIngredientLine` from `frontend/src/lib/formatIngredient.ts` (existing).
- Produces: `RecipeDetailPane` component (no props, reads `useParams().id`), rendered at the `/recipes/:id` child route in Task 5. On successful delete, navigates to `/recipes` and removes the recipe from any cached `['recipes', ...]` query data.

- [ ] **Step 1: Write the failing test**

Create `frontend/src/pages/RecipeDetailPane.test.tsx`:

```tsx
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { RecipeDetailPane } from './RecipeDetailPane'
import { TestQueryProvider } from '../test/TestQueryProvider'
import * as api from '../lib/api'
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
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const user = userEvent.setup()
    renderAt('r1')

    await screen.findByText('Delete')
    await user.click(screen.getByText('Delete'))

    expect(mockedDelete).toHaveBeenCalledWith('r1')
    expect(await screen.findByText('recipes root')).toBeInTheDocument()
  })

  it('shows the server error and stays put when delete fails (e.g. still planned)', async () => {
    mockedGet.mockResolvedValue(recipe({ sourceType: 'manual' }))
    mockedDelete.mockRejectedValue(
      new api.ApiError(409, 'recipe_in_use', 'This recipe is used in a weekly plan. Remove it from your plan before deleting it.'),
    )
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const user = userEvent.setup()
    renderAt('r1')

    await screen.findByText('Delete')
    await user.click(screen.getByText('Delete'))

    expect(await screen.findByText(/used in a weekly plan/)).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Chicken Francese' })).toBeInTheDocument()
  })

  it('does not delete when the user cancels the confirmation', async () => {
    mockedGet.mockResolvedValue(recipe({ sourceType: 'manual' }))
    vi.spyOn(window, 'confirm').mockReturnValue(false)
    const user = userEvent.setup()
    renderAt('r1')

    await screen.findByText('Delete')
    await user.click(screen.getByText('Delete'))

    expect(mockedDelete).not.toHaveBeenCalled()
    expect(screen.getByRole('heading', { name: 'Chicken Francese' })).toBeInTheDocument()
  })
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npx vitest run src/pages/RecipeDetailPane.test.tsx`
Expected: FAIL — `Cannot find module './RecipeDetailPane'`

- [ ] **Step 3: Write minimal implementation**

Create `frontend/src/pages/RecipeDetailPane.tsx`:

```tsx
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../lib/api'
import { formatIngredientLine } from '../lib/formatIngredient'
import styles from './RecipeDetailPane.module.css'

// Rendered at the /recipes/:id child route (see RecipesLayout). No "back to
// recipes" link -- the sidebar/drawer list stays visible (desktop) or one
// tap away (mobile), so a back button is redundant with the master-detail
// layout's own navigation.
export function RecipeDetailPane() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const { data: recipe, error } = useQuery({
    queryKey: ['recipe', id],
    queryFn: () => api.getRecipe(id!),
    enabled: Boolean(id),
  })

  const deleteMutation = useMutation({
    mutationFn: (recipeId: string) => api.deleteRecipe(recipeId),
    onSuccess: (_data, recipeId) => {
      queryClient.setQueriesData<api.Recipe[]>({ queryKey: ['recipes'] }, (old) => old?.filter((r) => r.id !== recipeId))
      navigate('/recipes')
    },
  })

  const deleteError = deleteMutation.error
    ? deleteMutation.error instanceof api.ApiError
      ? deleteMutation.error.message
      : 'Could not delete that recipe.'
    : null

  function handleDelete() {
    if (!id) return
    if (!confirm('Delete this recipe?')) return
    deleteMutation.mutate(id)
  }

  if (error) return <p className="error-text">Recipe not found.</p>
  if (!recipe) return <p>Loading…</p>

  return (
    <div className={styles.root}>
      <h1>{recipe.title}</h1>
      <p className={styles.meta}>
        Serves {recipe.servings} · {recipe.mealTypes.join(', ')}
      </p>

      {recipe.attributionName && (
        <p className={styles.attribution}>
          Source:{' '}
          {recipe.attributionUrl ? (
            <a href={recipe.attributionUrl} target="_blank" rel="noreferrer">
              {recipe.attributionName}
            </a>
          ) : (
            recipe.attributionName
          )}
        </p>
      )}

      {deleteError && <p className="error-text">{deleteError}</p>}

      <div className={styles.card}>
        <h2>Ingredients</h2>
        <ul className={styles.ingredientList}>
          {recipe.ingredients.map((ing, i) => (
            <li key={i}>{formatIngredientLine(ing.quantity, ing.unit, ing.ingredientName)}</li>
          ))}
        </ul>

        <h2>Instructions</h2>
        <ol className={styles.instructions}>
          {recipe.instructions.map((step, i) => (
            <li key={i}>{step}</li>
          ))}
        </ol>
      </div>

      {recipe.sourceType !== 'starter' && (
        <div className={styles.actions}>
          <Link to={`/recipes/${recipe.id}/edit`} className={styles.editLink}>
            Edit
          </Link>
          <button type="button" className={styles.delete} onClick={handleDelete}>
            Delete
          </button>
        </div>
      )}
    </div>
  )
}
```

Create `frontend/src/pages/RecipeDetailPane.module.css`:

```css
.root {
  max-width: 640px;
}

.meta {
  color: var(--text-muted);
  font-size: 1rem;
}

.attribution {
  color: var(--text-muted);
  font-style: italic;
  margin-top: -0.5rem;
}

.card {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
  padding: var(--space-6);
  margin-top: var(--space-4);
}

.card h2 {
  font-size: 1.1rem;
}

.card h2:not(:first-child) {
  margin-top: var(--space-6);
}

.ingredientList {
  display: grid;
  gap: var(--space-2);
}

.ingredientList li {
  padding: var(--space-2) var(--space-3);
  background: var(--color-oat-light);
  border-radius: var(--radius-sm);
}

.instructions {
  line-height: 1.6;
  margin-bottom: 0;
  padding-left: var(--space-4);
}

.instructions li + li {
  margin-top: var(--space-2);
}

.actions {
  margin-top: var(--space-6);
  display: flex;
  gap: var(--space-3);
  align-items: center;
}

.editLink {
  font-weight: 700;
}

.delete {
  background: transparent;
  color: var(--danger);
  box-shadow: none;
  padding: 0.2rem 0;
  font-weight: 700;
}

.delete:hover {
  background: transparent;
  color: #7a301f;
  text-decoration: underline;
  transform: none;
  box-shadow: none;
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npx vitest run src/pages/RecipeDetailPane.test.tsx`
Expected: PASS (8 tests)

- [ ] **Step 5: Typecheck**

Run: `cd frontend && npx tsc --noEmit`
Expected: no errors

- [ ] **Step 6: Commit**

```bash
git add frontend/src/pages/RecipeDetailPane.tsx frontend/src/pages/RecipeDetailPane.module.css frontend/src/pages/RecipeDetailPane.test.tsx
git commit -m "Add RecipeDetailPane with Edit/Delete moved in from the list"
```

---

## Task 4: `RecipesLayout` — desktop two-pane shell + mobile drawer shell

**Files:**
- Create: `frontend/src/pages/RecipesLayout.tsx`
- Create: `frontend/src/pages/RecipesLayout.module.css`
- Create: `frontend/src/pages/RecipesLayout.test.tsx`

**Interfaces:**
- Consumes: `RecipeBrowserList`/`RecipeBrowserListProps` (Task 1), `RecipesEmptyState` (Task 2), `RecipeDetailPane` (Task 3), `BottomSheet` from `frontend/src/components/BottomSheet.tsx` (existing, props `{ isOpen: boolean; onClose: () => void; title: string; children: ReactNode }`), `useMediaQuery` (existing), `api.listRecipes` (existing).
- Produces: `RecipesLayout` component (no props, reads route match via `useMatch`), used as the `/recipes` layout route element in Task 5.

- [ ] **Step 1: Write the failing test**

Create `frontend/src/pages/RecipesLayout.test.tsx`:

```tsx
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
import type { Recipe } from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return { ...actual, listRecipes: vi.fn(), getRecipe: vi.fn() }
})

vi.mock('../lib/useMediaQuery', () => ({ useMediaQuery: vi.fn().mockReturnValue(false) }))

const mockedList = vi.mocked(api.listRecipes)
const mockedGet = vi.mocked(api.getRecipe)
const mockedUseMediaQuery = vi.mocked(useMediaQuery)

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
})
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && npx vitest run src/pages/RecipesLayout.test.tsx`
Expected: FAIL — `Cannot find module './RecipesLayout'`

- [ ] **Step 3: Write minimal implementation**

Create `frontend/src/pages/RecipesLayout.tsx`:

```tsx
import { useEffect, useState } from 'react'
import { Outlet, useMatch } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import * as api from '../lib/api'
import { RecipeBrowserList } from '../components/RecipeBrowserList'
import { BottomSheet } from '../components/BottomSheet'
import { useMediaQuery } from '../lib/useMediaQuery'
import styles from './RecipesLayout.module.css'

// Layout route for /recipes: owns the search/filter state and the list
// query, and renders either a desktop two-pane shell (persistent sidebar +
// <Outlet/> detail pane) or a mobile shell (drawer-toggled list + full-width
// <Outlet/>). Selecting a recipe is always real navigation to /recipes/:id
// -- this component itself never unmounts across that change, only the
// matched child route (RecipesEmptyState or RecipeDetailPane) does.
export function RecipesLayout() {
  const [search, setSearch] = useState('')
  const [mealType, setMealType] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')

  useEffect(() => {
    const timeout = setTimeout(() => setDebouncedSearch(search), 250) // debounce search-as-you-type
    return () => clearTimeout(timeout)
  }, [search])

  const {
    data: recipes = [],
    isLoading,
    error: queryError,
  } = useQuery({
    queryKey: ['recipes', { search: debouncedSearch, mealType }],
    queryFn: () => api.listRecipes({ search: debouncedSearch, mealType }),
  })
  const error = queryError ? 'Could not load recipes.' : null

  const activeId = useMatch('/recipes/:id')?.params.id ?? null
  const isMobile = useMediaQuery('(max-width: 768px)')
  const [isDrawerOpen, setIsDrawerOpen] = useState(false)

  const listProps = {
    recipes,
    isLoading,
    error,
    search,
    onSearchChange: setSearch,
    mealType,
    onMealTypeChange: setMealType,
    activeId,
  }

  if (isMobile) {
    return (
      <div className={styles.mobileRoot}>
        <button
          type="button"
          className={styles.browseButton}
          onClick={() => setIsDrawerOpen(true)}
          aria-label="Browse recipes"
        >
          ☰
        </button>
        <div className={styles.mobileDetail}>
          <Outlet />
        </div>
        <BottomSheet isOpen={isDrawerOpen} onClose={() => setIsDrawerOpen(false)} title="Recipes">
          <RecipeBrowserList {...listProps} onSelect={() => setIsDrawerOpen(false)} />
        </BottomSheet>
      </div>
    )
  }

  return (
    <div className={styles.desktopRoot}>
      <aside className={styles.sidebar}>
        <RecipeBrowserList {...listProps} />
      </aside>
      <div className={styles.detail}>
        <Outlet />
      </div>
    </div>
  )
}
```

Create `frontend/src/pages/RecipesLayout.module.css`:

```css
.desktopRoot {
  display: flex;
  gap: var(--space-6);
  align-items: flex-start;
}

.sidebar {
  flex: 0 0 320px;
  min-width: 0;
  max-height: calc(100vh - 160px);
  overflow-y: auto;
  position: sticky;
  top: var(--space-4);
}

.detail {
  flex: 1 1 auto;
  min-width: 0;
}

.mobileRoot {
  position: relative;
}

.browseButton {
  position: fixed;
  bottom: var(--space-6);
  right: var(--space-6);
  width: 3.2rem;
  height: 3.2rem;
  border-radius: 999px;
  background: var(--accent);
  color: var(--surface);
  font-size: 1.4rem;
  box-shadow: var(--shadow-md);
  z-index: 40;
}

.mobileDetail {
  min-height: 0;
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd frontend && npx vitest run src/pages/RecipesLayout.test.tsx`
Expected: PASS (5 tests)

- [ ] **Step 5: Typecheck**

Run: `cd frontend && npx tsc --noEmit`
Expected: no errors

- [ ] **Step 6: Commit**

```bash
git add frontend/src/pages/RecipesLayout.tsx frontend/src/pages/RecipesLayout.module.css frontend/src/pages/RecipesLayout.test.tsx
git commit -m "Add RecipesLayout desktop two-pane and mobile drawer shells"
```

---

## Task 5: Wire up routing, delete the old list/detail pages, verify the whole suite

**Files:**
- Modify: `frontend/src/App.tsx`
- Delete: `frontend/src/pages/RecipeListPage.tsx`
- Delete: `frontend/src/pages/RecipeListPage.module.css`
- Delete: `frontend/src/pages/RecipeListPage.test.tsx`
- Delete: `frontend/src/pages/RecipeDetailPage.tsx`
- Delete: `frontend/src/pages/RecipeDetailPage.module.css`
- Delete: `frontend/src/pages/RecipeDetailPage.test.tsx`

**Interfaces:**
- Consumes: `RecipesLayout` (Task 4), `RecipesEmptyState` (Task 2), `RecipeDetailPane` (Task 3) — all already built and tested.
- Produces: the live `/recipes` route tree used by the rest of the app (e.g. `Layout.tsx`'s nav `<Link to="/recipes">`, which needs no change since it still lands on the index empty-state).

- [ ] **Step 1: Update the route tree**

Edit `frontend/src/App.tsx`:

```tsx
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { AuthProvider } from './lib/AuthContext'
import { ProtectedRoute } from './components/ProtectedRoute'
import { HomeRoute } from './components/HomeRoute'
import { Layout } from './components/Layout'
import { SignupPage } from './pages/SignupPage'
import { LoginPage } from './pages/LoginPage'
import { RecipesLayout } from './pages/RecipesLayout'
import { RecipesEmptyState } from './pages/RecipesEmptyState'
import { RecipeDetailPane } from './pages/RecipeDetailPane'
import { RecipeFormPage } from './pages/RecipeFormPage'
import { PlannerPage } from './pages/PlannerPage'
import { GroceryListPage } from './pages/GroceryListPage'

function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          {/* The landing page has its own header/footer -- it deliberately
              sits outside the app shell's Layout (dark nav, authenticated
              links), which wouldn't make sense for a logged-out visitor. */}
          <Route path="/" element={<HomeRoute />} />

          <Route element={<Layout />}>
            <Route path="/signup" element={<SignupPage />} />
            <Route path="/login" element={<LoginPage />} />

            <Route element={<ProtectedRoute />}>
              <Route path="/recipes" element={<RecipesLayout />}>
                <Route index element={<RecipesEmptyState />} />
                <Route path=":id" element={<RecipeDetailPane />} />
              </Route>
              <Route path="/recipes/new" element={<RecipeFormPage />} />
              <Route path="/recipes/:id/edit" element={<RecipeFormPage />} />
              <Route path="/planner" element={<PlannerPage />} />
              <Route path="/grocery-list/:planId" element={<GroceryListPage />} />
            </Route>

            <Route path="*" element={<Navigate to="/" replace />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  )
}

export default App
```

- [ ] **Step 2: Delete the superseded files**

```bash
cd frontend
rm src/pages/RecipeListPage.tsx src/pages/RecipeListPage.module.css src/pages/RecipeListPage.test.tsx
rm src/pages/RecipeDetailPage.tsx src/pages/RecipeDetailPage.module.css src/pages/RecipeDetailPage.test.tsx
```

- [ ] **Step 3: Search for any other references to the deleted files**

Run: `cd frontend && grep -rn "RecipeListPage\|RecipeDetailPage" src`
Expected: no output (both were only referenced from `App.tsx`, already updated in Step 1).

- [ ] **Step 4: Typecheck**

Run: `cd frontend && npx tsc --noEmit`
Expected: no errors

- [ ] **Step 5: Run the full test suite**

Run: `cd frontend && npx vitest run`
Expected: PASS, all suites (the four new files' tests from Tasks 1-4, plus every pre-existing suite untouched by this plan — `PlannerPage.test.tsx`, `GroceryListPage.test.tsx`, `RecipePicker.test.tsx`, etc. — still passing since none of them import the deleted files).

- [ ] **Step 6: Manual smoke check**

Run: `cd frontend && npm run dev` (and, in another terminal from `backend/`, `go run ./cmd/server` if not already running).
In a browser at `http://localhost:5173/recipes`:
- Confirm the empty-state prompt shows before selecting anything.
- Click a recipe in the sidebar; confirm the detail pane updates in place with no page flash and the URL becomes `/recipes/<id>`.
- Click a second recipe; confirm the sidebar itself never re-renders/flickers and the newly selected row is visually highlighted.
- Refresh the browser at that `/recipes/<id>` URL directly; confirm it loads straight into that recipe's detail (URL sync working).
- Resize the window below ~768px (or use devtools device mode); confirm the sidebar disappears, a floating "☰" button appears, tapping it opens the drawer, and tapping a recipe in the drawer closes it and shows that recipe full-width.
- On a manually-created recipe, click Delete, confirm and confirm it navigates back to the empty state and disappears from the list.

- [ ] **Step 7: Commit**

```bash
git add frontend/src/App.tsx
git add -u frontend/src/pages/RecipeListPage.tsx frontend/src/pages/RecipeListPage.module.css frontend/src/pages/RecipeListPage.test.tsx
git add -u frontend/src/pages/RecipeDetailPage.tsx frontend/src/pages/RecipeDetailPage.module.css frontend/src/pages/RecipeDetailPage.test.tsx
git commit -m "Wire up the recipe master-detail route tree, retire the old list/detail pages"
```
