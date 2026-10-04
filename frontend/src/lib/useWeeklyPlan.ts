import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from './api'
import { slotsFor } from './planDerived'

export const weeklyPlanKey = (weekStart: string) => ['weeklyPlan', weekStart] as const

export interface Callbacks {
  onSuccess?: () => void
  onSettled?: () => void
}

export function useWeeklyPlan(weekStart: string) {
  const queryClient = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const { data: plan = null, isLoading } = useQuery({
    queryKey: weeklyPlanKey(weekStart),
    queryFn: () => api.getWeekPlan(weekStart),
  })

  function reload() {
    queryClient.invalidateQueries({ queryKey: weeklyPlanKey(weekStart) })
  }

  function reloadAfterSuccess() {
    setError(null)
    reload()
  }

  function failAndReload(message: string) {
    setError(message)
    reload()
  }

  function loadedPlan(): api.WeeklyPlan {
    if (!plan) throw new Error('no plan loaded')
    return plan
  }

  const assignMutation = useMutation({
    mutationFn: (vars: { dayOfWeek: number; mealType: string; recipeId: string }) => {
      const current = loadedPlan()
      return api.addSlot(current.id, {
        dayOfWeek: vars.dayOfWeek,
        mealType: vars.mealType,
        slotOrder: slotsFor(current, vars.dayOfWeek, vars.mealType).length,
        recipeId: vars.recipeId,
        servingsMultiplier: 1,
      })
    },
    onSuccess: reloadAfterSuccess,
    onError: () => failAndReload('Could not assign that recipe.'),
  })

  const assignLeftoverMutation = useMutation({
    mutationFn: (vars: { dayOfWeek: number; mealType: string; recipeId: string }) => {
      const current = loadedPlan()
      return api.addSlot(current.id, {
        dayOfWeek: vars.dayOfWeek,
        mealType: vars.mealType,
        slotOrder: slotsFor(current, vars.dayOfWeek, vars.mealType).length,
        recipeId: vars.recipeId,
        servingsMultiplier: 1,
        isLeftover: true,
      })
    },
    onSuccess: reloadAfterSuccess,
    onError: () => failAndReload('Could not assign that leftover.'),
  })

  const addRecipesToListMutation = useMutation({
    mutationFn: (recipeIds: string[]) =>
      api.addRecipes(loadedPlan().id, { recipeIds, servingsMultiplier: 1 }),
    onSuccess: (added) => {
      setError(null)
      queryClient.setQueryData<api.WeeklyPlan>(weeklyPlanKey(weekStart), (current) =>
        current ? { ...current, modeLocked: true, slots: [...current.slots, ...added] } : current,
      )
    },
    onError: () => failAndReload('Could not add those recipes.'),
  })

  const updateServingsMutation = useMutation({
    mutationFn: (vars: { slotId: string; multiplier: number }) =>
      api.updateSlotServings(loadedPlan().id, vars.slotId, vars.multiplier),
    onSuccess: reloadAfterSuccess,
    onError: () => setError('Could not update servings for that slot.'),
  })

  const removeMutation = useMutation({
    mutationFn: (slotId: string) => api.removeSlot(loadedPlan().id, slotId),
    onSuccess: reloadAfterSuccess,
    onError: () => setError('Could not remove that slot.'),
  })

  const moveMutation = useMutation({
    mutationFn: (vars: { slotId: string; dayOfWeek: number; mealType: string }) => {
      const current = loadedPlan()
      const slotOrder = slotsFor(current, vars.dayOfWeek, vars.mealType).length
      return api.moveSlot(current.id, vars.slotId, vars.dayOfWeek, vars.mealType, slotOrder)
    },
    onSuccess: reloadAfterSuccess,
    onError: () => setError('Could not move that recipe.'),
  })

  const resetMutation = useMutation({
    mutationFn: () => api.resetWeek(loadedPlan().id),
    onSuccess: reloadAfterSuccess,
    onError: () => setError('Could not reset this week’s plan.'),
  })

  const setModeMutation = useMutation({
    mutationFn: (vars: { mode: api.PlanMode; clear: boolean }) => api.setPlanMode(loadedPlan().id, vars.mode, vars.clear),
    onSuccess: (updated) => {
      setError(null)
      queryClient.setQueryData(weeklyPlanKey(weekStart), updated)
      const deletedListId = queryClient.getQueryData<api.GroceryList>(['groceryList', updated.id])?.id
      queryClient.removeQueries({ queryKey: ['groceryList', updated.id] })
      if (deletedListId) {
        queryClient.removeQueries({ queryKey: ['ambiguities', deletedListId] })
        queryClient.removeQueries({ queryKey: ['unitConflicts', deletedListId] })
      }
    },
    onError: (err) =>
      failAndReload(
        err instanceof api.ApiError && err.status === 409
          ? 'Someone just added to this week, so it cannot be switched. Clear it to switch.'
          : 'Could not change how this week is planned.',
      ),
  })

  return {
    plan,
    isLoading,
    error,
    assign: (dayOfWeek: number, mealType: string, recipeId: string, callbacks?: Callbacks) =>
      assignMutation.mutate({ dayOfWeek, mealType, recipeId }, callbacks),
    assignLeftover: (dayOfWeek: number, mealType: string, recipeId: string) =>
      assignLeftoverMutation.mutate({ dayOfWeek, mealType, recipeId }),
    addRecipesToList: (recipeIds: string[], callbacks?: Callbacks) =>
      addRecipesToListMutation.mutate(recipeIds, callbacks),
    updateServings: (slotId: string, multiplier: number) => updateServingsMutation.mutate({ slotId, multiplier }),
    remove: (slotId: string) => removeMutation.mutate(slotId),
    move: (slotId: string, dayOfWeek: number, mealType: string, callbacks?: Callbacks) =>
      moveMutation.mutate({ slotId, dayOfWeek, mealType }, callbacks),
    reset: () => resetMutation.mutate(),
    setMode: (mode: api.PlanMode, clear: boolean, callbacks?: Callbacks) =>
      setModeMutation.mutate({ mode, clear }, callbacks),
  }
}
