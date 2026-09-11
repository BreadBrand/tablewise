import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../lib/api'
import styles from './RecipeListPage.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

// Deliberately plain: this list doubles as the foundation the FR13 weekly
// planner's recipe picker will later embed (search + meal-type filter +
// cards), so it's built functional-not-final rather than styled now.
export function RecipeListPage() {
  const [search, setSearch] = useState('')
  const [mealType, setMealType] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')

  useEffect(() => {
    const timeout = setTimeout(() => setDebouncedSearch(search), 250) // debounce search-as-you-type
    return () => clearTimeout(timeout)
  }, [search])

  const queryClient = useQueryClient()
  const {
    data: recipes = [],
    isLoading,
    error: queryError,
  } = useQuery({
    queryKey: ['recipes', { search: debouncedSearch, mealType }],
    queryFn: () => api.listRecipes({ search: debouncedSearch, mealType }),
  })
  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.deleteRecipe(id),
    onSuccess: (_data, id) => {
      queryClient.setQueriesData<api.Recipe[]>({ queryKey: ['recipes'] }, (old) => old?.filter((r) => r.id !== id))
    },
  })

  const error = queryError
    ? 'Could not load recipes.'
    : deleteMutation.error
      ? deleteMutation.error instanceof api.ApiError
        ? deleteMutation.error.message
        : 'Could not delete that recipe.'
      : null

  async function handleDelete(id: string) {
    if (!confirm('Delete this recipe?')) return
    deleteMutation.mutate(id)
  }

  return (
    <div className={styles.root}>
      <h1>Recipes</h1>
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

      {error && <p className="error-text">{error}</p>}
      {isLoading && <p>Loading…</p>}
      {!isLoading && recipes.length === 0 && <p>No recipes found.</p>}

      <div className={styles.grid}>
        {recipes.map((recipe) => (
          <div key={recipe.id} className={styles.card}>
            <h2>
              {recipe.title}
              {recipe.sourceType === 'starter' && <span className={styles.badge}>starter recipe</span>}
            </h2>
            <p className={styles.meta}>
              Serves {recipe.servings} · {recipe.mealTypes.join(', ')}
            </p>
            {recipe.attributionName && (
              <p className={styles.attribution}>
                Source:{' '}
                {recipe.attributionUrl ? (
                  <a href={recipe.attributionUrl} target="_blank" rel="noreferrer">
                    {recipe.attributionName}
                  </a>
                ) : (
                  recipe.attributionName
                )}
              </p>
            )}
            <div className={styles.actions}>
              <Link to={`/recipes/${recipe.id}`}>View</Link>
              {recipe.sourceType !== 'starter' && (
                <>
                  <Link to={`/recipes/${recipe.id}/edit`}>Edit</Link>
                  <button type="button" className={styles.delete} onClick={() => handleDelete(recipe.id)}>
                    Delete
                  </button>
                </>
              )}
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}
