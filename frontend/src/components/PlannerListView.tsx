import { useState } from 'react'
import type { WeeklyPlan } from '../lib/api'
import { Modal } from './Modal'
import { RECIPE_DRAG_MIME, type SelectedRecipe } from './RecipePicker'
import { RecipeSearchPicker } from './RecipeSearchPicker'
import { ServingsInput } from './ServingsInput'
import styles from './PlannerListView.module.css'

interface Props {
  plan: WeeklyPlan | null
  selectedRecipe?: SelectedRecipe | null
  showPickerButton?: boolean
  onAdd: (recipeId: string) => void
  onUpdateServings: (slotId: string, multiplier: number) => void
  onRemove: (slotId: string) => void
}

export function PlannerListView({
  plan,
  selectedRecipe = null,
  showPickerButton = false,
  onAdd,
  onUpdateServings,
  onRemove,
}: Props) {
  const [picking, setPicking] = useState(false)
  const [isDragOver, setIsDragOver] = useState(false)
  const slots = plan ? [...plan.slots].sort((a, b) => a.slotOrder - b.slotOrder) : []

  function handlePick(recipeId: string) {
    setPicking(false)
    onAdd(recipeId)
  }

  return (
    <section
      className={`${styles.root} ${isDragOver ? styles.dragOver : ''}`}
      aria-label="Recipes for the week"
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
        if (recipeId) onAdd(recipeId)
      }}
    >
      <div className={styles.column}>
        {slots.length === 0 ? (
          <p className={styles.empty}>
            {showPickerButton
              ? 'No recipes yet. Add the meals you plan to cook this week.'
              : 'No recipes yet. Drag one here from the recipe list to add it to this week.'}
          </p>
        ) : (
          <ol className={styles.list}>
            {slots.map((slot) => (
              <li key={slot.id} className={styles.row}>
                <span className={styles.title}>{slot.recipe.title}</span>
                <label className={styles.servings}>
                  &times;
                  <ServingsInput slot={slot} onUpdateServings={onUpdateServings} className={styles.servingsInput} />
                </label>
                <button
                  type="button"
                  className={styles.remove}
                  onClick={() => onRemove(slot.id)}
                  aria-label={`Remove ${slot.recipe.title}`}
                >
                  &times;
                </button>
              </li>
            ))}
          </ol>
        )}
        {selectedRecipe && (
          <button type="button" className={styles.addSelected} onClick={() => onAdd(selectedRecipe.id)} aria-label={`Add ${selectedRecipe.title} to the list`}>
            + Add
          </button>
        )}
        {showPickerButton && (
          <button type="button" onClick={() => setPicking(true)} disabled={!plan}>
            + Add recipe
          </button>
        )}
      </div>
      <Modal isOpen={picking} onClose={() => setPicking(false)} title="Add a recipe">
        <RecipeSearchPicker onPick={handlePick} />
      </Modal>
    </section>
  )
}
