import { useState } from 'react'
import type { PlanSlot, WeeklyPlan } from '../lib/api'
import { formatDayLabel } from '../lib/week'
import { ServingsInput } from './ServingsInput'
import { BottomSheet } from './BottomSheet'
import { RecipeSearchPicker } from './RecipeSearchPicker'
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
}

interface Props {
  plan: WeeklyPlan | null
  weekStart: string
  onAssign: (dayOfWeek: number, mealType: string, recipeId: string) => void
  onUpdateServings: (slotId: string, multiplier: number) => void
  onRemove: (slotId: string) => void
}

// Mobile/narrow-viewport planner: the desktop 7x4 table doesn't fit a phone
// screen (see PlannerPage), so this replaces it with the week as 7 stacked
// day sections. Assigning a recipe is tap "+ Add" on a slot -> a bottom
// sheet scoped to exactly that slot opens with a search/pick list -> tap a
// recipe to assign it and close the sheet. No drag-and-drop, no separate
// "select a recipe first" step -- each sheet already knows which slot it's
// for.
export function MobilePlannerView({ plan, weekStart, onAssign, onUpdateServings, onRemove }: Props) {
  const [openSlot, setOpenSlot] = useState<OpenSlot | null>(null)

  function handlePick(recipeId: string) {
    if (!openSlot) return
    onAssign(openSlot.dayOfWeek, openSlot.mealType, recipeId)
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
                        <span className={styles.slotTitle}>{slot.recipe.title}</span>
                        <label className={styles.servingsLabel}>
                          &times;
                          <ServingsInput slot={slot} onUpdateServings={onUpdateServings} className={styles.servingsInput} />
                        </label>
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
                <button type="button" className={styles.addButton} onClick={() => setOpenSlot({ dayOfWeek, mealType })}>
                  + Add
                </button>
              </div>
            )
          })}
        </div>
      ))}

      <BottomSheet
        isOpen={openSlot !== null}
        onClose={() => setOpenSlot(null)}
        title={openSlot ? `Add to ${formatDayLabel(weekStart, openSlot.dayOfWeek)} – ${openSlot.mealType}` : ''}
      >
        <RecipeSearchPicker onPick={handlePick} />
      </BottomSheet>
    </div>
  )
}
