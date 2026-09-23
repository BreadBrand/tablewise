import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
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
    updateSlotServings: vi.fn(),
    removeSlot: vi.fn(),
    resetWeek: vi.fn(),
    moveSlot: vi.fn(),
    listRecipes: vi.fn(),
  }
})

vi.mock('../lib/useMediaQuery', () => ({ useMediaQuery: vi.fn().mockReturnValue(false) }))

const mockedGetWeekPlan = vi.mocked(api.getWeekPlan)
const mockedAddSlot = vi.mocked(api.addSlot)
const mockedRemoveSlot = vi.mocked(api.removeSlot)
const mockedResetWeek = vi.mocked(api.resetWeek)
const mockedMoveSlot = vi.mocked(api.moveSlot)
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
  return { id: 'p1', weekStartDate, slots: [] }
}

describe('PlannerPage', () => {
  beforeEach(() => {
    mockedGetWeekPlan.mockReset()
    mockedAddSlot.mockReset()
    mockedRemoveSlot.mockReset()
    mockedResetWeek.mockReset()
    mockedMoveSlot.mockReset()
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

  it('dropping a recipe on a grid cell assigns it and reloads the plan (FR13)', async () => {
    mockedGetWeekPlan
      .mockResolvedValueOnce(emptyPlan('2026-09-06'))
      .mockResolvedValueOnce({
        id: 'p1',
        weekStartDate: '2026-09-06',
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

    // First row is the header, second is "breakfast"; first data cell is Sunday.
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
      weekStartDate: '2026-09-06',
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

    // Row 3 is "dinner" (breakfast, lunch, dinner, snack); Monday is the
    // second data cell.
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
        weekStartDate: '2026-09-06',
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
      weekStartDate: '2026-09-06',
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

    // Rows: header(0), breakfast(1), lunch(2). Columns: Sunday(0), Monday(1).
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
      weekStartDate: '2026-09-06',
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
      weekStartDate: '2026-09-06',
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
      weekStartDate: '2026-09-06',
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
      weekStartDate: '2026-09-06',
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
      weekStartDate: '2026-09-06',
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
      weekStartDate: '2026-09-06',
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
      weekStartDate: '2026-09-06',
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
    // PlannerPage derives its default week from the real system clock
    // (see lib/week.ts's todayWeekStart), so pin only Date -- leaving real
    // timers in place keeps Testing Library's async findBy* polling
    // working -- to a known Sunday, and assert against a label computed by
    // the same formatDayLabel the component uses, rather than a string
    // that silently goes stale as real time passes the hardcoded week.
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
    // Same clock pinning as the mobile-view test above: the default week comes
    // from the real clock, so fix it to a known Sunday.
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

      // Appended to the end of an empty cell, like the desktop drag.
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
})
