import { useEffect, useState } from 'react'
import * as api from '../lib/api'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

// The drag payload is just the recipe id, as plain text -- simple and
// sufficient for a same-origin same-page drag (no need to serialize more).
export const RECIPE_DRAG_MIME = 'application/x-tablewise-recipe-id'

// FR13/FR13a: a single recipe picker, filterable by meal-type tag without
// leaving the picker, whose cards are dragged into the planner grid. This
// is deliberately the same search+filter shape as RecipeListPage -- it's
// meant to be the foundation that screen was built on top of, not a
// separate implementation.
export function RecipePicker() {
  const [recipes, setRecipes] = useState<api.Recipe[]>([])
  const [search, setSearch] = useState('')
  const [mealType, setMealType] = useState('')
  const [isLoading, setIsLoading] = useState(true)

  useEffect(() => {
    const timeout = setTimeout(() => {
      setIsLoading(true)
      api
        .listRecipes({ search, mealType })
        .then(setRecipes)
        .finally(() => setIsLoading(false))
    }, 250)
    return () => clearTimeout(timeout)
  }, [search, mealType])

  return (
    <div style={{ border: '1px solid #ccc', padding: '0.75rem' }}>
      <h2 style={{ marginTop: 0 }}>Recipes</h2>
      <p style={{ fontSize: '0.85em' }}>Drag a recipe onto a slot in the grid to assign it.</p>
      <div style={{ display: 'flex', gap: '0.5rem', marginBottom: '0.75rem' }}>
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
      <ul style={{ listStyle: 'none', padding: 0, margin: 0, display: 'grid', gap: '0.4rem' }}>
        {recipes.map((recipe) => (
          <li
            key={recipe.id}
            draggable
            onDragStart={(e) => {
              e.dataTransfer.setData(RECIPE_DRAG_MIME, recipe.id)
              e.dataTransfer.effectAllowed = 'copy'
            }}
            style={{ border: '1px solid #ddd', padding: '0.4rem 0.6rem', cursor: 'grab' }}
          >
            {recipe.title}
          </li>
        ))}
      </ul>
    </div>
  )
}
