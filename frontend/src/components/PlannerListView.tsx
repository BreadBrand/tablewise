import { useState } from 'react'
import type { WeeklyPlan } from '../lib/api'
import { Modal } from './Modal'
import { RecipeSearchPicker } from './RecipeSearchPicker'
import { ServingsInput } from './ServingsInput'
import styles from './PlannerListView.module.css'

interface Props {
  plan: WeeklyPlan | null
  onAdd: (recipeId: string) => void
  onUpdateServings: (slotId: string, multiplier: number) => void
  onRemove: (slotId: string) => void
}

export function PlannerListView({ plan, onAdd, onUpdateServings, onRemove }: Props) {
  const [picking, setPicking] = useState(false)
  const slots = plan ? [...plan.slots].sort((a, b) => a.slotOrder - b.slotOrder) : []

  function handlePick(recipeId: string) {
    setPicking(false)
    onAdd(recipeId)
  }

  return (
    <section className={styles.root} aria-label="Recipes for the week">
      {slots.length === 0 ? (
        <p className={styles.empty}>No recipes yet. Add the meals you plan to cook this week.</p>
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
      <button type="button" onClick={() => setPicking(true)} disabled={!plan}>
        + Add recipe
      </button>
      <Modal isOpen={picking} onClose={() => setPicking(false)} title="Add a recipe">
        <RecipeSearchPicker onPick={handlePick} />
      </Modal>
    </section>
  )
}
