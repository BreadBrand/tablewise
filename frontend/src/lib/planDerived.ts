import type { PlanSlot, WeeklyPlan } from './api'

export type PlanLock = 'recipes' | 'groceryList' | null

export interface PlannedRecipe {
  id: string
  title: string
}

export function slotsFor(plan: WeeklyPlan | null, dayOfWeek: number, mealType: string): PlanSlot[] {
  if (!plan) return []
  return plan.slots
    .filter((s) => s.dayOfWeek === dayOfWeek && s.mealType === mealType)
    .sort((a, b) => a.slotOrder - b.slotOrder)
}

export function plannedRecipes(plan: WeeklyPlan | null): PlannedRecipe[] {
  if (!plan) return []
  const seen = new Map<string, PlannedRecipe>()
  for (const slot of plan.slots) {
    if (slot.isLeftover) continue
    if (!seen.has(slot.recipe.id)) {
      seen.set(slot.recipe.id, { id: slot.recipe.id, title: slot.recipe.title })
    }
  }
  return [...seen.values()]
}

export function planLock(plan: WeeklyPlan | null): PlanLock {
  if (!plan?.modeLocked) return null
  return plan.slots.length > 0 ? 'recipes' : 'groceryList'
}

export function recipeCount(plan: WeeklyPlan | null): number {
  return plan ? plan.slots.filter((s) => !s.isLeftover).length : 0
}

export function nextListSlotOrder(plan: WeeklyPlan | null): number {
  if (!plan) return 0
  return plan.slots.reduce((highest, slot) => Math.max(highest, slot.slotOrder), -1) + 1
}
