import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import * as api from '../lib/api'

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
    await api.deleteRecipe(id)
    setRecipes((current) => current.filter((r) => r.id !== id))
  }

  return (
    <div>
      <h1>Recipes</h1>
      <div style={{ display: 'flex', gap: '0.5rem', marginBottom: '1rem' }}>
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

      {error && <p style={{ color: 'crimson' }}>{error}</p>}
      {isLoading && <p>Loading…</p>}
      {!isLoading && recipes.length === 0 && <p>No recipes found.</p>}

      <ul style={{ listStyle: 'none', padding: 0, display: 'grid', gap: '0.75rem' }}>
        {recipes.map((recipe) => (
          <li key={recipe.id} style={{ border: '1px solid #ccc', padding: '0.75rem' }}>
            <h2 style={{ margin: 0 }}>{recipe.title}</h2>
            <p>
              Serves {recipe.servings} · {recipe.mealTypes.join(', ')}
              {recipe.sourceType === 'starter' && ' · starter recipe'}
            </p>
            {recipe.attributionName && (
              <p>
                <em>
                  Source:{' '}
                  {recipe.attributionUrl ? (
                    <a href={recipe.attributionUrl} target="_blank" rel="noreferrer">
                      {recipe.attributionName}
                    </a>
                  ) : (
                    recipe.attributionName
                  )}
                </em>
              </p>
            )}
            <div style={{ display: 'flex', gap: '0.5rem' }}>
              <Link to={`/recipes/${recipe.id}`}>View</Link>
              {recipe.sourceType !== 'starter' && (
                <>
                  <Link to={`/recipes/${recipe.id}/edit`}>Edit</Link>
                  <button type="button" onClick={() => handleDelete(recipe.id)}>
                    Delete
                  </button>
                </>
              )}
            </div>
          </li>
        ))}
      </ul>
    </div>
  )
}
