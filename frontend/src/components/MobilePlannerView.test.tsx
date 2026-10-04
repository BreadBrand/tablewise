import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { MobilePlannerView } from './MobilePlannerView'
import { TestQueryProvider } from '../test/TestQueryProvider'
import * as api from '../lib/api'
import type { Recipe, WeeklyPlan } from '../lib/api'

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

function emptyPlan(): WeeklyPlan {
  return { id: 'p1', weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false, slots: [] }
}

describe('MobilePlannerView', () => {
  beforeEach(() => {
    mockedList.mockReset().mockResolvedValue([])
  })

  it('renders all 7 days with their formatted labels', () => {
    render(
      <TestQueryProvider>
        <MobilePlannerView
          plan={emptyPlan()}
          weekStart="2026-09-06"
          onAssign={vi.fn()}
          onUpdateServings={vi.fn()}
          onRemove={vi.fn()}
        />
      </TestQueryProvider>,
    )

    expect(screen.getByText('Sunday, Sep 6')).toBeInTheDocument()
    expect(screen.getByText('Saturday, Sep 12')).toBeInTheDocument()
  })

  it('shows an assigned slot with its recipe title and a remove control', async () => {
    const plan: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        { id: 's1', dayOfWeek: 0, mealType: 'breakfast', slotOrder: 0, recipe: { id: 'r1', title: 'Oatmeal' }, servingsMultiplier: 1 },
      ],
    }
    const onRemove = vi.fn()
    const user = userEvent.setup()
    render(
      <TestQueryProvider>
        <MobilePlannerView plan={plan} weekStart="2026-09-06" onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={onRemove} />
      </TestQueryProvider>,
    )

    expect(screen.getByText('Oatmeal')).toBeInTheDocument()
    await user.click(screen.getByLabelText('Remove Oatmeal'))

    expect(onRemove).toHaveBeenCalledWith('s1')
  })

  it('opens a picker scoped to the tapped slot, and assigns the picked recipe to it', async () => {
    mockedList.mockResolvedValue([recipe({ id: 'r9', title: 'Pancakes' })])
    const onAssign = vi.fn()
    const user = userEvent.setup()
    render(
      <TestQueryProvider>
        <MobilePlannerView plan={emptyPlan()} weekStart="2026-09-06" onAssign={onAssign} onUpdateServings={vi.fn()} onRemove={vi.fn()} />
      </TestQueryProvider>,
    )

    const addButtons = screen.getAllByRole('button', { name: '+ Add' })
    await user.click(addButtons[0])

    expect(await screen.findByText('Add to Sunday, Sep 6 – breakfast')).toBeInTheDocument()

    await user.click(await screen.findByText('Pancakes'))

    expect(onAssign).toHaveBeenCalledWith(0, 'breakfast', 'r9')
    expect(screen.queryByText('Add to Sunday, Sep 6 – breakfast')).not.toBeInTheDocument()
  })

  it('supports multiple assignments in the same slot (FR14)', () => {
    const plan: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        { id: 's1', dayOfWeek: 0, mealType: 'snack', slotOrder: 0, recipe: { id: 'r1', title: 'Chips' }, servingsMultiplier: 1 },
        { id: 's2', dayOfWeek: 0, mealType: 'snack', slotOrder: 1, recipe: { id: 'r2', title: 'Fruit' }, servingsMultiplier: 1 },
      ],
    }
    render(
      <TestQueryProvider>
        <MobilePlannerView plan={plan} weekStart="2026-09-06" onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={vi.fn()} />
      </TestQueryProvider>,
    )

    expect(screen.getByText('Chips')).toBeInTheDocument()
    expect(screen.getByText('Fruit')).toBeInTheDocument()
  })

  it('commits a servings change on blur', async () => {
    const plan: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        { id: 's1', dayOfWeek: 0, mealType: 'breakfast', slotOrder: 0, recipe: { id: 'r1', title: 'Oatmeal' }, servingsMultiplier: 1 },
      ],
    }
    const onUpdateServings = vi.fn()
    const user = userEvent.setup()
    render(
      <TestQueryProvider>
        <MobilePlannerView plan={plan} weekStart="2026-09-06" onAssign={vi.fn()} onUpdateServings={onUpdateServings} onRemove={vi.fn()} />
      </TestQueryProvider>,
    )

    const input = screen.getByLabelText('Servings multiplier for Oatmeal')
    await user.clear(input)
    await user.type(input, '3')
    await user.tab()

    await waitFor(() => expect(onUpdateServings).toHaveBeenCalledWith('s1', 3))
  })

  it('disables the Leftovers action when nothing is planned yet', () => {
    render(
      <MobilePlannerView plan={emptyPlan()} weekStart="2026-09-06" onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={vi.fn()} />,
    )

    const leftoverButtons = screen.getAllByRole('button', { name: '+ Leftovers' })
    expect(leftoverButtons[0]).toBeDisabled()
  })

  it('opens a leftovers picker scoped to the tapped slot and assigns the leftover recipe', async () => {
    const onAssignLeftover = vi.fn()
    const user = userEvent.setup()
    render(
      <MobilePlannerView
        plan={emptyPlan()}
        weekStart="2026-09-06"
        onAssign={vi.fn()}
        onUpdateServings={vi.fn()}
        onRemove={vi.fn()}
        leftoverOptions={[{ id: 'r1', title: 'Chili' }]}
        onAssignLeftover={onAssignLeftover}
      />,
    )

    const leftoverButtons = screen.getAllByRole('button', { name: '+ Leftovers' })
    await user.click(leftoverButtons[0])

    expect(await screen.findByText('Leftovers for Sunday, Sep 6 – breakfast')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Chili' }))

    expect(onAssignLeftover).toHaveBeenCalledWith(0, 'breakfast', 'r1')
    expect(screen.queryByText('Leftovers for Sunday, Sep 6 – breakfast')).not.toBeInTheDocument()
  })

  it('shows a Leftovers badge and hides the servings input for a leftover slot', () => {
    const plan: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        {
          id: 's1',
          dayOfWeek: 0,
          mealType: 'dinner',
          slotOrder: 0,
          recipe: { id: 'r1', title: 'Chili' },
          servingsMultiplier: 1,
          isLeftover: true,
        },
      ],
    }
    render(<MobilePlannerView plan={plan} weekStart="2026-09-06" onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={vi.fn()} />)

    expect(screen.getByText('Leftovers')).toBeInTheDocument()
    expect(screen.queryByLabelText('Servings multiplier for Chili')).not.toBeInTheDocument()
  })

  describe('moving a placed recipe', () => {
    function planWithTwoDinners(): WeeklyPlan {
      return {
        id: 'p1',
        weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
        slots: [
          { id: 's1', dayOfWeek: 0, mealType: 'dinner', slotOrder: 0, servingsMultiplier: 1, recipe: { id: 'r1', title: 'Chili' } },
          { id: 's2', dayOfWeek: 1, mealType: 'dinner', slotOrder: 0, servingsMultiplier: 1, recipe: { id: 'r2', title: 'Soup' } },
        ],
      }
    }

    function renderMovable(onMove = vi.fn()) {
      render(
        <TestQueryProvider>
          <MobilePlannerView
            plan={planWithTwoDinners()}
            weekStart="2026-09-06"
            onAssign={vi.fn()}
            onUpdateServings={vi.fn()}
            onRemove={vi.fn()}
            onMove={onMove}
          />
        </TestQueryProvider>,
      )
      return onMove
    }

    it('offers a Move button on each placed recipe', () => {
      renderMovable()

      expect(screen.getByRole('button', { name: 'Move Chili' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Move Soup' })).toBeInTheDocument()
      expect(screen.getAllByRole('button', { name: /^Move / })).toHaveLength(2)
    })

    it('has no Move button when the page gives it no way to move', () => {
      render(
        <TestQueryProvider>
          <MobilePlannerView
            plan={planWithTwoDinners()}
            weekStart="2026-09-06"
            onAssign={vi.fn()}
            onUpdateServings={vi.fn()}
            onRemove={vi.fn()}
          />
        </TestQueryProvider>,
      )

      expect(screen.queryByRole('button', { name: /^Move / })).not.toBeInTheDocument()
    })

    it('opens a sheet with a day-by-meal grid and disables the recipe\'s current cell', async () => {
      const user = userEvent.setup()
      renderMovable()

      await user.click(screen.getByRole('button', { name: 'Move Chili' }))

      expect(screen.getByRole('heading', { name: 'Move Chili' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Sun, Sep 6 dinner (current location)' })).toBeDisabled()
      expect(screen.getByRole('button', { name: 'Mon, Sep 7 lunch' })).toBeEnabled()
      expect(screen.getByRole('button', { name: 'Sat, Sep 12 snack' })).toBeEnabled()
    })

    it('shows how many recipes are already in a cell', async () => {
      const user = userEvent.setup()
      renderMovable()

      await user.click(screen.getByRole('button', { name: 'Move Chili' }))

      expect(screen.getByRole('button', { name: 'Mon, Sep 7 dinner' })).toHaveTextContent('1')
      expect(screen.getByRole('button', { name: 'Mon, Sep 7 lunch' })).not.toHaveTextContent('1')
    })

    it('moves the recipe when a destination cell is tapped, then closes the sheet', async () => {
      const user = userEvent.setup()
      const onMove = renderMovable()

      await user.click(screen.getByRole('button', { name: 'Move Chili' }))
      await user.click(screen.getByRole('button', { name: 'Tue, Sep 8 lunch' }))

      expect(onMove).toHaveBeenCalledTimes(1)
      expect(onMove).toHaveBeenCalledWith('s1', 2, 'lunch')
      expect(screen.queryByRole('heading', { name: 'Move Chili' })).not.toBeInTheDocument()
    })

    it('does not move anything when the sheet is dismissed', async () => {
      const user = userEvent.setup()
      const onMove = renderMovable()

      await user.click(screen.getByRole('button', { name: 'Move Chili' }))
      await user.keyboard('{Escape}')

      expect(onMove).not.toHaveBeenCalled()
      expect(screen.queryByRole('heading', { name: 'Move Chili' })).not.toBeInTheDocument()
    })
  })
})
