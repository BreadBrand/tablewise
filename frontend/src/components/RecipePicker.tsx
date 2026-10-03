import { useEffect, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../lib/api'
import { FlameLoader } from './FlameLoader'
import { Modal } from './Modal'
import { RecipeForm } from './RecipeForm'
import styles from './RecipePicker.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

export const RECIPE_DRAG_MIME = 'application/x-tablewise-recipe-id'

export interface SelectedRecipe {
  id: string
  title: string
}

interface Props {
  selectedRecipeId?: string | null
  onSelect?: (recipe: SelectedRecipe | null) => void
  hint?: string
}

const GRID_HINT = 'Drag a recipe onto a slot in the grid to assign it, or select one and use a slot’s Add button.'

export function RecipePicker({ selectedRecipeId = null, onSelect, hint = GRID_HINT }: Props) {
  const [search, setSearch] = useState('')
  const [mealType, setMealType] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [isAddingRecipe, setIsAddingRecipe] = useState(false)
  const queryClient = useQueryClient()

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

  function handleRecipeCreated(recipe: api.Recipe) {
    queryClient.invalidateQueries({ queryKey: ['recipes'] })
    setIsAddingRecipe(false)
    onSelect?.({ id: recipe.id, title: recipe.title })
  }

  return (
    <div className={styles.root}>
      <div className={styles.headerRow}>
        <h2>Recipes</h2>
        <button type="button" className={styles.addRecipeButton} onClick={() => setIsAddingRecipe(true)}>
          + New recipe
        </button>
      </div>
      <p className={styles.hint}>{hint}</p>
      <Modal isOpen={isAddingRecipe} onClose={() => setIsAddingRecipe(false)} title="New recipe">
        <RecipeForm onSaved={handleRecipeCreated} />
      </Modal>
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

      {isLoading && <FlameLoader />}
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
