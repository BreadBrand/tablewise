import { useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import * as api from '../lib/api'
import { planLock, plannedRecipes, recipeCount as countRecipes, slotsFor } from '../lib/planDerived'
import { addWeeks, DAY_NAMES } from '../lib/week'
import { useWeekParam } from '../lib/useWeekParam'
import { useWeeklyPlan } from '../lib/useWeeklyPlan'
import { RecipePicker, type SelectedRecipe } from '../components/RecipePicker'
import { PlanSlotCell } from '../components/PlanSlotCell'
import { MobilePlannerView } from '../components/MobilePlannerView'
import { PlannerListView } from '../components/PlannerListView'
import { PlannerPanel } from '../components/PlannerPanel'
import { FlameLoader } from '../components/FlameLoader'
import { ArrowLeftIcon, ArrowRightIcon } from '../components/Icon'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { useMediaQuery } from '../lib/useMediaQuery'
import { liveSync } from '../lib/liveSync'
import styles from './PlannerPage.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

const LIST_HINT = 'Drag a recipe onto the list to add it, or select one and use the Add button.'

export function PlannerPage() {
  const isMobile = useMediaQuery('(max-width: 768px)')
  const [weekStart, setWeekStart] = useWeekParam()
  const [confirmingReset, setConfirmingReset] = useState(false)
  const [selectedRecipe, setSelectedRecipe] = useState<SelectedRecipe | null>(null)
  const [switchTarget, setSwitchTarget] = useState<api.PlanMode | null>(null)

  const { plan, isLoading, error, assign, assignLeftover, addRecipesToList, updateServings, remove, move, reset, setMode } =
    useWeeklyPlan(weekStart)

  function handleAssign(dayOfWeek: number, mealType: string, recipeId: string) {
    assign(dayOfWeek, mealType, recipeId, { onSuccess: () => setSelectedRecipe(null) })
  }

  function handleMobileMove(slotId: string, dayOfWeek: number, mealType: string) {
    const title = plan?.slots.find((s) => s.id === slotId)?.recipe.title ?? 'Recipe'
    move(slotId, dayOfWeek, mealType, {
      onSuccess: () => liveSync.showToast(`Moved ${title} to ${DAY_NAMES[dayOfWeek].slice(0, 3)} ${mealType}`),
    })
  }

  function handleResetWeek() {
    if (!plan || plan.slots.length === 0) return
    setConfirmingReset(true)
  }

  function handleConfirmReset() {
    setConfirmingReset(false)
    reset()
  }

  const mode = plan?.mode ?? 'grid'
  const lock = planLock(plan)
  const recipeCount = countRecipes(plan)

  function handleConfirmSwitch() {
    if (switchTarget) setMode(switchTarget, true, { onSettled: () => setSwitchTarget(null) })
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
                  onUpdateServings={updateServings}
                  onRemove={remove}
                  onMove={(slotId) => move(slotId, dayOfWeek, mealType)}
                  leftoverOptions={leftoverOptions}
                  onAssignLeftover={(recipeId) => assignLeftover(dayOfWeek, mealType, recipeId)}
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
      onAdd={addRecipesToList}
      onUpdateServings={updateServings}
      onRemove={remove}
    />
  )

  function renderPanel(children: ReactNode) {
    if (isLoading) return <FlameLoader />
    if (!plan) return null
    return (
      <PlannerPanel
        mode={mode}
        lock={lock}
        recipeCount={recipeCount}
        onChange={(next) => setMode(next, false)}
        onRequestClearAndSwitch={setSwitchTarget}
      >
        {children}
      </PlannerPanel>
    )
  }

  const plannedCount = plan?.slots.length ?? 0
  const switchMessage = (
    <>
      <p>Switching will remove:</p>
      <ul>
        {plannedCount > 0 && <li>{`${plannedCount} ${plannedCount === 1 ? 'recipe' : 'recipes'}`}</li>}
        <li>this week’s grocery list, including items you added yourself</li>
      </ul>
      <p>This cannot be undone.</p>
    </>
  )

  return (
    <div className={styles.page}>
      <h1>Weekly Planner</h1>
      <div className={styles.toolbar}>
        <button type="button" className={`secondary ${styles.weekButton}`} onClick={() => setWeekStart(addWeeks(weekStart, -1))}>
          <ArrowLeftIcon /> <span className={styles.weekButtonLabel}>Previous week</span>
        </button>
        <strong className={styles.weekLabel}>Week of {weekStart}</strong>
        <button type="button" className={`secondary ${styles.weekButton}`} onClick={() => setWeekStart(addWeeks(weekStart, 1))}>
          <span className={styles.weekButtonLabel}>Next week</span> <ArrowRightIcon />
        </button>
        {plan && (
          <Link to={`/grocery-list/${plan.id}?week=${plan.weekStartDate}`} className={styles.groceryLink}>
            Grocery list <ArrowRightIcon />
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
              onUpdateServings={updateServings}
              onRemove={remove}
              onMove={handleMobileMove}
              leftoverOptions={leftoverOptions}
              onAssignLeftover={assignLeftover}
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
        message={switchMessage}
        confirmLabel="Clear and switch"
        onConfirm={handleConfirmSwitch}
        onCancel={() => setSwitchTarget(null)}
      />
    </div>
  )
}
