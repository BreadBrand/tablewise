import { useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../lib/api'
import { nextListSlotOrder, planLock, plannedRecipes, recipeCount as countRecipes, slotsFor } from '../lib/planDerived'
import { addWeeks, DAY_NAMES } from '../lib/week'
import { useWeekParam } from '../lib/useWeekParam'
import { RecipePicker, type SelectedRecipe } from '../components/RecipePicker'
import { PlanSlotCell } from '../components/PlanSlotCell'
import { MobilePlannerView } from '../components/MobilePlannerView'
import { PlannerListView } from '../components/PlannerListView'
import { PlannerPanel } from '../components/PlannerPanel'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { useMediaQuery } from '../lib/useMediaQuery'
import { liveSync } from '../lib/liveSync'
import styles from './PlannerPage.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

const LIST_HINT = 'Drag a recipe onto the list to add it, or select one and use the Add button.'

export function PlannerPage() {
  const isMobile = useMediaQuery('(max-width: 768px)')
  const [weekStart, setWeekStart] = useWeekParam()
  const [error, setError] = useState<string | null>(null)
  const [confirmingReset, setConfirmingReset] = useState(false)
  const [selectedRecipe, setSelectedRecipe] = useState<SelectedRecipe | null>(null)
  const [switchTarget, setSwitchTarget] = useState<api.PlanMode | null>(null)

  const queryClient = useQueryClient()
  const { data: plan = null } = useQuery({
    queryKey: ['weeklyPlan', weekStart],
    queryFn: () => api.getWeekPlan(weekStart),
  })

  function invalidatePlan() {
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
    onError: () => {
      setError('Could not assign that recipe.')
      queryClient.invalidateQueries({ queryKey: ['weeklyPlan', weekStart] })
    },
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

  const setModeMutation = useMutation({
    mutationFn: (vars: { mode: api.PlanMode; clear: boolean }) => {
      if (!plan) throw new Error('no plan loaded')
      return api.setPlanMode(plan.id, vars.mode, vars.clear)
    },
    onSuccess: (updated) => {
      setSwitchTarget(null)
      setError(null)
      queryClient.setQueryData(['weeklyPlan', weekStart], updated)
      const deletedListId = queryClient.getQueryData<api.GroceryList>(['groceryList', updated.id])?.id
      queryClient.removeQueries({ queryKey: ['groceryList', updated.id] })
      if (deletedListId) {
        queryClient.removeQueries({ queryKey: ['ambiguities', deletedListId] })
        queryClient.removeQueries({ queryKey: ['unitConflicts', deletedListId] })
      }
    },
    onError: (err) => {
      setSwitchTarget(null)
      queryClient.invalidateQueries({ queryKey: ['weeklyPlan', weekStart] })
      setError(
        err instanceof api.ApiError && err.status === 409
          ? 'Someone just added to this week, so it cannot be switched. Clear it to switch.'
          : 'Could not change how this week is planned.',
      )
    },
  })

  const addToListMutation = useMutation({
    mutationFn: (recipeId: string) => {
      if (!plan) throw new Error('no plan loaded')
      const slotOrder = nextListSlotOrder(plan)
      return api.addSlot(plan.id, { slotOrder, recipeId, servingsMultiplier: 1 })
    },
    onSuccess: invalidatePlan,
    onError: () => {
      setError('Could not add that recipe.')
      queryClient.invalidateQueries({ queryKey: ['weeklyPlan', weekStart] })
    },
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

  const mode = plan?.mode ?? 'grid'
  const lock = planLock(plan)
  const recipeCount = countRecipes(plan)

  function handleConfirmSwitch() {
    if (switchTarget) setModeMutation.mutate({ mode: switchTarget, clear: true })
  }

  const leftoverOptions = plannedRecipes(plan)

  const gridTable = (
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
  )

  const listView = (
    <PlannerListView
      plan={plan}
      selectedRecipe={isMobile ? null : selectedRecipe}
      showPickerButton={isMobile}
      onAdd={(recipeId) => addToListMutation.mutate(recipeId)}
      onUpdateServings={handleUpdateServings}
      onRemove={handleRemove}
    />
  )

  function renderPanel(children: ReactNode) {
    if (!plan) return null
    return (
      <PlannerPanel
        mode={mode}
        lock={lock}
        recipeCount={recipeCount}
        onChange={(next) => setModeMutation.mutate({ mode: next, clear: false })}
        onRequestClearAndSwitch={setSwitchTarget}
      >
        {children}
      </PlannerPanel>
    )
  }

  return (
    <div className={styles.page}>
      <h1>Weekly Planner</h1>
      <div className={styles.toolbar}>
        <button type="button" className="secondary" onClick={() => setWeekStart(addWeeks(weekStart, -1))}>
          &larr; Previous week
        </button>
        <strong className={styles.weekLabel}>Week of {weekStart}</strong>
        <button type="button" className="secondary" onClick={() => setWeekStart(addWeeks(weekStart, 1))}>
          Next week &rarr;
        </button>
        {plan && (
          <Link to={`/grocery-list/${plan.id}?week=${plan.weekStartDate}`} className={styles.groceryLink}>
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
        renderPanel(
          mode === 'list' ? (
            listView
          ) : (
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
          ),
        )
      ) : (
        <>
          {selectedRecipe && (
            <p className={styles.selectionBar}>
              {mode === 'list' ? (
                <>Selected &ldquo;{selectedRecipe.title}&rdquo; &mdash; drag it onto the list, or use the Add button.</>
              ) : (
                <>Selected &ldquo;{selectedRecipe.title}&rdquo; &mdash; activate a slot&rsquo;s Add button to place it.</>
              )}{' '}
              <button type="button" className="secondary" onClick={() => setSelectedRecipe(null)}>
                Cancel
              </button>
            </p>
          )}

          <div className={styles.layout}>
            <RecipePicker
              selectedRecipeId={selectedRecipe?.id ?? null}
              onSelect={setSelectedRecipe}
              hint={mode === 'list' ? LIST_HINT : undefined}
            />
            {renderPanel(mode === 'list' ? listView : gridTable)}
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

      <ConfirmDialog
        isOpen={switchTarget !== null}
        title={`Switch to ${switchTarget ?? ''} planning?`}
        message={
          lock === 'groceryList'
            ? 'This deletes this week’s grocery list. This cannot be undone.'
            : 'This removes every recipe from the week and deletes its grocery list. This cannot be undone.'
        }
        confirmLabel="Clear and switch"
        onConfirm={handleConfirmSwitch}
        onCancel={() => setSwitchTarget(null)}
      />
    </div>
  )
}
