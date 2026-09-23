import { useState } from 'react'
import type { PlanSlot } from '../lib/api'
import { RECIPE_DRAG_MIME, type SelectedRecipe } from './RecipePicker'
import { ServingsInput } from './ServingsInput'
import { LeftoversPicker } from './LeftoversPicker'
import styles from './PlanSlotCell.module.css'

// Drag payload for relocating an already-placed slot -- distinct from
// RECIPE_DRAG_MIME (a fresh assignment from the picker) so a cell's onDrop
// can tell "move me here" apart from "assign a new recipe here" and call
// the right callback (onMove vs onAssign) without inspecting drag state.
export const SLOT_DRAG_MIME = 'application/x-tablewise-slot-id'

interface Props {
  slots: PlanSlot[]
  // Drag-and-drop (below) has no keyboard equivalent, so the Add button is
  // the keyboard-accessible path: pick a recipe in RecipePicker, then
  // activate this cell's Add button to assign it here. The button only
  // renders once a recipe is selected -- a disabled-but-visible button here
  // was never actually Tab-reachable anyway (disabled elements are skipped
  // in the tab order), so hiding it until it's usable costs nothing for
  // keyboard users while it stops every empty cell in the grid from showing
  // a "not-allowed" cursor to a mouse user who hasn't selected anything yet.
  selectedRecipe?: SelectedRecipe | null
  dayLabel?: string
  mealTypeLabel?: string
  onAssign: (recipeId: string) => void
  onUpdateServings: (slotId: string, multiplier: number) => void
  onRemove: (slotId: string) => void
  // Optional so existing callers/tests without move wiring still work
  // unmodified -- a cell simply won't accept a slot-drag until this is
  // passed.
  onMove?: (slotId: string) => void
  // Recipes already planned (non-leftover) elsewhere this week, offered as
  // leftovers sources. Optional/defaulted so every existing caller and
  // test, none of which wire leftovers, keeps working unmodified.
  leftoverOptions?: SelectedRecipe[]
  onAssignLeftover?: (recipeId: string) => void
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
  onMove,
  leftoverOptions = [],
  onAssignLeftover = () => {},
}: Props) {
  const [isDragOver, setIsDragOver] = useState(false)
  const [showLeftoverPicker, setShowLeftoverPicker] = useState(false)
  const target = [dayLabel, mealTypeLabel].filter(Boolean).join(' ')

  return (
    <div
      onDragOver={(e) => {
        if (e.dataTransfer.types.includes(RECIPE_DRAG_MIME) || (onMove && e.dataTransfer.types.includes(SLOT_DRAG_MIME))) {
          e.preventDefault()
          setIsDragOver(true)
        }
      }}
      onDragLeave={() => setIsDragOver(false)}
      onDrop={(e) => {
        e.preventDefault()
        setIsDragOver(false)
        const movedSlotId = e.dataTransfer.getData(SLOT_DRAG_MIME)
        if (movedSlotId && onMove) {
          onMove(movedSlotId)
          return
        }
        const recipeId = e.dataTransfer.getData(RECIPE_DRAG_MIME)
        if (recipeId) onAssign(recipeId)
      }}
      className={`${styles.cell} ${isDragOver ? styles.cellDragOver : ''}`}
    >
      {slots.map((slot) => (
        <div
          key={slot.id}
          className={styles.slot}
          draggable={Boolean(onMove)}
          onDragStart={(e) => {
            e.dataTransfer.setData(SLOT_DRAG_MIME, slot.id)
            e.dataTransfer.effectAllowed = 'move'
          }}
        >
          <div className={styles.slotTitle}>
            {slot.recipe.title}
            {slot.isLeftover && <span className={styles.leftoverBadge}>Leftovers</span>}
          </div>
          <div className={styles.slotControls}>
            {!slot.isLeftover && (
              <label className={styles.servingsLabel}>
                &times;
                <ServingsInput slot={slot} onUpdateServings={onUpdateServings} className={styles.servingsInput} />
              </label>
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
        </div>
      ))}
      <div className={styles.actions}>
        {selectedRecipe && (
          <button
            type="button"
            className={styles.addButton}
            onClick={() => onAssign(selectedRecipe.id)}
            aria-label={`Add ${selectedRecipe.title} to ${target}`}
          >
            + Add
          </button>
        )}
        <button
          type="button"
          className={styles.leftoverButton}
          disabled={leftoverOptions.length === 0}
          onClick={() => setShowLeftoverPicker((v) => !v)}
          aria-label={`Leftovers for ${target}`}
        >
          + Leftovers
        </button>
      </div>
      {showLeftoverPicker && (
        <LeftoversPicker
          options={leftoverOptions}
          onPick={(recipeId) => {
            onAssignLeftover(recipeId)
            setShowLeftoverPicker(false)
          }}
        />
      )}
    </div>
  )
}
