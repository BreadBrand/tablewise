import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { MobilePlannerView } from './MobilePlannerView'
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
  return { id: 'p1', weekStartDate: '2026-09-06', slots: [] }
}

describe('MobilePlannerView', () => {
  beforeEach(() => {
    mockedList.mockReset().mockResolvedValue([])
  })

  it('renders all 7 days with their formatted labels', () => {
    render(
      <MobilePlannerView
        plan={emptyPlan()}
        weekStart="2026-09-06"
        onAssign={vi.fn()}
        onUpdateServings={vi.fn()}
        onRemove={vi.fn()}
      />,
    )

    expect(screen.getByText('Sunday, Sep 6')).toBeInTheDocument()
    expect(screen.getByText('Saturday, Sep 12')).toBeInTheDocument()
  })

  it('shows an assigned slot with its recipe title and a remove control', async () => {
    const plan: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06',
      slots: [
        { id: 's1', dayOfWeek: 0, mealType: 'breakfast', slotOrder: 0, recipe: { id: 'r1', title: 'Oatmeal' }, servingsMultiplier: 1 },
      ],
    }
    const onRemove = vi.fn()
    const user = userEvent.setup()
    render(
      <MobilePlannerView plan={plan} weekStart="2026-09-06" onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={onRemove} />,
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
      <MobilePlannerView plan={emptyPlan()} weekStart="2026-09-06" onAssign={onAssign} onUpdateServings={vi.fn()} onRemove={vi.fn()} />,
    )

    const addButtons = screen.getAllByRole('button', { name: '+ Add' })
    // First day (Sunday) x first meal type (breakfast) is the first Add button.
    await user.click(addButtons[0])

    expect(await screen.findByText('Add to Sunday, Sep 6 – breakfast')).toBeInTheDocument()

    await user.click(await screen.findByText('Pancakes'))

    expect(onAssign).toHaveBeenCalledWith(0, 'breakfast', 'r9')
    expect(screen.queryByText('Add to Sunday, Sep 6 – breakfast')).not.toBeInTheDocument()
  })

  it('supports multiple assignments in the same slot (FR14)', () => {
    const plan: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06',
      slots: [
        { id: 's1', dayOfWeek: 0, mealType: 'snack', slotOrder: 0, recipe: { id: 'r1', title: 'Chips' }, servingsMultiplier: 1 },
        { id: 's2', dayOfWeek: 0, mealType: 'snack', slotOrder: 1, recipe: { id: 'r2', title: 'Fruit' }, servingsMultiplier: 1 },
      ],
    }
    render(<MobilePlannerView plan={plan} weekStart="2026-09-06" onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={vi.fn()} />)

    expect(screen.getByText('Chips')).toBeInTheDocument()
    expect(screen.getByText('Fruit')).toBeInTheDocument()
  })

  it('commits a servings change on blur', async () => {
    const plan: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06',
      slots: [
        { id: 's1', dayOfWeek: 0, mealType: 'breakfast', slotOrder: 0, recipe: { id: 'r1', title: 'Oatmeal' }, servingsMultiplier: 1 },
      ],
    }
    const onUpdateServings = vi.fn()
    const user = userEvent.setup()
    render(
      <MobilePlannerView plan={plan} weekStart="2026-09-06" onAssign={vi.fn()} onUpdateServings={onUpdateServings} onRemove={vi.fn()} />,
    )

    const input = screen.getByLabelText('Servings multiplier for Oatmeal')
    await user.clear(input)
    await user.type(input, '3')
    await user.tab()

    await waitFor(() => expect(onUpdateServings).toHaveBeenCalledWith('s1', 3))
  })
})
