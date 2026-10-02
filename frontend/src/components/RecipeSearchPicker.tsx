import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import * as api from '../lib/api'
import { FlameLoader } from './FlameLoader'
import styles from './RecipeSearchPicker.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

interface Props {
  onPick: (recipeId: string) => void
}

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
