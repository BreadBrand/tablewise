import { Link, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import * as api from '../lib/api'
import { formatIngredientLine } from '../lib/formatIngredient'
import styles from './RecipeDetailPage.module.css'

export function RecipeDetailPage() {
  const { id } = useParams<{ id: string }>()
  const {
    data: recipe,
    error,
  } = useQuery({
    queryKey: ['recipe', id],
    queryFn: () => api.getRecipe(id!),
    enabled: Boolean(id),
  })

  if (error) return <p className="error-text">Recipe not found.</p>
  if (!recipe) return <p>Loading…</p>

  return (
    <div className={styles.root}>
      <Link to="/recipes" className={styles.back}>
        &larr; Back to recipes
      </Link>
      <h1>{recipe.title}</h1>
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

      <div className={styles.card}>
        <h2>Ingredients</h2>
        <ul className={styles.ingredientList}>
          {recipe.ingredients.map((ing, i) => (
            <li key={i}>{formatIngredientLine(ing.quantity, ing.unit, ing.ingredientName)}</li>
          ))}
        </ul>

        <h2>Instructions</h2>
        <ol className={styles.instructions}>
          {recipe.instructions.map((step, i) => (
            <li key={i}>{step}</li>
          ))}
        </ol>
      </div>

      {recipe.sourceType !== 'starter' && (
        <Link to={`/recipes/${recipe.id}/edit`} className={styles.editLink}>
          Edit
        </Link>
      )}
    </div>
  )
}
