import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import * as api from '../lib/api'
import styles from './RecipeListPage.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

// Deliberately plain: this list doubles as the foundation the FR13 weekly
// planner's recipe picker will later embed (search + meal-type filter +
// cards), so it's built functional-not-final rather than styled now.
export function RecipeListPage() {
  const [recipes, setRecipes] = useState<api.Recipe[]>([])
  const [search, setSearch] = useState('')
  const [mealType, setMealType] = useState('')
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    const timeout = setTimeout(() => {
      setIsLoading(true)
      api
        .listRecipes({ search, mealType })
        .then(setRecipes)
        .catch(() => setError('Could not load recipes.'))
        .finally(() => setIsLoading(false))
    }, 250) // debounce search-as-you-type
    return () => clearTimeout(timeout)
  }, [search, mealType])

  async function handleDelete(id: string) {
    if (!confirm('Delete this recipe?')) return
    setError(null)
    try {
      await api.deleteRecipe(id)
      setRecipes((current) => current.filter((r) => r.id !== id))
    } catch (err) {
      setError(err instanceof api.ApiError ? err.message : 'Could not delete that recipe.')
    }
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
