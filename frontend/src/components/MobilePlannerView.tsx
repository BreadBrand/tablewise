import { useState } from 'react'
import type { PlanSlot, WeeklyPlan } from '../lib/api'
import { formatDayLabel } from '../lib/week'
import { ServingsInput } from './ServingsInput'
import { BottomSheet } from './BottomSheet'
import { RecipeSearchPicker } from './RecipeSearchPicker'
import { SlotMoveGrid } from './SlotMoveGrid'
import { LeftoversPicker } from './LeftoversPicker'
import type { SelectedRecipe } from './RecipePicker'
import styles from './MobilePlannerView.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']
const DAYS_OF_WEEK = [0, 1, 2, 3, 4, 5, 6]

function slotsFor(plan: WeeklyPlan | null, dayOfWeek: number, mealType: string): PlanSlot[] {
  if (!plan) return []
  return plan.slots
    .filter((s) => s.dayOfWeek === dayOfWeek && s.mealType === mealType)
    .sort((a, b) => a.slotOrder - b.slotOrder)
}

interface OpenSlot {
  dayOfWeek: number
  mealType: string
  kind: 'assign' | 'leftover'
}

interface Props {
  plan: WeeklyPlan | null
  weekStart: string
  onAssign: (dayOfWeek: number, mealType: string, recipeId: string) => void
  onUpdateServings: (slotId: string, multiplier: number) => void
  onRemove: (slotId: string) => void
  // Optional, like PlanSlotCell's: without it there is nothing to do with a
  // Move button, so none is shown.
  onMove?: (slotId: string, dayOfWeek: number, mealType: string) => void
  // Recipes already planned (non-leftover) elsewhere this week, offered as
  // leftovers sources. Optional/defaulted so every existing caller and
  // test, none of which wire leftovers, keeps working unmodified.
  leftoverOptions?: SelectedRecipe[]
  onAssignLeftover?: (dayOfWeek: number, mealType: string, recipeId: string) => void
}

// Mobile/narrow-viewport planner: the desktop 7x4 table doesn't fit a phone
// screen (see PlannerPage), so this replaces it with the week as 7 stacked
// day sections. Assigning a recipe is tap "+ Add" on a slot -> a bottom
// sheet scoped to exactly that slot opens with a search/pick list -> tap a
// recipe to assign it and close the sheet. No drag-and-drop, no separate
// "select a recipe first" step -- each sheet already knows which slot it's
// for. Moving a placed recipe works the same way: tap its Move button, and a
// sheet shows the whole week as a day-by-meal grid to tap a destination in.
// "+ Leftovers" follows the same add-a-recipe shape, but its sheet lists
// only recipes already planned elsewhere this week instead of the full
// library.
export function MobilePlannerView({
  plan,
  weekStart,
  onAssign,
  onUpdateServings,
  onRemove,
  onMove,
  leftoverOptions = [],
  onAssignLeftover = () => {},
}: Props) {
  const [openSlot, setOpenSlot] = useState<OpenSlot | null>(null)
  const [movingSlot, setMovingSlot] = useState<PlanSlot | null>(null)

  function handleMoveTo(dayOfWeek: number, mealType: string) {
    if (!movingSlot || !onMove) return
    onMove(movingSlot.id, dayOfWeek, mealType)
    setMovingSlot(null)
  }

  function handlePick(recipeId: string) {
    if (!openSlot) return
    if (openSlot.kind === 'leftover') {
      onAssignLeftover(openSlot.dayOfWeek, openSlot.mealType, recipeId)
    } else {
      onAssign(openSlot.dayOfWeek, openSlot.mealType, recipeId)
    }
    setOpenSlot(null)
  }

  return (
    <div>
      {DAYS_OF_WEEK.map((dayOfWeek) => (
        <div key={dayOfWeek} className={styles.day}>
          <h2 className={styles.dayLabel}>{formatDayLabel(weekStart, dayOfWeek)}</h2>
          {MEAL_TYPES.map((mealType) => {
            const slots = slotsFor(plan, dayOfWeek, mealType)
            return (
              <div key={mealType} className={styles.meal}>
                <div className={styles.mealLabel}>{mealType}</div>
                {slots.length > 0 && (
                  <div className={styles.slotList}>
                    {slots.map((slot) => (
                      <div key={slot.id} className={styles.slot}>
                        <span className={styles.slotTitle}>
                          {slot.recipe.title}
                          {slot.isLeftover && <span className={styles.leftoverBadge}>Leftovers</span>}
                        </span>
                        {!slot.isLeftover && (
                          <label className={styles.servingsLabel}>
                            &times;
                            <ServingsInput slot={slot} onUpdateServings={onUpdateServings} className={styles.servingsInput} />
                          </label>
                        )}
                        {onMove && (
                          <button
                            type="button"
                            className={styles.moveButton}
                            onClick={() => setMovingSlot(slot)}
                            aria-label={`Move ${slot.recipe.title}`}
                          >
                            Move
                          </button>
                        )}
                        <button
                          type="button"
                          className={styles.removeButton}
                          onClick={() => onRemove(slot.id)}
                          aria-label={`Remove ${slot.recipe.title}`}
                        >
                          &times;
                        </button>
                      </div>
                    ))}
                  </div>
                )}
                <div className={styles.actions}>
                  <button
                    type="button"
                    className={styles.addButton}
                    onClick={() => setOpenSlot({ dayOfWeek, mealType, kind: 'assign' })}
                  >
                    + Add
                  </button>
                  <button
                    type="button"
                    className={styles.leftoverButton}
                    disabled={leftoverOptions.length === 0}
                    onClick={() => setOpenSlot({ dayOfWeek, mealType, kind: 'leftover' })}
                  >
                    + Leftovers
                  </button>
                </div>
              </div>
            )
          })}
        </div>
      ))}

      <BottomSheet
        isOpen={openSlot !== null}
        onClose={() => setOpenSlot(null)}
        title={
          openSlot
            ? openSlot.kind === 'leftover'
              ? `Leftovers for ${formatDayLabel(weekStart, openSlot.dayOfWeek)} – ${openSlot.mealType}`
              : `Add to ${formatDayLabel(weekStart, openSlot.dayOfWeek)} – ${openSlot.mealType}`
            : ''
        }
      >
        {openSlot?.kind === 'leftover' ? (
          <LeftoversPicker options={leftoverOptions} onPick={handlePick} />
        ) : (
          <RecipeSearchPicker onPick={handlePick} />
        )}
      </BottomSheet>

      <BottomSheet
        isOpen={movingSlot !== null}
        onClose={() => setMovingSlot(null)}
        title={movingSlot ? `Move ${movingSlot.recipe.title}` : ''}
      >
        {movingSlot && (
          <SlotMoveGrid
            plan={plan}
            weekStart={weekStart}
            slot={movingSlot}
            days={DAYS_OF_WEEK}
            mealTypes={MEAL_TYPES}
            onPick={handleMoveTo}
          />
        )}
      </BottomSheet>
    </div>
  )
}
