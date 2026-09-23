import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../lib/api'
import { addWeeks, DAY_NAMES, todayWeekStart } from '../lib/week'
import { RecipePicker, type SelectedRecipe } from '../components/RecipePicker'
import { PlanSlotCell } from '../components/PlanSlotCell'
import { MobilePlannerView } from '../components/MobilePlannerView'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { useMediaQuery } from '../lib/useMediaQuery'
import { liveSync } from '../lib/liveSync'
import styles from './PlannerPage.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

function slotsFor(plan: api.WeeklyPlan | null, dayOfWeek: number, mealType: string): api.PlanSlot[] {
  if (!plan) return []
  return plan.slots
    .filter((s) => s.dayOfWeek === dayOfWeek && s.mealType === mealType)
    .sort((a, b) => a.slotOrder - b.slotOrder)
}

// Recipes already planned (non-leftover) somewhere in the current week,
// deduplicated by recipe id -- offered as the leftovers-source list.
// Excludes leftovers themselves so a leftovers slot can never itself be
// picked as the source of another leftovers slot.
function distinctPlannedRecipes(plan: api.WeeklyPlan | null): SelectedRecipe[] {
  if (!plan) return []
  const seen = new Map<string, SelectedRecipe>()
  for (const slot of plan.slots) {
    if (slot.isLeftover) continue
    if (!seen.has(slot.recipe.id)) {
      seen.set(slot.recipe.id, { id: slot.recipe.id, title: slot.recipe.title })
    }
  }
  return [...seen.values()]
}

// FR12/FR17: a 7-day x meal-type grid for one week at a time, with prev/next
// navigation so past and future weeks are reachable, not just the current
// one.
export function PlannerPage() {
  const isMobile = useMediaQuery('(max-width: 768px)')
  const [weekStart, setWeekStart] = useState(todayWeekStart)
  const [error, setError] = useState<string | null>(null)
  const [confirmingReset, setConfirmingReset] = useState(false)
  // Drag-and-drop (native HTML5 DnD) has no keyboard equivalent, so a
  // selected recipe here + a PlanSlotCell's Add button is the
  // keyboard-accessible alternative path for FR13.
  const [selectedRecipe, setSelectedRecipe] = useState<SelectedRecipe | null>(null)

  const queryClient = useQueryClient()
  const { data: plan = null } = useQuery({
    queryKey: ['weeklyPlan', weekStart],
    queryFn: () => api.getWeekPlan(weekStart),
  })

  function invalidatePlan() {
    // Every mutation below succeeds through here, so this is also where a
    // previously-shown error gets cleared -- otherwise a stale error from
    // one failed action lingers on screen after a later, unrelated one
    // succeeds.
    setError(null)
    queryClient.invalidateQueries({ queryKey: ['weeklyPlan', weekStart] })
  }

  const assignMutation = useMutation({
    mutationFn: (vars: { dayOfWeek: number; mealType: string; recipeId: string }) => {
      if (!plan) throw new Error('no plan loaded')
      const slotOrder = slotsFor(plan, vars.dayOfWeek, vars.mealType).length
      return api.addSlot(plan.id, {
        dayOfWeek: vars.dayOfWeek,
        mealType: vars.mealType,
        slotOrder,
        recipeId: vars.recipeId,
        servingsMultiplier: 1,
      })
    },
    onSuccess: () => {
      setSelectedRecipe(null)
      invalidatePlan()
    },
    onError: () => setError('Could not assign that recipe.'),
  })

  const updateServingsMutation = useMutation({
    mutationFn: (vars: { slotId: string; multiplier: number }) => {
      if (!plan) throw new Error('no plan loaded')
      return api.updateSlotServings(plan.id, vars.slotId, vars.multiplier)
    },
    onSuccess: invalidatePlan,
    onError: () => setError('Could not update servings for that slot.'),
  })

  const removeMutation = useMutation({
    mutationFn: (slotId: string) => {
      if (!plan) throw new Error('no plan loaded')
      return api.removeSlot(plan.id, slotId)
    },
    onSuccess: invalidatePlan,
    onError: () => setError('Could not remove that slot.'),
  })

  const moveMutation = useMutation({
    mutationFn: (vars: { slotId: string; dayOfWeek: number; mealType: string }) => {
      if (!plan) throw new Error('no plan loaded')
      const slotOrder = slotsFor(plan, vars.dayOfWeek, vars.mealType).length
      return api.moveSlot(plan.id, vars.slotId, vars.dayOfWeek, vars.mealType, slotOrder)
    },
    onSuccess: invalidatePlan,
    onError: () => setError('Could not move that recipe.'),
  })

  const resetWeekMutation = useMutation({
    mutationFn: () => {
      if (!plan) throw new Error('no plan loaded')
      return api.resetWeek(plan.id)
    },
    onSuccess: invalidatePlan,
    onError: () => setError('Could not reset this week’s plan.'),
  })

  function handleAssign(dayOfWeek: number, mealType: string, recipeId: string) {
    assignMutation.mutate({ dayOfWeek, mealType, recipeId })
  }

  async function handleAssignLeftover(dayOfWeek: number, mealType: string, recipeId: string) {
    if (!plan) return
    const slotOrder = slotsFor(plan, dayOfWeek, mealType).length
    try {
      await api.addSlot(plan.id, { dayOfWeek, mealType, slotOrder, recipeId, servingsMultiplier: 1, isLeftover: true })
      invalidatePlan()
    } catch {
      setError('Could not assign that leftover.')
    }
  }

  function handleUpdateServings(slotId: string, multiplier: number) {
    updateServingsMutation.mutate({ slotId, multiplier })
  }

  function handleRemove(slotId: string) {
    removeMutation.mutate(slotId)
  }

  function handleMove(slotId: string, dayOfWeek: number, mealType: string) {
    moveMutation.mutate({ slotId, dayOfWeek, mealType })
  }

  // The phone's move sheet can put the recipe well out of view, so the move is
  // confirmed with a toast, but only once the server has accepted it.
  function handleMobileMove(slotId: string, dayOfWeek: number, mealType: string) {
    const title = plan?.slots.find((s) => s.id === slotId)?.recipe.title ?? 'Recipe'
    moveMutation.mutate(
      { slotId, dayOfWeek, mealType },
      { onSuccess: () => liveSync.showToast(`Moved ${title} to ${DAY_NAMES[dayOfWeek].slice(0, 3)} ${mealType}`) },
    )
  }

  function handleResetWeek() {
    if (!plan || plan.slots.length === 0) return
    setConfirmingReset(true)
  }

  function handleConfirmReset() {
    setConfirmingReset(false)
    resetWeekMutation.mutate()
  }

  const leftoverOptions = distinctPlannedRecipes(plan)

  return (
    <div className={styles.page}>
      <h1>Weekly Planner</h1>
      <div className={styles.toolbar}>
        <button type="button" className="secondary" onClick={() => setWeekStart((w) => addWeeks(w, -1))}>
          &larr; Previous week
        </button>
        <strong className={styles.weekLabel}>Week of {weekStart}</strong>
        <button type="button" className="secondary" onClick={() => setWeekStart((w) => addWeeks(w, 1))}>
          Next week &rarr;
        </button>
        {plan && (
          <Link to={`/grocery-list/${plan.id}`} className={styles.groceryLink}>
            Grocery list &rarr;
          </Link>
        )}
        {plan && plan.slots.length > 0 && (
          <button type="button" className={`secondary ${styles.resetButton}`} onClick={handleResetWeek}>
            Reset plan
          </button>
        )}
      </div>

      {error && <p className="error-text">{error}</p>}

      {isMobile ? (
        <MobilePlannerView
          plan={plan}
          weekStart={weekStart}
          onAssign={handleAssign}
          onUpdateServings={handleUpdateServings}
          onRemove={handleRemove}
          onMove={handleMobileMove}
          leftoverOptions={leftoverOptions}
          onAssignLeftover={handleAssignLeftover}
        />
      ) : (
        <>
          {selectedRecipe && (
            <p className={styles.selectionBar}>
              Selected &ldquo;{selectedRecipe.title}&rdquo; &mdash; activate a slot&rsquo;s Add button to place it.{' '}
              <button type="button" className="secondary" onClick={() => setSelectedRecipe(null)}>
                Cancel
              </button>
            </p>
          )}

          <div className={styles.layout}>
            <RecipePicker selectedRecipeId={selectedRecipe?.id ?? null} onSelect={setSelectedRecipe} />

            <div className={styles.tableWrap}>
              <table className={styles.table}>
                <thead>
                  <tr>
                    <th></th>
                    {DAY_NAMES.map((name) => (
                      <th key={name}>{name}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {MEAL_TYPES.map((mealType) => (
                    <tr key={mealType}>
                      <th>{mealType}</th>
                      {DAY_NAMES.map((dayName, dayOfWeek) => (
                        <td key={dayOfWeek}>
                          <PlanSlotCell
                            slots={slotsFor(plan, dayOfWeek, mealType)}
                            selectedRecipe={selectedRecipe}
                            dayLabel={dayName}
                            mealTypeLabel={mealType}
                            onAssign={(recipeId) => handleAssign(dayOfWeek, mealType, recipeId)}
                            onUpdateServings={handleUpdateServings}
                            onRemove={handleRemove}
                            onMove={(slotId) => handleMove(slotId, dayOfWeek, mealType)}
                            leftoverOptions={leftoverOptions}
                            onAssignLeftover={(recipeId) => handleAssignLeftover(dayOfWeek, mealType, recipeId)}
                          />
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </>
      )}

      <ConfirmDialog
        isOpen={confirmingReset}
        title="Clear this week’s plan?"
        message="This removes every recipe from the week. This cannot be undone."
        confirmLabel="Clear plan"
        onConfirm={handleConfirmReset}
        onCancel={() => setConfirmingReset(false)}
      />
    </div>
  )
}
