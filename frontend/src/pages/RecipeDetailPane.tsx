import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../lib/api'
import { formatIngredientLine } from '../lib/formatIngredient'
import { ConfirmDialog } from '../components/ConfirmDialog'
import styles from './RecipeDetailPane.module.css'

// Rendered at the /recipes/:id child route (see RecipesLayout). No "back to
// recipes" link -- the sidebar/drawer list stays visible (desktop) or one
// tap away (mobile), so a back button is redundant with the master-detail
// layout's own navigation.
export function RecipeDetailPane() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [confirmingDelete, setConfirmingDelete] = useState(false)

  const { data: recipe, error } = useQuery({
    queryKey: ['recipe', id],
    queryFn: () => api.getRecipe(id!),
    enabled: Boolean(id),
  })

  const deleteMutation = useMutation({
    mutationFn: (recipeId: string) => api.deleteRecipe(recipeId),
    onSuccess: (_data, recipeId) => {
      queryClient.setQueriesData<api.Recipe[]>({ queryKey: ['recipes'] }, (old) => old?.filter((r) => r.id !== recipeId))
      navigate('/recipes')
    },
  })

  // React Router reuses this component instance across sibling /recipes/:id
  // matches (no remount), so the delete mutation's error/isPending state
  // would otherwise leak from a previously-viewed recipe onto whichever one
  // is now selected. Reset it whenever the viewed recipe changes.
  useEffect(() => {
    deleteMutation.reset()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id])

  const deleteError = deleteMutation.error
    ? deleteMutation.error instanceof api.ApiError
      ? deleteMutation.error.message
      : 'Could not delete that recipe.'
    : null

  function handleDelete() {
    if (!id) return
    setConfirmingDelete(true)
  }

  function handleConfirmDelete() {
    if (!id) return
    setConfirmingDelete(false)
    deleteMutation.mutate(id)
  }

  if (error && !recipe) {
    return (
      <div className={styles.root}>
        <p className={`error-text ${styles.placeholder}`}>Recipe not found.</p>
      </div>
    )
  }
  if (!recipe) {
    return (
      <div className={styles.root}>
        <p className={styles.placeholder}>Loading…</p>
      </div>
    )
  }

  return (
    <div className={styles.root}>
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

      {deleteError && <p className="error-text">{deleteError}</p>}

      <div className={styles.card}>
        <h2>Ingredients</h2>
        <ul className={styles.ingredientList}>
          {recipe.ingredients.map((ing, i) => (
            <li key={i}>{formatIngredientLine(ing.quantity, ing.unit, ing.ingredientName)}</li>
          ))}
        </ul>

        {!recipe.instructionsNotNeeded && (
          <>
            <h2>Instructions</h2>
            <ol className={styles.instructions}>
              {recipe.instructions.map((step, i) => (
                <li key={i}>{step}</li>
              ))}
            </ol>
          </>
        )}
      </div>

      {recipe.sourceType !== 'starter' && (
        <div className={styles.actions}>
          <Link to={`/recipes/${recipe.id}/edit`} className={styles.editLink}>
            Edit
          </Link>
          <button type="button" className={styles.delete} onClick={handleDelete}>
            Delete
          </button>
        </div>
      )}

      <ConfirmDialog
        isOpen={confirmingDelete}
        title="Delete this recipe?"
        message={`“${recipe.title}” will be removed from your recipes. This cannot be undone.`}
        confirmLabel="Delete recipe"
        onConfirm={handleConfirmDelete}
        onCancel={() => setConfirmingDelete(false)}
      />
    </div>
  )
}
