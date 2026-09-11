import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../lib/api'
import { ApiError } from '../lib/api'
import { IngredientRow } from '../components/IngredientRow'
import styles from './RecipeFormPage.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

function emptyIngredient(): api.Ingredient {
  return { ingredientName: '', quantity: 0, unit: '' }
}

export function RecipeFormPage() {
  const { id } = useParams<{ id: string }>()
  const isEdit = Boolean(id)
  const navigate = useNavigate()

  const [title, setTitle] = useState('')
  const [instructions, setInstructions] = useState<string[]>([''])
  const [servings, setServings] = useState(1)
  const [mealTypes, setMealTypes] = useState<string[]>([])
  const [ingredients, setIngredients] = useState<api.Ingredient[]>([emptyIngredient()])
  const [attributionName, setAttributionName] = useState('')
  const [attributionUrl, setAttributionUrl] = useState('')
  const [error, setError] = useState<string | null>(null)

  const queryClient = useQueryClient()
  const {
    data: existingRecipe,
    isLoading: loading,
    error: loadError,
  } = useQuery({
    queryKey: ['recipe', id],
    queryFn: () => api.getRecipe(id!),
    enabled: isEdit,
  })

  useEffect(() => {
    if (!existingRecipe) return
    setTitle(existingRecipe.title)
    setInstructions(existingRecipe.instructions.length ? existingRecipe.instructions : [''])
    setServings(existingRecipe.servings)
    setMealTypes(existingRecipe.mealTypes)
    setIngredients(existingRecipe.ingredients.length ? existingRecipe.ingredients : [emptyIngredient()])
    setAttributionName(existingRecipe.attributionName ?? '')
    setAttributionUrl(existingRecipe.attributionUrl ?? '')
  }, [existingRecipe])

  const saveMutation = useMutation({
    mutationFn: (input: api.RecipeInput) => (isEdit && id ? api.updateRecipe(id, input) : api.createRecipe(input)),
    onSuccess: (recipe) => {
      queryClient.invalidateQueries({ queryKey: ['recipes'] })
      queryClient.invalidateQueries({ queryKey: ['recipe', recipe.id] })
      navigate(`/recipes/${recipe.id}`)
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : 'Something went wrong.'),
  })

  function toggleMealType(mt: string) {
    setMealTypes((current) =>
      current.includes(mt) ? current.filter((x) => x !== mt) : [...current, mt],
    )
  }

  function updateIngredient(index: number, next: api.Ingredient) {
    setIngredients((current) => current.map((ing, i) => (i === index ? next : ing)))
  }

  function removeIngredient(index: number) {
    setIngredients((current) => current.filter((_, i) => i !== index))
  }

  function updateInstruction(index: number, next: string) {
    setInstructions((current) => current.map((step, i) => (i === index ? next : step)))
  }

  function removeInstruction(index: number) {
    setInstructions((current) => current.filter((_, i) => i !== index))
  }

  function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)

    const input: api.RecipeInput = {
      title,
      instructions: instructions.map((step) => step.trim()).filter((step) => step !== ''),
      servings,
      mealTypes,
      ingredients,
      attributionName: attributionName.trim() || null,
      attributionUrl: attributionUrl.trim() || null,
    }

    saveMutation.mutate(input)
  }

  if (loading) return <p>Loading…</p>
  if (loadError) return <p className="error-text">Could not load recipe.</p>

  return (
    <div className={styles.root}>
      <h1>{isEdit ? 'Edit recipe' : 'New recipe'}</h1>
      <form onSubmit={handleSubmit} className={styles.form}>
        <div className={styles.field}>
          <label htmlFor="title">Title</label>
          <input id="title" required value={title} onChange={(e) => setTitle(e.target.value)} />
        </div>

        <div className={styles.field} style={{ maxWidth: '10rem' }}>
          <label htmlFor="servings">Servings</label>
          <input
            id="servings"
            type="number"
            required
            min={1}
            value={servings}
            onChange={(e) => setServings(e.target.value === '' ? 0 : parseInt(e.target.value, 10) || 0)}
          />
        </div>

        <fieldset className={styles.fieldset}>
          <legend>Meal types</legend>
          <div className={styles.mealTypes}>
            {MEAL_TYPES.map((mt) => (
              <label key={mt} className={styles.mealTypeLabel}>
                <input
                  type="checkbox"
                  checked={mealTypes.includes(mt)}
                  onChange={() => toggleMealType(mt)}
                />
                {mt}
              </label>
            ))}
          </div>
        </fieldset>

        <fieldset className={styles.fieldset}>
          <legend>Ingredients</legend>
          <div className={styles.ingredientList}>
            {ingredients.map((ing, i) => (
              <IngredientRow
                key={i}
                value={ing}
                onChange={(next) => updateIngredient(i, next)}
                onRemove={() => removeIngredient(i)}
              />
            ))}
          </div>
          <button type="button" className={styles.addIngredient} onClick={() => setIngredients((c) => [...c, emptyIngredient()])}>
            + Add ingredient
          </button>
        </fieldset>

        <fieldset className={styles.fieldset}>
          <legend>Instructions</legend>
          <ol className={styles.instructionList}>
            {instructions.map((step, i) => (
              <li key={i} className={styles.instructionRow}>
                <input
                  type="text"
                  aria-label={`Step ${i + 1}`}
                  placeholder={`Step ${i + 1}`}
                  required
                  value={step}
                  onChange={(e) => updateInstruction(i, e.target.value)}
                />
                <button
                  type="button"
                  className={styles.remove}
                  onClick={() => removeInstruction(i)}
                  aria-label={`Remove step ${i + 1}`}
                >
                  &times;
                </button>
              </li>
            ))}
          </ol>
          <button type="button" className={styles.addIngredient} onClick={() => setInstructions((c) => [...c, ''])}>
            + Add step
          </button>
        </fieldset>

        <fieldset className={styles.fieldset}>
          <legend>Attribution (optional)</legend>
          <div className={styles.attributionFields}>
            <div className={styles.field}>
              <label htmlFor="attributionName">Source name</label>
              <input
                id="attributionName"
                placeholder="e.g. a cookbook title or website"
                value={attributionName}
                onChange={(e) => setAttributionName(e.target.value)}
              />
            </div>
            <div className={styles.field}>
              <label htmlFor="attributionUrl">Source URL</label>
              <input
                id="attributionUrl"
                type="url"
                placeholder="https://…"
                value={attributionUrl}
                onChange={(e) => setAttributionUrl(e.target.value)}
              />
            </div>
          </div>
        </fieldset>

        {error && <p className="error-text">{error}</p>}
        <div className={styles.submitRow}>
          <button type="submit" disabled={saveMutation.isPending}>
            {saveMutation.isPending ? 'Saving…' : isEdit ? 'Save changes' : 'Create recipe'}
          </button>
        </div>
      </form>
    </div>
  )
}
