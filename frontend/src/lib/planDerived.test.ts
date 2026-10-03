import { describe, expect, it } from 'vitest'
import { nextListSlotOrder, planLock, plannedRecipes, recipeCount, slotsFor } from './planDerived'
import type { PlanSlot, WeeklyPlan } from './api'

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

function plan(overrides: Partial<WeeklyPlan> = {}): WeeklyPlan {
  return { id: 'p1', weekStartDate: '2026-09-06', mode: 'grid', modeLocked: false, slots: [], ...overrides }
}

describe('slotsFor', () => {
  it('returns nothing when there is no plan', () => {
    expect(slotsFor(null, 0, 'dinner')).toEqual([])
  })

  it('returns only the slots in that cell, in slot order', () => {
    const p = plan({
      slots: [
        slot({ id: 'b', slotOrder: 1 }),
        slot({ id: 'a', slotOrder: 0 }),
        slot({ id: 'other-day', dayOfWeek: 1 }),
        slot({ id: 'other-meal', mealType: 'lunch' }),
        slot({ id: 'list-slot', dayOfWeek: null, mealType: null }),
      ],
    })

    expect(slotsFor(p, 0, 'dinner').map((s) => s.id)).toEqual(['a', 'b'])
  })
})

describe('plannedRecipes', () => {
  it('returns nothing when there is no plan', () => {
    expect(plannedRecipes(null)).toEqual([])
  })

  it('lists each planned recipe once and skips leftover slots', () => {
    const p = plan({
      slots: [
        slot({ id: 's1', recipe: { id: 'r1', title: 'Chili' } }),
        slot({ id: 's2', recipe: { id: 'r1', title: 'Chili' } }),
        slot({ id: 's3', recipe: { id: 'r2', title: 'Soup' }, isLeftover: true }),
        slot({ id: 's4', recipe: { id: 'r3', title: 'Tacos' } }),
      ],
    })

    expect(plannedRecipes(p)).toEqual([
      { id: 'r1', title: 'Chili' },
      { id: 'r3', title: 'Tacos' },
    ])
  })
})

describe('planLock', () => {
  it('is null when there is no plan or the week is not locked', () => {
    expect(planLock(null)).toBeNull()
    expect(planLock(plan({ modeLocked: false }))).toBeNull()
  })

  it('says recipes when the week has slots', () => {
    expect(planLock(plan({ modeLocked: true, slots: [slot()] }))).toBe('recipes')
  })

  it('says grocery list when the week is locked with no slots', () => {
    expect(planLock(plan({ modeLocked: true, slots: [] }))).toBe('groceryList')
  })
})

describe('recipeCount', () => {
  it('is zero when there is no plan', () => {
    expect(recipeCount(null)).toBe(0)
  })

  it('counts slots but not leftovers', () => {
    const p = plan({ slots: [slot({ id: 'a' }), slot({ id: 'b' }), slot({ id: 'c', isLeftover: true })] })

    expect(recipeCount(p)).toBe(2)
  })
})

describe('nextListSlotOrder', () => {
  it('is zero for an empty or missing plan', () => {
    expect(nextListSlotOrder(null)).toBe(0)
    expect(nextListSlotOrder(plan())).toBe(0)
  })

  it('is one above the highest order, not the count, so a removed middle recipe never reuses an order', () => {
    const p = plan({ slots: [slot({ id: 'a', slotOrder: 0 }), slot({ id: 'c', slotOrder: 2 })] })

    expect(nextListSlotOrder(p)).toBe(3)
  })
})
