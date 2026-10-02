import { useState } from 'react'
import type { PlanSlot } from '../lib/api'
import { RECIPE_DRAG_MIME, type SelectedRecipe } from './RecipePicker'
import { ServingsInput } from './ServingsInput'
import { LeftoversPicker } from './LeftoversPicker'
import styles from './PlanSlotCell.module.css'

export const SLOT_DRAG_MIME = 'application/x-tablewise-slot-id'

interface Props {
  slots: PlanSlot[]
  selectedRecipe?: SelectedRecipe | null
  dayLabel?: string
  mealTypeLabel?: string
  onAssign: (recipeId: string) => void
  onUpdateServings: (slotId: string, multiplier: number) => void
  onRemove: (slotId: string) => void
  onMove?: (slotId: string) => void
  leftoverOptions?: SelectedRecipe[]
  onAssignLeftover?: (recipeId: string) => void
}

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
