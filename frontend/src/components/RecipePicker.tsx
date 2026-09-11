import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import * as api from '../lib/api'
import styles from './RecipePicker.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

// The drag payload is just the recipe id, as plain text -- simple and
// sufficient for a same-origin same-page drag (no need to serialize more).
export const RECIPE_DRAG_MIME = 'application/x-tablewise-recipe-id'

export interface SelectedRecipe {
  id: string
  title: string
}

interface Props {
  // Native drag-and-drop (below) has no keyboard equivalent, so cards are
  // also click/Enter-activatable: selecting one here, then activating a
  // PlanSlotCell's "Add" button, assigns it without ever touching a mouse.
  // Optional so existing call sites without keyboard-selection wiring still
  // work (and so every prior test keeps passing unmodified).
  selectedRecipeId?: string | null
  onSelect?: (recipe: SelectedRecipe | null) => void
}

// FR13/FR13a: a single recipe picker, filterable by meal-type tag without
// leaving the picker, whose cards are dragged into the planner grid. This
// is deliberately the same search+filter shape as RecipeListPage -- it's
// meant to be the foundation that screen was built on top of, not a
// separate implementation.
export function RecipePicker({ selectedRecipeId = null, onSelect }: Props) {
  const [search, setSearch] = useState('')
  const [mealType, setMealType] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')

  useEffect(() => {
    const timeout = setTimeout(() => setDebouncedSearch(search), 250)
    return () => clearTimeout(timeout)
  }, [search])

  const { data: recipes = [], isLoading } = useQuery({
    queryKey: ['recipes', { search: debouncedSearch, mealType }],
    queryFn: () => api.listRecipes({ search: debouncedSearch, mealType }),
  })

  function toggleSelect(recipe: api.Recipe) {
    if (!onSelect) return
    onSelect(selectedRecipeId === recipe.id ? null : { id: recipe.id, title: recipe.title })
  }

  return (
    <div className={styles.root}>
      <h2>Recipes</h2>
      <p className={styles.hint}>
        Drag a recipe onto a slot in the grid to assign it, or select one and use a slot&rsquo;s Add button.
      </p>
      <div className={styles.filters}>
        <input
          type="search"
          placeholder="Search by title…"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <select value={mealType} onChange={(e) => setMealType(e.target.value)}>
          <option value="">All meal types</option>
          {MEAL_TYPES.map((mt) => (
            <option key={mt} value={mt}>
              {mt}
            </option>
          ))}
        </select>
      </div>

      {isLoading && <p>Loading…</p>}
      <ul className={styles.list}>
        {recipes.map((recipe) => {
          const isSelected = selectedRecipeId === recipe.id
          return (
            <li
              key={recipe.id}
              draggable
              tabIndex={0}
              role="button"
              aria-pressed={isSelected}
              onDragStart={(e) => {
                e.dataTransfer.setData(RECIPE_DRAG_MIME, recipe.id)
                e.dataTransfer.effectAllowed = 'copy'
              }}
              onClick={() => toggleSelect(recipe)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault()
                  toggleSelect(recipe)
                }
              }}
              className={`${styles.card} ${isSelected ? styles.cardSelected : ''}`}
            >
              {recipe.title}
            </li>
          )
        })}
      </ul>
    </div>
  )
}
