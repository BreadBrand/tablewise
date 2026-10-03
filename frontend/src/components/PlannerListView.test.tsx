import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { PlannerListView } from './PlannerListView'
import { RECIPE_DRAG_MIME } from './RecipePicker'
import { TestQueryProvider } from '../test/TestQueryProvider'
import * as api from '../lib/api'
import type { WeeklyPlan } from '../lib/api'

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return { ...actual, listRecipes: vi.fn() }
})

const mockedListRecipes = vi.mocked(api.listRecipes)

function listPlan(slots: Array<{ id: string; title: string; slotOrder: number; servings?: number }> = []): WeeklyPlan {
  return {
    id: 'p1',
    weekStartDate: '2026-09-06',
    mode: 'list',
    modeLocked: slots.length > 0,
    slots: slots.map((s) => ({
      id: s.id,
      dayOfWeek: null,
      mealType: null,
      slotOrder: s.slotOrder,
      recipe: { id: `r-${s.id}`, title: s.title },
      servingsMultiplier: s.servings ?? 1,
    })),
  }
}

function renderView(plan: WeeklyPlan | null, handlers: Partial<React.ComponentProps<typeof PlannerListView>> = {}) {
  const props = { onAdd: vi.fn(), onUpdateServings: vi.fn(), onRemove: vi.fn(), ...handlers }
  render(
    <TestQueryProvider>
      <PlannerListView plan={plan} {...props} />
    </TestQueryProvider>,
  )
  return props
}

function dropRecipe(target: Element, recipeId: string) {
  fireEvent.drop(target, {
    dataTransfer: { getData: (type: string) => (type === RECIPE_DRAG_MIME ? recipeId : ''), types: [RECIPE_DRAG_MIME] },
  })
}

describe('PlannerListView', () => {
  beforeEach(() => {
    mockedListRecipes.mockReset().mockResolvedValue([{ id: 'r1', title: 'Chili' } as api.Recipe])
  })

  it('shows an empty state that says how to add a recipe', () => {
    renderView(listPlan())

    expect(screen.getByText('No recipes yet. Drag one here from the recipe list to add it to this week.')).toBeInTheDocument()
  })

  it('lists recipes in the order they were added, with no day labels', () => {
    renderView(
      listPlan([
        { id: 's2', title: 'Soup', slotOrder: 1 },
        { id: 's1', title: 'Chili', slotOrder: 0 },
      ]),
    )

    const rows = within(screen.getByRole('list')).getAllByRole('listitem')
    expect(rows.map((row) => row.textContent)).toEqual([expect.stringContaining('Chili'), expect.stringContaining('Soup')])
    expect(screen.queryByText(/monday|sunday|breakfast|dinner/i)).not.toBeInTheDocument()
  })

  it('removes a recipe by its slot id', async () => {
    const user = userEvent.setup()
    const { onRemove } = renderView(listPlan([{ id: 's1', title: 'Chili', slotOrder: 0 }]))

    await user.click(screen.getByLabelText('Remove Chili'))

    expect(onRemove).toHaveBeenCalledWith('s1')
  })

  it('commits a changed servings multiplier on blur', () => {
    const { onUpdateServings } = renderView(listPlan([{ id: 's1', title: 'Chili', slotOrder: 0 }]))

    const input = screen.getByLabelText('Servings multiplier for Chili')
    fireEvent.change(input, { target: { value: '2' } })
    fireEvent.blur(input)

    expect(onUpdateServings).toHaveBeenCalledWith('s1', 2)
  })

  it('adds a recipe dragged onto the list', () => {
    const { onAdd } = renderView(listPlan([{ id: 's1', title: 'Chili', slotOrder: 0 }]))

    dropRecipe(screen.getByLabelText('Recipes for the week'), 'r9')

    expect(onAdd).toHaveBeenCalledWith('r9')
  })

  it('adds a recipe dragged onto an empty list', () => {
    const { onAdd } = renderView(listPlan())

    dropRecipe(screen.getByLabelText('Recipes for the week'), 'r9')

    expect(onAdd).toHaveBeenCalledWith('r9')
  })

  it('ignores a drop that carries no recipe', () => {
    const { onAdd } = renderView(listPlan())

    fireEvent.drop(screen.getByLabelText('Recipes for the week'), { dataTransfer: { getData: () => '', types: [] } })

    expect(onAdd).not.toHaveBeenCalled()
  })

  it('lets a selected recipe be added with a button, for people who do not drag', async () => {
    const user = userEvent.setup()
    const { onAdd } = renderView(listPlan(), { selectedRecipe: { id: 'r7', title: 'Tacos' } })

    await user.click(screen.getByRole('button', { name: 'Add Tacos to the list' }))

    expect(onAdd).toHaveBeenCalledWith('r7')
  })

  it('shows no add button when no recipe is selected and there is no picker button', () => {
    renderView(listPlan())

    expect(screen.queryByRole('button', { name: /^Add / })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '+ Add recipe' })).not.toBeInTheDocument()
  })

  it('opens a picker when it is asked to show a picker button, and picking adds and closes it', async () => {
    const user = userEvent.setup()
    const { onAdd } = renderView(listPlan(), { showPickerButton: true })

    await user.click(screen.getByRole('button', { name: '+ Add recipe' }))
    await user.click(await screen.findByRole('button', { name: 'Chili' }))

    expect(onAdd).toHaveBeenCalledWith('r1')
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('disables the picker button until the week has loaded', () => {
    renderView(null, { showPickerButton: true })

    expect(screen.getByRole('button', { name: '+ Add recipe' })).toBeDisabled()
  })
})
