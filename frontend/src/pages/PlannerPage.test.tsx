import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { PlannerPage } from './PlannerPage'
import { RECIPE_DRAG_MIME } from '../components/RecipePicker'
import { SLOT_DRAG_MIME } from '../components/PlanSlotCell'
import { useMediaQuery } from '../lib/useMediaQuery'
import { liveSync } from '../lib/liveSync'
import { formatDayLabel } from '../lib/week'
import { TestQueryProvider } from '../test/TestQueryProvider'
import { dialogButton } from '../test/dialog'
import * as api from '../lib/api'
import type { WeeklyPlan } from '../lib/api'

function renderPage() {
  return render(
    <TestQueryProvider>
      <MemoryRouter>
        <PlannerPage />
      </MemoryRouter>
    </TestQueryProvider>,
  )
}

const mockedUseMediaQuery = vi.mocked(useMediaQuery)

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return {
    ...actual,
    getWeekPlan: vi.fn(),
    addSlot: vi.fn(),
    addRecipes: vi.fn(),
    updateSlotServings: vi.fn(),
    removeSlot: vi.fn(),
    resetWeek: vi.fn(),
    moveSlot: vi.fn(),
    setPlanMode: vi.fn(),
    listRecipes: vi.fn(),
  }
})

vi.mock('../lib/useMediaQuery', () => ({ useMediaQuery: vi.fn().mockReturnValue(false) }))

const mockedGetWeekPlan = vi.mocked(api.getWeekPlan)
const mockedAddSlot = vi.mocked(api.addSlot)
const mockedAddRecipes = vi.mocked(api.addRecipes)
const mockedRemoveSlot = vi.mocked(api.removeSlot)
const mockedResetWeek = vi.mocked(api.resetWeek)
const mockedMoveSlot = vi.mocked(api.moveSlot)
const mockedSetPlanMode = vi.mocked(api.setPlanMode)
const mockedUpdateSlotServings = vi.mocked(api.updateSlotServings)
const mockedListRecipes = vi.mocked(api.listRecipes)

function recipe(overrides: Partial<api.Recipe> = {}): api.Recipe {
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

function emptyPlan(weekStartDate: string): WeeklyPlan {
  return { id: 'p1', weekStartDate, mode: 'grid', modeLocked: false, hasGroceryList: false, slots: [] }
}

describe('PlannerPage', () => {
  beforeEach(() => {
    mockedGetWeekPlan.mockReset()
    mockedAddSlot.mockReset()
    mockedAddRecipes.mockReset()
    mockedRemoveSlot.mockReset()
    mockedResetWeek.mockReset()
    mockedMoveSlot.mockReset()
    mockedSetPlanMode.mockReset()
    mockedUpdateSlotServings.mockReset()
    mockedListRecipes.mockReset().mockResolvedValue([])
    mockedUseMediaQuery.mockReset().mockReturnValue(false)
    liveSync.reset()
  })

  it('loads the current week on mount and shows the week label', async () => {
    mockedGetWeekPlan.mockImplementation((weekStart) => Promise.resolve(emptyPlan(weekStart)))
    renderPage()

    await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalled())
    const requestedWeek = mockedGetWeekPlan.mock.calls[0][0]
    expect(await screen.findByText(`Week of ${requestedWeek}`)).toBeInTheDocument()
  })

  it('shows the loader in place of the planner while the plan is loading, then the planner', async () => {
    mockedUseMediaQuery.mockReturnValue(true)
    let resolvePlan: (plan: WeeklyPlan) => void = () => {}
    mockedGetWeekPlan.mockReturnValue(new Promise((resolve) => (resolvePlan = resolve)))
    renderPage()

    expect(await screen.findByRole('status')).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Weekly plan' })).not.toBeInTheDocument()

    resolvePlan(emptyPlan('2026-09-28'))
    await waitFor(() => expect(screen.queryByRole('status')).not.toBeInTheDocument())
    expect(screen.getByRole('region', { name: 'Weekly plan' })).toBeInTheDocument()
  })

  it('navigating to the next/previous week re-fetches with the shifted date', async () => {
    mockedGetWeekPlan.mockImplementation((weekStart) => Promise.resolve(emptyPlan(weekStart)))
    const user = userEvent.setup()
    renderPage()

    await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledTimes(1))
    const firstWeek = mockedGetWeekPlan.mock.calls[0][0]

    await user.click(screen.getByText(/Next week/))
    await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledTimes(2))
    const secondWeek = mockedGetWeekPlan.mock.calls[1][0]
    expect(secondWeek).not.toBe(firstWeek)

    await user.click(screen.getByText(/Previous week/))
    await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledTimes(3))
    expect(mockedGetWeekPlan.mock.calls[2][0]).toBe(firstWeek)
  })

  it('names the week buttons for screen readers and keeps their words in their own element', async () => {
    mockedGetWeekPlan.mockImplementation((weekStart) => Promise.resolve(emptyPlan(weekStart)))
    renderPage()

    await screen.findByRole('region', { name: 'Weekly plan' })

    expect(screen.getByRole('button', { name: 'Previous week' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Next week' })).toBeInTheDocument()
    expect(screen.getByText('Previous week').tagName).toBe('SPAN')
    expect(screen.getByText('Next week').tagName).toBe('SPAN')
  })

  it('dropping a recipe on a grid cell assigns it and reloads the plan (FR13)', async () => {
    mockedGetWeekPlan
      .mockResolvedValueOnce(emptyPlan('2026-09-06'))
      .mockResolvedValueOnce({
        id: 'p1',
        weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
        slots: [
          {
            id: 's1',
            dayOfWeek: 0,
            mealType: 'breakfast',
            slotOrder: 0,
            recipe: { id: 'r1', title: 'Oatmeal' },
            servingsMultiplier: 1,
          },
        ],
      })
    mockedAddSlot.mockResolvedValue({
      id: 's1',
      dayOfWeek: 0,
      mealType: 'breakfast',
      slotOrder: 0,
      recipe: { id: 'r1', title: 'Oatmeal' },
      servingsMultiplier: 1,
    })

    renderPage()
    await waitFor(() => expect(mockedGetWeekPlan).toHaveResolvedTimes(1))

    const breakfastRow = screen.getAllByRole('row')[1]
    const sundayCell = breakfastRow.querySelectorAll('td')[0]
    const dropTarget = sundayCell.firstChild as Element

    const dataTransfer = {
      getData: (type: string) => (type === RECIPE_DRAG_MIME ? 'r1' : ''),
      types: [RECIPE_DRAG_MIME],
    }
    fireEvent.drop(dropTarget, { dataTransfer })

    await waitFor(() =>
      expect(mockedAddSlot).toHaveBeenCalledWith('p1', {
        dayOfWeek: 0,
        mealType: 'breakfast',
        slotOrder: 0,
        recipeId: 'r1',
        servingsMultiplier: 1,
      }),
    )
    expect(await screen.findByText('Oatmeal')).toBeInTheDocument()
  })

  it('dragging a placed recipe to a different cell moves it there (not a fresh assignment)', async () => {
    const planWithSlot: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        {
          id: 's1',
          dayOfWeek: 0,
          mealType: 'breakfast',
          slotOrder: 0,
          recipe: { id: 'r1', title: 'Oatmeal' },
          servingsMultiplier: 1,
        },
      ],
    }
    const movedPlan: WeeklyPlan = {
      ...planWithSlot,
      slots: [{ ...planWithSlot.slots[0], dayOfWeek: 1, mealType: 'dinner', slotOrder: 0 }],
    }
    mockedGetWeekPlan.mockResolvedValueOnce(planWithSlot).mockResolvedValueOnce(movedPlan)
    mockedMoveSlot.mockResolvedValue(movedPlan.slots[0])

    renderPage()
    await screen.findByText('Oatmeal')

    const dinnerRow = screen.getAllByRole('row')[3]
    const mondayCell = dinnerRow.querySelectorAll('td')[1]
    const dropTarget = mondayCell.firstChild as Element

    const dataTransfer = {
      getData: (type: string) => (type === SLOT_DRAG_MIME ? 's1' : ''),
      types: [SLOT_DRAG_MIME],
    }
    fireEvent.drop(dropTarget, { dataTransfer })

    await waitFor(() => expect(mockedMoveSlot).toHaveBeenCalledWith('p1', 's1', 1, 'dinner', 0))
    expect(mockedAddSlot).not.toHaveBeenCalled()
  })

  it('assigns a recipe via keyboard selection + a slot Add button (no drag required)', async () => {
    mockedGetWeekPlan
      .mockResolvedValueOnce(emptyPlan('2026-09-06'))
      .mockResolvedValueOnce({
        id: 'p1',
        weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
        slots: [
          {
            id: 's1',
            dayOfWeek: 0,
            mealType: 'breakfast',
            slotOrder: 0,
            recipe: { id: 'r1', title: 'Oatmeal' },
            servingsMultiplier: 1,
          },
        ],
      })
    mockedListRecipes.mockResolvedValue([recipe()])
    mockedAddSlot.mockResolvedValue({
      id: 's1',
      dayOfWeek: 0,
      mealType: 'breakfast',
      slotOrder: 0,
      recipe: { id: 'r1', title: 'Oatmeal' },
      servingsMultiplier: 1,
    })

    const user = userEvent.setup()
    renderPage()
    await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledTimes(1))

    const card = await screen.findByText('Oatmeal', { selector: '[draggable]' })
    await user.click(card)

    const addButton = await screen.findByRole('button', { name: /add oatmeal to sunday breakfast/i })
    await user.click(addButton)

    await waitFor(() =>
      expect(mockedAddSlot).toHaveBeenCalledWith('p1', {
        dayOfWeek: 0,
        mealType: 'breakfast',
        slotOrder: 0,
        recipeId: 'r1',
        servingsMultiplier: 1,
      }),
    )
  })

  it("offers this week's distinct planned recipes as leftovers options, deduplicated, and assigns one via the desktop grid", async () => {
    mockedGetWeekPlan.mockResolvedValue({
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        { id: 's1', dayOfWeek: 0, mealType: 'dinner', slotOrder: 0, recipe: { id: 'r1', title: 'Chili' }, servingsMultiplier: 1 },
        { id: 's2', dayOfWeek: 3, mealType: 'dinner', slotOrder: 0, recipe: { id: 'r1', title: 'Chili' }, servingsMultiplier: 2 },
      ],
    })
    mockedAddSlot.mockResolvedValue({
      id: 's3',
      dayOfWeek: 1,
      mealType: 'lunch',
      slotOrder: 0,
      recipe: { id: 'r1', title: 'Chili' },
      servingsMultiplier: 1,
      isLeftover: true,
    })

    const user = userEvent.setup()
    renderPage()
    await waitFor(() => expect(mockedGetWeekPlan).toHaveResolvedTimes(1))

    const lunchRow = screen.getAllByRole('row')[2]
    const mondayCell = lunchRow.querySelectorAll('td')[1]
    const leftoverButton = within(mondayCell as HTMLElement).getByRole('button', { name: /leftovers/i })
    expect(leftoverButton).toBeEnabled()
    await user.click(leftoverButton)
    await user.click(screen.getByRole('button', { name: 'Chili' }))

    await waitFor(() =>
      expect(mockedAddSlot).toHaveBeenCalledWith('p1', {
        dayOfWeek: 1,
        mealType: 'lunch',
        slotOrder: 0,
        recipeId: 'r1',
        servingsMultiplier: 1,
        isLeftover: true,
      }),
    )
  })

  it('removing a slot calls removeSlot and reloads (FR16)', async () => {
    const planWithSlot: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        {
          id: 's1',
          dayOfWeek: 0,
          mealType: 'breakfast',
          slotOrder: 0,
          recipe: { id: 'r1', title: 'Oatmeal' },
          servingsMultiplier: 1,
        },
      ],
    }
    mockedGetWeekPlan.mockResolvedValueOnce(planWithSlot).mockResolvedValueOnce(emptyPlan('2026-09-06'))
    mockedRemoveSlot.mockResolvedValue(undefined)

    const user = userEvent.setup()
    renderPage()

    await screen.findByText('Oatmeal')
    await user.click(screen.getByLabelText('Remove Oatmeal'))

    await waitFor(() => expect(mockedRemoveSlot).toHaveBeenCalledWith('p1', 's1'))
    await waitFor(() => expect(screen.queryByText('Oatmeal')).not.toBeInTheDocument())
  })

  it('hides the reset button when the plan has no slots', async () => {
    mockedGetWeekPlan.mockResolvedValue(emptyPlan('2026-09-06'))
    renderPage()

    await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalled())
    expect(screen.queryByText('Reset plan')).not.toBeInTheDocument()
  })

  it('resets the plan after confirmation and reloads', async () => {
    const planWithSlot: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        {
          id: 's1',
          dayOfWeek: 0,
          mealType: 'breakfast',
          slotOrder: 0,
          recipe: { id: 'r1', title: 'Oatmeal' },
          servingsMultiplier: 1,
        },
      ],
    }
    mockedGetWeekPlan.mockResolvedValueOnce(planWithSlot).mockResolvedValueOnce(emptyPlan('2026-09-06'))
    mockedResetWeek.mockResolvedValue(undefined)
    const user = userEvent.setup()
    renderPage()

    await screen.findByText('Oatmeal')
    await user.click(screen.getByText('Reset plan'))
    await user.click(dialogButton('Clear plan'))

    expect(mockedResetWeek).toHaveBeenCalledWith('p1')
    await waitFor(() => expect(screen.queryByText('Oatmeal')).not.toBeInTheDocument())
    expect(screen.queryByText('Reset plan')).not.toBeInTheDocument()
  })

  it('does not reset the plan when the user cancels the confirmation', async () => {
    const planWithSlot: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        {
          id: 's1',
          dayOfWeek: 0,
          mealType: 'breakfast',
          slotOrder: 0,
          recipe: { id: 'r1', title: 'Oatmeal' },
          servingsMultiplier: 1,
        },
      ],
    }
    mockedGetWeekPlan.mockResolvedValue(planWithSlot)
    const nativeConfirm = vi.spyOn(window, 'confirm')
    const user = userEvent.setup()
    renderPage()

    await screen.findByText('Oatmeal')
    await user.click(screen.getByText('Reset plan'))
    await user.click(dialogButton('Cancel'))

    expect(nativeConfirm).not.toHaveBeenCalled()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

    expect(mockedResetWeek).not.toHaveBeenCalled()
    expect(screen.getByText('Oatmeal')).toBeInTheDocument()
  })

  it('shows an error and keeps the plan if resetting it fails', async () => {
    const planWithSlot: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        {
          id: 's1',
          dayOfWeek: 0,
          mealType: 'breakfast',
          slotOrder: 0,
          recipe: { id: 'r1', title: 'Oatmeal' },
          servingsMultiplier: 1,
        },
      ],
    }
    mockedGetWeekPlan.mockResolvedValue(planWithSlot)
    mockedResetWeek.mockRejectedValue(new Error('boom'))
    const user = userEvent.setup()
    renderPage()

    await screen.findByText('Oatmeal')
    await user.click(screen.getByText('Reset plan'))
    await user.click(dialogButton('Clear plan'))

    expect(await screen.findByText('Could not reset this week’s plan.')).toBeInTheDocument()
    expect(screen.getByText('Oatmeal')).toBeInTheDocument()
  })

  it('shows an error and keeps the slot if removing it fails', async () => {
    const planWithSlot: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        {
          id: 's1',
          dayOfWeek: 0,
          mealType: 'breakfast',
          slotOrder: 0,
          recipe: { id: 'r1', title: 'Oatmeal' },
          servingsMultiplier: 1,
        },
      ],
    }
    mockedGetWeekPlan.mockResolvedValue(planWithSlot)
    mockedRemoveSlot.mockRejectedValue(new Error('network error'))

    const user = userEvent.setup()
    renderPage()

    await screen.findByText('Oatmeal')
    await user.click(screen.getByLabelText('Remove Oatmeal'))

    expect(await screen.findByText('Could not remove that slot.')).toBeInTheDocument()
    expect(screen.getByText('Oatmeal')).toBeInTheDocument()
  })

  it('shows an error if updating servings fails', async () => {
    const planWithSlot: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        {
          id: 's1',
          dayOfWeek: 0,
          mealType: 'breakfast',
          slotOrder: 0,
          recipe: { id: 'r1', title: 'Oatmeal' },
          servingsMultiplier: 1,
        },
      ],
    }
    mockedGetWeekPlan.mockResolvedValue(planWithSlot)
    mockedUpdateSlotServings.mockRejectedValue(new Error('network error'))

    const user = userEvent.setup()
    renderPage()

    const input = await screen.findByLabelText('Servings multiplier for Oatmeal')
    await user.clear(input)
    await user.type(input, '2')
    await user.tab()

    expect(await screen.findByText('Could not update servings for that slot.')).toBeInTheDocument()
  })

  it('clears a shown error once a later action succeeds', async () => {
    const planWithSlot: WeeklyPlan = {
      id: 'p1',
      weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false,
      slots: [
        {
          id: 's1',
          dayOfWeek: 0,
          mealType: 'breakfast',
          slotOrder: 0,
          recipe: { id: 'r1', title: 'Oatmeal' },
          servingsMultiplier: 1,
        },
      ],
    }
    mockedGetWeekPlan.mockResolvedValue(planWithSlot)
    mockedUpdateSlotServings.mockRejectedValue(new Error('network error'))
    mockedRemoveSlot.mockResolvedValue(undefined)

    const user = userEvent.setup()
    renderPage()

    const input = await screen.findByLabelText('Servings multiplier for Oatmeal')
    await user.clear(input)
    await user.type(input, '2')
    await user.tab()
    expect(await screen.findByText('Could not update servings for that slot.')).toBeInTheDocument()

    await user.click(screen.getByLabelText('Remove Oatmeal'))

    await waitFor(() => expect(mockedRemoveSlot).toHaveBeenCalled())
    expect(screen.queryByText('Could not update servings for that slot.')).not.toBeInTheDocument()
  })

  it('renders the mobile day-stack view instead of the desktop grid on a narrow viewport', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-09-06T12:00:00Z'))

    try {
      mockedUseMediaQuery.mockReturnValue(true)
      mockedGetWeekPlan.mockImplementation((weekStart) => Promise.resolve(emptyPlan(weekStart)))

      renderPage()

      expect(await screen.findByText(formatDayLabel('2026-09-06', 0))).toBeInTheDocument()
      expect(screen.queryByRole('table')).not.toBeInTheDocument()
    } finally {
      vi.useRealTimers()
    }
  })
  describe('moving a recipe on a phone', () => {
    beforeEach(() => {
      vi.useFakeTimers({ toFake: ['Date'] })
      vi.setSystemTime(new Date('2026-09-06T12:00:00Z'))
      mockedUseMediaQuery.mockReturnValue(true)
    })
    afterEach(() => {
      vi.useRealTimers()
    })

    function planWithOatmealOnSundayBreakfast(weekStart: string): WeeklyPlan {
      return {
        id: 'p1',
        weekStartDate: weekStart,
        mode: 'grid',
        modeLocked: true, hasGroceryList: false,
        slots: [
          { id: 's1', dayOfWeek: 0, mealType: 'breakfast', slotOrder: 0, servingsMultiplier: 1, recipe: { id: 'r1', title: 'Oatmeal' } },
        ],
      }
    }

    it('moves the recipe through the sheet and confirms where it went', async () => {
      mockedGetWeekPlan.mockImplementation((weekStart) => Promise.resolve(planWithOatmealOnSundayBreakfast(weekStart)))
      mockedMoveSlot.mockResolvedValue({ id: 's1', dayOfWeek: 1, mealType: 'lunch', slotOrder: 0, servingsMultiplier: 1, recipe: { id: 'r1', title: 'Oatmeal' } })
      const user = userEvent.setup()
      renderPage()

      await user.click(await screen.findByRole('button', { name: 'Move Oatmeal' }))
      await user.click(screen.getByRole('button', { name: 'Mon, Sep 7 lunch' }))

      await waitFor(() => expect(mockedMoveSlot).toHaveBeenCalledWith('p1', 's1', 1, 'lunch', 0))
      await waitFor(() => expect(liveSync.getSnapshot().toast?.text).toBe('Moved Oatmeal to Mon lunch'))
    })

    it('shows an error and no confirmation when the move fails', async () => {
      mockedGetWeekPlan.mockImplementation((weekStart) => Promise.resolve(planWithOatmealOnSundayBreakfast(weekStart)))
      mockedMoveSlot.mockRejectedValue(new Error('boom'))
      const user = userEvent.setup()
      renderPage()

      await user.click(await screen.findByRole('button', { name: 'Move Oatmeal' }))
      await user.click(screen.getByRole('button', { name: 'Mon, Sep 7 lunch' }))

      expect(await screen.findByText('Could not move that recipe.')).toBeInTheDocument()
      expect(liveSync.getSnapshot().toast).toBeNull()
    })
  })

  describe('planning style', () => {
    function planOf(overrides: Partial<WeeklyPlan> = {}): WeeklyPlan {
      return { id: 'p1', weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, hasGroceryList: false, slots: [], ...overrides }
    }

    function listSlot(id: string, title: string, slotOrder: number): api.PlanSlot {
      return {
        id,
        dayOfWeek: null,
        mealType: null,
        slotOrder,
        recipe: { id: `r-${id}`, title },
        servingsMultiplier: 1,
      }
    }

    const modeSwitch = () => screen.findByRole('switch', { name: 'Plan this week as a list' })

    function recipeDrag(recipeId: string) {
      return { dataTransfer: { getData: (type: string) => (type === RECIPE_DRAG_MIME ? recipeId : ''), types: [RECIPE_DRAG_MIME] } }
    }

    it('shows the grid for a grid week, with the switch off', async () => {
      mockedGetWeekPlan.mockResolvedValue(planOf())
      renderPage()

      expect(await modeSwitch()).toHaveAttribute('aria-checked', 'false')
      expect(screen.getByRole('table')).toBeInTheDocument()
      expect(screen.queryByLabelText('Recipes for the week')).not.toBeInTheDocument()
    })

    it('shows only the list for a list week, with the switch on and no grid', async () => {
      mockedGetWeekPlan.mockResolvedValue(
        planOf({ mode: 'list', modeLocked: true, slots: [listSlot('s1', 'Chili', 0)] }),
      )
      renderPage()

      expect(await modeSwitch()).toHaveAttribute('aria-checked', 'true')
      expect(screen.getByText('Chili')).toBeInTheDocument()
      expect(screen.queryByRole('table')).not.toBeInTheDocument()
    })

    it('keeps the recipe list beside the plan in both modes', async () => {
      mockedGetWeekPlan.mockResolvedValueOnce(planOf()).mockResolvedValue(planOf({ mode: 'list' }))
      mockedSetPlanMode.mockResolvedValue(planOf({ mode: 'list' }))
      const user = userEvent.setup()
      renderPage()

      expect(await screen.findByRole('heading', { name: 'Recipes' })).toBeInTheDocument()
      await user.click(await modeSwitch())
      await waitFor(() => expect(screen.getByRole('switch')).toHaveAttribute('aria-checked', 'true'))
      expect(screen.getByRole('heading', { name: 'Recipes' })).toBeInTheDocument()
    })

    it('tells the recipe list to drag onto the list in a list week', async () => {
      mockedGetWeekPlan.mockResolvedValue(planOf({ mode: 'list' }))
      renderPage()

      await modeSwitch()
      expect(screen.getByText(/Drag a recipe onto the list/)).toBeInTheDocument()
    })

    it('puts the count, the switch and the lock reason in one header above the plan', async () => {
      mockedGetWeekPlan.mockResolvedValue(
        planOf({ modeLocked: true, slots: [{ id: 's1', dayOfWeek: 0, mealType: 'breakfast', slotOrder: 0, recipe: { id: 'r1', title: 'Oatmeal' }, servingsMultiplier: 1 }] }),
      )
      renderPage()

      await modeSwitch()
      expect(screen.getByText('1 recipe')).toBeInTheDocument()
      expect(screen.getByText('This week has recipes.')).toBeInTheDocument()
    })

    it('shows the list view on a phone-sized screen, with a picker button and no recipe sidebar', async () => {
      mockedUseMediaQuery.mockReturnValue(true)
      mockedGetWeekPlan.mockResolvedValue(planOf({ mode: 'list' }))
      renderPage()

      expect(await screen.findByRole('button', { name: '+ Add recipe' })).toBeInTheDocument()
      expect(screen.queryByRole('heading', { name: 'Recipes' })).not.toBeInTheDocument()
    })

    it('adds the ticked recipes through the picker on a phone', async () => {
      const user = userEvent.setup()
      mockedUseMediaQuery.mockReturnValue(true)
      mockedGetWeekPlan.mockResolvedValue(planOf({ mode: 'list', modeLocked: true, slots: [listSlot('s1', 'Chili', 0)] }))
      mockedListRecipes.mockResolvedValue([recipe({ id: 'r9', title: 'Tacos' })])
      mockedAddRecipes.mockResolvedValue([listSlot('s4', 'Tacos', 1)])
      renderPage()

      await user.click(await screen.findByRole('button', { name: '+ Add recipe' }))
      await user.click(await screen.findByRole('button', { name: 'Tacos' }))
      await user.click(screen.getByRole('button', { name: 'Add 1 recipe' }))

      expect(mockedAddRecipes).toHaveBeenCalledWith('p1', { recipeIds: ['r9'], servingsMultiplier: 1 })
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    })

    it('adds several ticked recipes with one request, in the order they were ticked', async () => {
      const user = userEvent.setup()
      mockedUseMediaQuery.mockReturnValue(true)
      mockedGetWeekPlan.mockResolvedValue(planOf({ mode: 'list' }))
      mockedListRecipes.mockResolvedValue([recipe({ id: 'r8', title: 'Chili' }), recipe({ id: 'r9', title: 'Tacos' })])
      mockedAddRecipes.mockResolvedValue([listSlot('s1', 'Tacos', 0), listSlot('s2', 'Chili', 1)])
      renderPage()

      await user.click(await screen.findByRole('button', { name: '+ Add recipe' }))
      await user.click(await screen.findByRole('button', { name: 'Tacos' }))
      await user.click(screen.getByRole('button', { name: 'Chili' }))
      await user.click(screen.getByRole('button', { name: 'Add 2 recipes' }))

      await waitFor(() =>
        expect(mockedAddRecipes).toHaveBeenCalledWith('p1', { recipeIds: ['r9', 'r8'], servingsMultiplier: 1 }),
      )
      expect(mockedAddRecipes).toHaveBeenCalledTimes(1)
    })

    it('switches an empty week to the list straight away', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(planOf())
      mockedSetPlanMode.mockResolvedValue(planOf({ mode: 'list' }))
      renderPage()

      await user.click(await modeSwitch())

      expect(mockedSetPlanMode).toHaveBeenCalledWith('p1', 'list', false)
      await waitFor(() => expect(screen.getByRole('switch')).toHaveAttribute('aria-checked', 'true'))
      expect(screen.queryByRole('table')).not.toBeInTheDocument()
    })

    it('locks the switch for a week that already has recipes', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(
        planOf({
          modeLocked: true, hasGroceryList: false,
          slots: [{ id: 's1', dayOfWeek: 0, mealType: 'breakfast', slotOrder: 0, recipe: { id: 'r1', title: 'Oatmeal' }, servingsMultiplier: 1 }],
        }),
      )
      renderPage()

      const control = await modeSwitch()
      expect(control).toHaveAttribute('aria-disabled', 'true')
      await user.click(control)
      expect(mockedSetPlanMode).not.toHaveBeenCalled()
    })

    it('names the grocery list as the reason for a week with a list but no recipes', async () => {
      mockedGetWeekPlan.mockResolvedValue(planOf({ modeLocked: true, slots: [] }))
      renderPage()

      expect(await modeSwitch()).toHaveAttribute('aria-disabled', 'true')
      expect(screen.getByText('This week has a grocery list built from recipes.')).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Switch to List…' })).toBeInTheDocument()
    })

    it('clears and switches after a confirmation', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(planOf({ modeLocked: true }))
      mockedSetPlanMode.mockResolvedValue(planOf({ mode: 'list' }))
      renderPage()

      await user.click(await screen.findByRole('button', { name: 'Switch to List…' }))
      expect(screen.getByRole('dialog', { name: 'Switch to list planning?' })).toBeInTheDocument()
      expect(mockedSetPlanMode).not.toHaveBeenCalled()
      await user.click(dialogButton('Clear and switch'))

      expect(mockedSetPlanMode).toHaveBeenCalledWith('p1', 'list', true)
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    })

    it('lists only the grocery list as what will be removed when the week has no recipes', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(planOf({ modeLocked: true, slots: [] }))
      renderPage()

      await user.click(await screen.findByRole('button', { name: 'Switch to List…' }))

      const dialog = within(screen.getByRole('dialog'))
      expect(dialog.getByText('Switching will remove:')).toBeInTheDocument()
      const items = dialog.getAllByRole('listitem')
      expect(items.map((item) => item.textContent)).toEqual(['this week’s grocery list, including items you added yourself'])
      expect(dialog.getByText('This cannot be undone.')).toBeInTheDocument()
    })

    it('lists the recipes and the grocery list as what will be removed when the week has recipes', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(
        planOf({
          modeLocked: true, hasGroceryList: false,
          slots: [
            { id: 's1', dayOfWeek: 0, mealType: 'breakfast', slotOrder: 0, recipe: { id: 'r1', title: 'Oatmeal' }, servingsMultiplier: 1 },
            { id: 's2', dayOfWeek: 1, mealType: 'lunch', slotOrder: 0, recipe: { id: 'r2', title: 'Soup' }, servingsMultiplier: 1 },
          ],
        }),
      )
      renderPage()

      await user.click(await screen.findByRole('button', { name: 'Switch to List…' }))

      const items = within(screen.getByRole('dialog')).getAllByRole('listitem')
      expect(items.map((item) => item.textContent)).toEqual(['2 recipes', 'this week’s grocery list, including items you added yourself'])
    })

    it('says a single recipe in the singular', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(
        planOf({
          modeLocked: true, hasGroceryList: false,
          slots: [{ id: 's1', dayOfWeek: 0, mealType: 'breakfast', slotOrder: 0, recipe: { id: 'r1', title: 'Oatmeal' }, servingsMultiplier: 1 }],
        }),
      )
      renderPage()

      await user.click(await screen.findByRole('button', { name: 'Switch to List…' }))

      expect(within(screen.getByRole('dialog')).getAllByRole('listitem')[0]).toHaveTextContent('1 recipe')
    })

    it('does not switch when the confirmation is cancelled', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(planOf({ modeLocked: true }))
      renderPage()

      await user.click(await screen.findByRole('button', { name: 'Switch to List…' }))
      await user.click(dialogButton('Cancel'))

      expect(mockedSetPlanMode).not.toHaveBeenCalled()
    })

    it('shows a message and keeps the week when switching is refused', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(planOf())
      mockedSetPlanMode.mockRejectedValue(new api.ApiError(409, 'plan_not_empty', 'not empty'))
      renderPage()

      await user.click(await modeSwitch())

      expect(await screen.findByText('Someone just added to this week, so it cannot be switched. Clear it to switch.')).toBeInTheDocument()
      expect(screen.getByRole('switch')).toHaveAttribute('aria-checked', 'false')
    })

    it('adds a dragged recipe to a list week', async () => {
      mockedGetWeekPlan.mockResolvedValue(
        planOf({ mode: 'list', modeLocked: true, slots: [listSlot('s1', 'Chili', 0), listSlot('s3', 'Soup', 2)] }),
      )
      mockedAddRecipes.mockResolvedValue([listSlot('s4', 'Tacos', 3)])
      renderPage()

      fireEvent.drop(await screen.findByLabelText('Recipes for the week'), recipeDrag('r9'))

      await waitFor(() =>
        expect(mockedAddRecipes).toHaveBeenCalledWith('p1', { recipeIds: ['r9'], servingsMultiplier: 1 }),
      )
    })

    it('adds the selected recipe to a list week with the Add button', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(planOf({ mode: 'list' }))
      mockedListRecipes.mockResolvedValue([recipe({ id: 'r9', title: 'Tacos' })])
      mockedAddRecipes.mockResolvedValue([listSlot('s4', 'Tacos', 0)])
      renderPage()

      await user.click(await screen.findByRole('button', { name: 'Tacos' }))
      await user.click(await screen.findByRole('button', { name: 'Add Tacos to the list' }))

      expect(mockedAddRecipes).toHaveBeenCalledWith('p1', { recipeIds: ['r9'], servingsMultiplier: 1 })
    })

    it('removes a recipe from a list week', async () => {
      const user = userEvent.setup()
      mockedGetWeekPlan.mockResolvedValue(
        planOf({ mode: 'list', modeLocked: true, slots: [listSlot('s1', 'Chili', 0)] }),
      )
      mockedRemoveSlot.mockResolvedValue(undefined)
      renderPage()

      await user.click(await screen.findByLabelText('Remove Chili'))

      expect(mockedRemoveSlot).toHaveBeenCalledWith('p1', 's1')
    })

    it('drops the cached grocery list and its helper lists when a clear-and-switch deletes the list', async () => {
      const user = userEvent.setup()
      const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
      client.setQueryData(['groceryList', 'p1'], { id: 'l1', items: [] })
      client.setQueryData(['ambiguities', 'l1'], [])
      client.setQueryData(['unitConflicts', 'l1'], [])
      mockedGetWeekPlan.mockResolvedValue(planOf({ modeLocked: true }))
      mockedSetPlanMode.mockResolvedValue(planOf({ mode: 'list' }))
      render(
        <QueryClientProvider client={client}>
          <MemoryRouter>
            <PlannerPage />
          </MemoryRouter>
        </QueryClientProvider>,
      )

      await user.click(await screen.findByRole('button', { name: 'Switch to List…' }))
      await user.click(dialogButton('Clear and switch'))

      await waitFor(() => expect(client.getQueryData(['groceryList', 'p1'])).toBeUndefined())
      expect(client.getQueryData(['ambiguities', 'l1'])).toBeUndefined()
      expect(client.getQueryData(['unitConflicts', 'l1'])).toBeUndefined()
    })

    it('reloads the week when adding to a list week is refused, so a mode change made elsewhere shows up', async () => {
      mockedGetWeekPlan.mockResolvedValueOnce(planOf({ mode: 'list' })).mockResolvedValue(planOf({ mode: 'grid' }))
      mockedAddRecipes.mockRejectedValue(new api.ApiError(400, 'validation_error', 'this week is planned by day'))
      renderPage()

      fireEvent.drop(await screen.findByLabelText('Recipes for the week'), recipeDrag('r9'))

      await waitFor(() => expect(screen.getByRole('switch')).toHaveAttribute('aria-checked', 'false'))
      expect(screen.getByText('Could not add those recipes.')).toBeInTheDocument()
    })

    it('reloads the week when placing a recipe in the grid is refused', async () => {
      mockedGetWeekPlan.mockResolvedValueOnce(planOf()).mockResolvedValue(planOf({ mode: 'list' }))
      mockedAddSlot.mockRejectedValue(new api.ApiError(400, 'validation_error', 'this week is planned as a list'))
      renderPage()

      await modeSwitch()
      const dropTarget = screen.getAllByRole('row')[1].querySelectorAll('td')[0].firstChild as Element
      fireEvent.drop(dropTarget, recipeDrag('r1'))

      await waitFor(() => expect(screen.getByRole('switch')).toHaveAttribute('aria-checked', 'true'))
      expect(screen.getByText('Could not assign that recipe.')).toBeInTheDocument()
    })
  })

  describe('week in the URL', () => {
    function renderPageAt(entry: string) {
      return render(
        <TestQueryProvider>
          <MemoryRouter initialEntries={[entry]}>
            <PlannerPage />
          </MemoryRouter>
        </TestQueryProvider>,
      )
    }

    function planFor(weekStartDate: string): WeeklyPlan {
      return { id: 'p1', weekStartDate, mode: 'grid', modeLocked: false, hasGroceryList: false, slots: [] }
    }

    it('opens the week named in the URL', async () => {
      mockedGetWeekPlan.mockImplementation((weekStart) => Promise.resolve(planFor(weekStart)))
      renderPageAt('/planner?week=2026-11-08')

      await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledWith('2026-11-08'))
      expect(screen.getByText('Week of 2026-11-08')).toBeInTheDocument()
    })

    it('moves to the next week and keeps it in the URL', async () => {
      mockedGetWeekPlan.mockImplementation((weekStart) => Promise.resolve(planFor(weekStart)))
      const user = userEvent.setup()
      renderPageAt('/planner?week=2026-11-08')

      await user.click(screen.getByText(/Next week/))

      await waitFor(() => expect(mockedGetWeekPlan).toHaveBeenCalledWith('2026-11-15'))
      expect(screen.getByText('Week of 2026-11-15')).toBeInTheDocument()
    })

    it('links to the grocery list with the week, so coming back lands on the same week', async () => {
      mockedGetWeekPlan.mockImplementation((weekStart) => Promise.resolve(planFor(weekStart)))
      renderPageAt('/planner?week=2026-11-08')

      expect(await screen.findByRole('link', { name: /Grocery list/ })).toHaveAttribute('href', '/grocery-list/p1?week=2026-11-08')
    })
  })
})
