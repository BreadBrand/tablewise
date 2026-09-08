import { useEffect, useState } from 'react'
import type { PlanSlot } from '../lib/api'
import { RECIPE_DRAG_MIME, type SelectedRecipe } from './RecipePicker'
import styles from './PlanSlotCell.module.css'

interface Props {
  slots: PlanSlot[]
  // Drag-and-drop (below) has no keyboard equivalent, so the Add button is
  // the keyboard-accessible path: pick a recipe in RecipePicker, then
  // activate this cell's Add button to assign it here. Optional so existing
  // callers without keyboard-selection wiring, and every prior test, still
  // work unmodified.
  selectedRecipe?: SelectedRecipe | null
  dayLabel?: string
  mealTypeLabel?: string
  onAssign: (recipeId: string) => void
  onUpdateServings: (slotId: string, multiplier: number) => void
  onRemove: (slotId: string) => void
}

// A plain input wired straight to server-derived data with onChange firing
// an API call per keystroke has a race: while the request (and the parent's
// reload) is in flight, the displayed value doesn't yet reflect what was
// just typed, so fast typing produces garbled values. Buffer edits locally
// and only commit (and re-sync from the prop) on blur.
function ServingsInput({
  slot,
  onUpdateServings,
}: {
  slot: PlanSlot
  onUpdateServings: (slotId: string, multiplier: number) => void
}) {
  const [value, setValue] = useState(String(slot.servingsMultiplier))

  useEffect(() => {
    setValue(String(slot.servingsMultiplier))
  }, [slot.servingsMultiplier])

  function commit() {
    const parsed = parseFloat(value)
    if (!Number.isNaN(parsed) && parsed > 0) {
      onUpdateServings(slot.id, parsed)
    } else {
      setValue(String(slot.servingsMultiplier))
    }
  }

  return (
    <input
      type="number"
      min={0.25}
      step="any"
      value={value}
      onChange={(e) => setValue(e.target.value)}
      onBlur={commit}
      className={styles.servingsInput}
      aria-label={`Servings multiplier for ${slot.recipe.title}`}
    />
  )
}

// A single day/meal-type cell in the planner grid. It's a drop target for
// RecipePicker cards (FR13) and, since plan_slots isn't unique per
// day+mealType, can hold more than one assignment -- which is exactly what
// lets a day's snack cell hold multiple recipes (FR14) without special-
// casing "snack" anywhere in this component.
export function PlanSlotCell({
  slots,
  selectedRecipe = null,
  dayLabel = '',
  mealTypeLabel = '',
  onAssign,
  onUpdateServings,
  onRemove,
}: Props) {
  const [isDragOver, setIsDragOver] = useState(false)
  const target = [dayLabel, mealTypeLabel].filter(Boolean).join(' ')

  return (
    <div
      onDragOver={(e) => {
        if (e.dataTransfer.types.includes(RECIPE_DRAG_MIME)) {
          e.preventDefault()
          setIsDragOver(true)
        }
      }}
      onDragLeave={() => setIsDragOver(false)}
      onDrop={(e) => {
        e.preventDefault()
        setIsDragOver(false)
        const recipeId = e.dataTransfer.getData(RECIPE_DRAG_MIME)
        if (recipeId) onAssign(recipeId)
      }}
      className={`${styles.cell} ${isDragOver ? styles.cellDragOver : ''}`}
    >
      {slots.map((slot) => (
        <div key={slot.id} className={styles.slot}>
          <div className={styles.slotTitle}>{slot.recipe.title}</div>
          <div className={styles.slotControls}>
            <label className={styles.servingsLabel}>
              &times;
              <ServingsInput slot={slot} onUpdateServings={onUpdateServings} />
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
        </div>
      ))}
      <button
        type="button"
        className={styles.addButton}
        disabled={!selectedRecipe}
        onClick={() => selectedRecipe && onAssign(selectedRecipe.id)}
        aria-label={selectedRecipe ? `Add ${selectedRecipe.title} to ${target}` : `Select a recipe to add to ${target}`}
      >
        + Add
      </button>
    </div>
  )
}
