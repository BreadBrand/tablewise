import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import * as api from '../lib/api'
import { formatIngredientLine } from '../lib/formatIngredient'

export function RecipeDetailPage() {
  const { id } = useParams<{ id: string }>()
  const [recipe, setRecipe] = useState<api.Recipe | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!id) return
    api
      .getRecipe(id)
      .then(setRecipe)
      .catch(() => setError('Recipe not found.'))
  }, [id])

  if (error) return <p style={{ color: 'crimson' }}>{error}</p>
  if (!recipe) return <p>Loading…</p>

  return (
    <div style={{ maxWidth: 600 }}>
      <p>
        <Link to="/recipes">&larr; Back to recipes</Link>
      </p>
      <h1>{recipe.title}</h1>
      <p>
        Serves {recipe.servings} · {recipe.mealTypes.join(', ')}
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

      <h2>Ingredients</h2>
      <ul>
        {recipe.ingredients.map((ing, i) => (
          <li key={i}>{formatIngredientLine(ing.quantity, ing.unit, ing.ingredientName)}</li>
        ))}
      </ul>

      <h2>Instructions</h2>
      <p style={{ whiteSpace: 'pre-wrap' }}>{recipe.instructions}</p>

      {recipe.sourceType !== 'starter' && <Link to={`/recipes/${recipe.id}/edit`}>Edit</Link>}
    </div>
  )
}
