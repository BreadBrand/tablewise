import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import * as api from '../lib/api'
import { FlameLoader } from './FlameLoader'
import styles from './RecipeSearchPicker.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

interface Props {
  onPick: (recipeId: string) => void
}

// Search + meal-type filter + a tap-to-pick list. This is RecipePicker's
// search/filter shape (debounce the search term into its own state, then
// key a useQuery on it) applied to a simpler interaction: tapping a recipe
// picks it immediately (used inside a BottomSheet already scoped to one
// slot), rather than RecipePicker's select-then-place-elsewhere model.
export function RecipeSearchPicker({ onPick }: Props) {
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

  return (
    <div>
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
      <div className={styles.list}>
        {recipes.map((recipe) => (
          <button key={recipe.id} type="button" className={styles.item} onClick={() => onPick(recipe.id)}>
            {recipe.title}
          </button>
        ))}
      </div>
    </div>
  )
}
