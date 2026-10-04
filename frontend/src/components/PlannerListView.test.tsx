import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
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
    hasGroceryList: false,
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

    expect(onAdd).toHaveBeenCalledWith(['r9'])
  })

  it('adds a recipe dragged onto an empty list', () => {
    const { onAdd } = renderView(listPlan())

    dropRecipe(screen.getByLabelText('Recipes for the week'), 'r9')

    expect(onAdd).toHaveBeenCalledWith(['r9'])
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

    expect(onAdd).toHaveBeenCalledWith(['r7'])
  })

  it('shows no add button when no recipe is selected and there is no picker button', () => {
    renderView(listPlan())

    expect(screen.queryByRole('button', { name: /^Add / })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '+ Add recipe' })).not.toBeInTheDocument()
  })

  describe('picking several recipes on a phone', () => {
    const recipes = [
      { id: 'r1', title: 'Chili' },
      { id: 'r2', title: 'Tacos' },
      { id: 'r3', title: 'Soup' },
    ] as api.Recipe[]

    async function openPicker() {
      mockedListRecipes.mockResolvedValue(recipes)
      const user = userEvent.setup()
      const onAdd = vi.fn()
      renderView(listPlan(), { showPickerButton: true, onAdd })
      await user.click(screen.getByRole('button', { name: '+ Add recipe' }))
      await screen.findByRole('button', { name: 'Chili' })
      return { user, onAdd }
    }

    it('toggles a recipe on and off without adding anything yet', async () => {
      const { user, onAdd } = await openPicker()

      await user.click(screen.getByRole('button', { name: 'Chili' }))
      expect(screen.getByRole('button', { name: 'Chili' })).toHaveAttribute('aria-pressed', 'true')
      await user.click(screen.getByRole('button', { name: 'Chili' }))

      expect(screen.getByRole('button', { name: 'Chili' })).toHaveAttribute('aria-pressed', 'false')
      expect(onAdd).not.toHaveBeenCalled()
    })

    it('disables the add button until a recipe is selected and counts the selection', async () => {
      const { user } = await openPicker()

      expect(screen.getByRole('button', { name: 'Select recipes to add' })).toBeDisabled()
      await user.click(screen.getByRole('button', { name: 'Chili' }))
      expect(screen.getByRole('button', { name: 'Add 1 recipe' })).toBeEnabled()
      await user.click(screen.getByRole('button', { name: 'Tacos' }))
      expect(screen.getByRole('button', { name: 'Add 2 recipes' })).toBeEnabled()
    })

    it('adds every selected recipe at once, in the order they were ticked', async () => {
      const { user, onAdd } = await openPicker()

      await user.click(screen.getByRole('button', { name: 'Soup' }))
      await user.click(screen.getByRole('button', { name: 'Chili' }))
      await user.click(screen.getByRole('button', { name: 'Add 2 recipes' }))

      expect(onAdd).toHaveBeenCalledTimes(1)
      expect(onAdd.mock.calls[0][0]).toEqual(['r3', 'r1'])
    })

    it('closes the picker once the recipes are added, and not before', async () => {
      const { user, onAdd } = await openPicker()

      await user.click(screen.getByRole('button', { name: 'Chili' }))
      await user.click(screen.getByRole('button', { name: 'Add 1 recipe' }))
      expect(screen.getByRole('dialog')).toBeInTheDocument()

      act(() => onAdd.mock.calls[0][1].onSuccess())

      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    })

    it('says it is adding while the request is in flight, then goes back to the count', async () => {
      const { user, onAdd } = await openPicker()

      await user.click(screen.getByRole('button', { name: 'Chili' }))
      await user.click(screen.getByRole('button', { name: 'Add 1 recipe' }))

      expect(screen.getByRole('button', { name: 'Adding…' })).toBeDisabled()

      act(() => onAdd.mock.calls[0][1].onSettled())

      expect(screen.getByRole('button', { name: 'Add 1 recipe' })).toBeEnabled()
    })

    it('keeps the picker and the selection open when adding fails', async () => {
      const { user, onAdd } = await openPicker()

      await user.click(screen.getByRole('button', { name: 'Chili' }))
      await user.click(screen.getByRole('button', { name: 'Add 1 recipe' }))
      act(() => onAdd.mock.calls[0][1].onSettled())

      expect(screen.getByRole('dialog')).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Chili' })).toHaveAttribute('aria-pressed', 'true')
      expect(screen.getByRole('button', { name: 'Add 1 recipe' })).toBeEnabled()
    })

    it('does not send a second request while the first is still in flight', async () => {
      const { user, onAdd } = await openPicker()

      await user.click(screen.getByRole('button', { name: 'Chili' }))
      await user.click(screen.getByRole('button', { name: 'Add 1 recipe' }))

      expect(screen.getByRole('button', { name: 'Adding…' })).toBeDisabled()
      expect(onAdd).toHaveBeenCalledTimes(1)
    })

    it('forgets the selection when the picker is closed without adding', async () => {
      const { user } = await openPicker()

      await user.click(screen.getByRole('button', { name: 'Chili' }))
      await user.keyboard('{Escape}')
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
      await user.click(screen.getByRole('button', { name: '+ Add recipe' }))

      expect(await screen.findByRole('button', { name: 'Chili' })).toHaveAttribute('aria-pressed', 'false')
      expect(screen.getByRole('button', { name: 'Select recipes to add' })).toBeDisabled()
    })
  })

  it('disables the picker button until the week has loaded', () => {
    renderView(null, { showPickerButton: true })

    expect(screen.getByRole('button', { name: '+ Add recipe' })).toBeDisabled()
  })
})
