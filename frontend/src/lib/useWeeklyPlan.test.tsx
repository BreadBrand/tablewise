import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useWeeklyPlan } from './useWeeklyPlan'
import * as api from './api'
import type { PlanSlot, WeeklyPlan } from './api'

vi.mock('./api', async () => {
  const actual = await vi.importActual<typeof api>('./api')
  return {
    ...actual,
    getWeekPlan: vi.fn(),
    addSlot: vi.fn(),
    addRecipes: vi.fn(),
    updateSlotServings: vi.fn(),
    removeSlot: vi.fn(),
    moveSlot: vi.fn(),
    resetWeek: vi.fn(),
    setPlanMode: vi.fn(),
  }
})

const mockedGetWeekPlan = vi.mocked(api.getWeekPlan)
const mockedAddSlot = vi.mocked(api.addSlot)
const mockedAddRecipes = vi.mocked(api.addRecipes)
const mockedUpdateServings = vi.mocked(api.updateSlotServings)
const mockedRemoveSlot = vi.mocked(api.removeSlot)
const mockedMoveSlot = vi.mocked(api.moveSlot)
const mockedResetWeek = vi.mocked(api.resetWeek)
const mockedSetPlanMode = vi.mocked(api.setPlanMode)

const WEEK = '2026-09-06'

function slot(overrides: Partial<PlanSlot> = {}): PlanSlot {
  return {
    id: 's1',
    dayOfWeek: 0,
    mealType: 'dinner',
    slotOrder: 0,
    recipe: { id: 'r1', title: 'Chili' },
    servingsMultiplier: 1,
    ...overrides,
  }
}

function planOf(overrides: Partial<WeeklyPlan> = {}): WeeklyPlan {
  return { id: 'p1', weekStartDate: WEEK, mode: 'grid', modeLocked: false, hasGroceryList: false, slots: [], ...overrides }
}

async function setup(plan: WeeklyPlan = planOf()) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>
  mockedGetWeekPlan.mockResolvedValue(plan)
  const hook = renderHook(() => useWeeklyPlan(WEEK), { wrapper })
  await waitFor(() => expect(hook.result.current.plan).not.toBeNull())
  return { ...hook, client }
}

describe('useWeeklyPlan', () => {
  beforeEach(() => {
    mockedGetWeekPlan.mockReset()
    mockedAddSlot.mockReset()
    mockedUpdateServings.mockReset()
    mockedRemoveSlot.mockReset()
    mockedMoveSlot.mockReset()
    mockedResetWeek.mockReset()
    mockedSetPlanMode.mockReset()
  })

  it('has no plan until the week loads, then returns it', async () => {
    mockedGetWeekPlan.mockResolvedValue(planOf())
    const client = new QueryClient()
    const { result } = renderHook(() => useWeeklyPlan(WEEK), {
      wrapper: ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
    })

    expect(result.current.plan).toBeNull()
    await waitFor(() => expect(result.current.plan?.id).toBe('p1'))
    expect(mockedGetWeekPlan).toHaveBeenCalledWith(WEEK)
  })

  describe('placing recipes in the grid', () => {
    it('puts a recipe after the ones already in that cell, and reloads the week', async () => {
      mockedAddSlot.mockResolvedValue(slot())
      const { result } = await setup(planOf({ slots: [slot({ id: 'a', slotOrder: 0 }), slot({ id: 'b', slotOrder: 1 })] }))

      act(() => result.current.assign(0, 'dinner', 'r9'))

      await waitFor(() => expect(mockedAddSlot).toHaveBeenCalledWith('p1', { dayOfWeek: 0, mealType: 'dinner', slotOrder: 2, recipeId: 'r9', servingsMultiplier: 1 }))
      await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledTimes(2))
    })

    it('runs the caller’s own success callback', async () => {
      mockedAddSlot.mockResolvedValue(slot())
      const onSuccess = vi.fn()
      const { result } = await setup()

      act(() => result.current.assign(0, 'dinner', 'r9', { onSuccess }))

      await waitFor(() => expect(onSuccess).toHaveBeenCalled())
    })

    it('says so and reloads the week when the server refuses', async () => {
      mockedAddSlot.mockRejectedValue(new api.ApiError(400, 'validation_error', 'planned as a list'))
      const { result } = await setup()

      act(() => result.current.assign(0, 'dinner', 'r9'))

      await waitFor(() => expect(result.current.error).toBe('Could not assign that recipe.'))
      await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledTimes(2))
    })

    it('adds a leftover with the leftover flag after the ones in that cell', async () => {
      mockedAddSlot.mockResolvedValue(slot())
      const { result } = await setup(planOf({ slots: [slot({ id: 'a', slotOrder: 0 })] }))

      act(() => result.current.assignLeftover(0, 'dinner', 'r1'))

      await waitFor(() =>
        expect(mockedAddSlot).toHaveBeenCalledWith('p1', { dayOfWeek: 0, mealType: 'dinner', slotOrder: 1, recipeId: 'r1', servingsMultiplier: 1, isLeftover: true }),
      )
    })

    it('says so and reloads the week when a leftover is refused', async () => {
      mockedAddSlot.mockRejectedValue(new api.ApiError(400, 'validation_error', 'planned as a list'))
      const { result } = await setup()

      act(() => result.current.assignLeftover(0, 'dinner', 'r1'))

      await waitFor(() => expect(result.current.error).toBe('Could not assign that leftover.'))
      await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledTimes(2))
    })
  })

  describe('adding to a list week', () => {
    it('sends the recipes in the order given, with no slot order', async () => {
      mockedAddRecipes.mockResolvedValue([slot({ dayOfWeek: null, mealType: null })])
      const { result } = await setup(planOf({ mode: 'list' }))

      act(() => result.current.addRecipesToList(['r9', 'r2']))

      await waitFor(() =>
        expect(mockedAddRecipes).toHaveBeenCalledWith('p1', { recipeIds: ['r9', 'r2'], servingsMultiplier: 1 }),
      )
    })

    it('shows the added recipes and locks the week from the response alone, without reloading', async () => {
      mockedAddRecipes.mockResolvedValue([
        slot({ id: 'n1', dayOfWeek: null, mealType: null, slotOrder: 1, recipe: { id: 'r9', title: 'Tacos' } }),
        slot({ id: 'n2', dayOfWeek: null, mealType: null, slotOrder: 2, recipe: { id: 'r2', title: 'Soup' } }),
      ])
      const onSuccess = vi.fn()
      const { result } = await setup(
        planOf({ mode: 'list', slots: [slot({ id: 'a', dayOfWeek: null, mealType: null, slotOrder: 0 })] }),
      )

      act(() => result.current.addRecipesToList(['r9', 'r2'], { onSuccess }))

      await waitFor(() => expect(onSuccess).toHaveBeenCalled())
      expect(result.current.plan?.slots.map((s) => s.id)).toEqual(['a', 'n1', 'n2'])
      expect(result.current.plan?.modeLocked).toBe(true)
      expect(mockedGetWeekPlan).toHaveBeenCalledTimes(1)
    })

    it('says so and reloads the week when the server refuses', async () => {
      mockedAddRecipes.mockRejectedValue(new api.ApiError(400, 'validation_error', 'planned by day'))
      const onSuccess = vi.fn()
      const { result } = await setup(planOf({ mode: 'list' }))

      act(() => result.current.addRecipesToList(['r9'], { onSuccess }))

      await waitFor(() => expect(result.current.error).toBe('Could not add those recipes.'))
      await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledTimes(2))
      expect(onSuccess).not.toHaveBeenCalled()
    })
  })

  describe('changing and removing recipes', () => {
    it('updates servings, and reports a failure without reloading', async () => {
      mockedUpdateServings.mockRejectedValue(new Error('boom'))
      const { result } = await setup()

      act(() => result.current.updateServings('s1', 2))

      await waitFor(() => expect(mockedUpdateServings).toHaveBeenCalledWith('p1', 's1', 2))
      await waitFor(() => expect(result.current.error).toBe('Could not update servings for that slot.'))
      expect(mockedGetWeekPlan).toHaveBeenCalledTimes(1)
    })

    it('removes a slot, and reports a failure', async () => {
      mockedRemoveSlot.mockRejectedValue(new Error('boom'))
      const { result } = await setup()

      act(() => result.current.remove('s1'))

      await waitFor(() => expect(mockedRemoveSlot).toHaveBeenCalledWith('p1', 's1'))
      await waitFor(() => expect(result.current.error).toBe('Could not remove that slot.'))
    })

    it('moves a slot to the end of the target cell, and runs the caller’s success callback', async () => {
      mockedMoveSlot.mockResolvedValue(slot())
      const onSuccess = vi.fn()
      const { result } = await setup(planOf({ slots: [slot({ id: 'a', dayOfWeek: 1, mealType: 'lunch', slotOrder: 0 })] }))

      act(() => result.current.move('s1', 1, 'lunch', { onSuccess }))

      await waitFor(() => expect(mockedMoveSlot).toHaveBeenCalledWith('p1', 's1', 1, 'lunch', 1))
      await waitFor(() => expect(onSuccess).toHaveBeenCalled())
    })

    it('reports a failed move', async () => {
      mockedMoveSlot.mockRejectedValue(new Error('boom'))
      const { result } = await setup()

      act(() => result.current.move('s1', 1, 'lunch'))

      await waitFor(() => expect(result.current.error).toBe('Could not move that recipe.'))
    })

    it('resets the week, and reports a failure', async () => {
      mockedResetWeek.mockRejectedValue(new Error('boom'))
      const { result } = await setup()

      act(() => result.current.reset())

      await waitFor(() => expect(mockedResetWeek).toHaveBeenCalledWith('p1'))
      await waitFor(() => expect(result.current.error).toBe('Could not reset this week’s plan.'))
    })

    it('clears an earlier error once a later change succeeds', async () => {
      mockedRemoveSlot.mockRejectedValueOnce(new Error('boom')).mockResolvedValue(undefined)
      const { result } = await setup()

      act(() => result.current.remove('s1'))
      await waitFor(() => expect(result.current.error).toBe('Could not remove that slot.'))
      act(() => result.current.remove('s1'))

      await waitFor(() => expect(result.current.error).toBeNull())
    })
  })

  describe('changing how the week is planned', () => {
    it('stores the returned week, drops the cached grocery list and its helpers, and runs the settled callback', async () => {
      mockedSetPlanMode.mockResolvedValue(planOf({ mode: 'list' }))
      const onSettled = vi.fn()
      const { result, client } = await setup(planOf({ modeLocked: true }))
      client.setQueryData(['groceryList', 'p1'], { id: 'l1', items: [] })
      client.setQueryData(['ambiguities', 'l1'], [])
      client.setQueryData(['unitConflicts', 'l1'], [])

      act(() => result.current.setMode('list', true, { onSettled }))

      await waitFor(() => expect(result.current.plan?.mode).toBe('list'))
      expect(mockedSetPlanMode).toHaveBeenCalledWith('p1', 'list', true)
      expect(client.getQueryData(['groceryList', 'p1'])).toBeUndefined()
      expect(client.getQueryData(['ambiguities', 'l1'])).toBeUndefined()
      expect(client.getQueryData(['unitConflicts', 'l1'])).toBeUndefined()
      expect(onSettled).toHaveBeenCalled()
    })

    it('explains a refusal because someone added meanwhile, reloads the week, and still runs the settled callback', async () => {
      mockedSetPlanMode.mockRejectedValue(new api.ApiError(409, 'plan_not_empty', 'not empty'))
      const onSettled = vi.fn()
      const { result } = await setup()

      act(() => result.current.setMode('list', false, { onSettled }))

      await waitFor(() => expect(result.current.error).toBe('Someone just added to this week, so it cannot be switched. Clear it to switch.'))
      await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledTimes(2))
      expect(onSettled).toHaveBeenCalled()
    })

    it('gives a general message for any other failure', async () => {
      mockedSetPlanMode.mockRejectedValue(new Error('boom'))
      const { result } = await setup()

      act(() => result.current.setMode('list', false))

      await waitFor(() => expect(result.current.error).toBe('Could not change how this week is planned.'))
    })
  })
})
