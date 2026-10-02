import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../lib/api'
import { ApiError } from '../lib/api'
import { FlameLoader } from './FlameLoader'
import { IngredientRow } from './IngredientRow'
import { SteamDots } from './SteamDots'
import styles from './RecipeForm.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

function emptyIngredient(): api.Ingredient {
  return { ingredientName: '', quantity: 0, unit: '' }
}

interface Props {
  // Edit mode when present (pre-fills from the existing recipe); create mode
  // otherwise. Extracted from RecipeFormPage so the same form can also run
  // inside a modal (the planner's "add recipe" flow) -- neither caller
  // navigates on its own, they both just get the saved recipe back.
  recipeId?: string
  onSaved: (recipe: api.Recipe) => void
}

export function RecipeForm({ recipeId, onSaved }: Props) {
  const isEdit = Boolean(recipeId)

  // Import-from-URL (FR9/FR10) only makes sense when creating a recipe --
  // an imported recipe is created directly (see api.importRecipeFromURL),
  // so there's no "import into an existing recipe" case to support.
  const [mode, setMode] = useState<'manual' | 'import'>('manual')
  const [importUrl, setImportUrl] = useState('')

  const [title, setTitle] = useState('')
  const [instructions, setInstructions] = useState<string[]>([''])
  const [instructionsNotNeeded, setInstructionsNotNeeded] = useState(false)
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
    queryKey: ['recipe', recipeId],
    queryFn: () => api.getRecipe(recipeId!),
    enabled: isEdit,
  })
  const { data: units = [] } = useQuery({ queryKey: ['units'], queryFn: api.listUnits })

  // Hydrate the form from the loaded recipe exactly once per recipeId -- not
  // on every change to existingRecipe's reference. React Query's structural
  // sharing already keeps the same reference across a refetch that returns
  // identical data, but a refetch that finds the recipe genuinely changed
  // remotely (a household member edited it elsewhere while this form was
  // open) would otherwise silently overwrite whatever the user is mid-typing.
  // Keyed by recipeId, not just "once ever", so navigating this same
  // component instance from editing one recipe straight to another (no
  // remount) still hydrates the new recipe's data.
  const hydratedRecipeId = useRef<string | undefined>(undefined)
  useEffect(() => {
    if (!existingRecipe) return
    if (hydratedRecipeId.current === recipeId) return
    hydratedRecipeId.current = recipeId
    setTitle(existingRecipe.title)
    setInstructions(existingRecipe.instructions.length ? existingRecipe.instructions : [''])
    setInstructionsNotNeeded(existingRecipe.instructionsNotNeeded)
    setServings(existingRecipe.servings)
    setMealTypes(existingRecipe.mealTypes)
    setIngredients(existingRecipe.ingredients.length ? existingRecipe.ingredients : [emptyIngredient()])
    setAttributionName(existingRecipe.attributionName ?? '')
    setAttributionUrl(existingRecipe.attributionUrl ?? '')
  }, [existingRecipe, recipeId])

  const saveMutation = useMutation({
    mutationFn: (input: api.RecipeInput) =>
      isEdit && recipeId ? api.updateRecipe(recipeId, input) : api.createRecipe(input),
    onSuccess: (recipe) => {
      queryClient.invalidateQueries({ queryKey: ['recipes'] })
      queryClient.invalidateQueries({ queryKey: ['recipe', recipe.id] })
      onSaved(recipe)
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : 'Something went wrong.'),
  })

  const importMutation = useMutation({
    mutationFn: (url: string) => api.importRecipeFromURL(url),
    onSuccess: (recipe) => {
      queryClient.invalidateQueries({ queryKey: ['recipes'] })
      queryClient.invalidateQueries({ queryKey: ['recipe', recipe.id] })
      onSaved(recipe)
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : 'Something went wrong.'),
  })

  function handleImportSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    importMutation.mutate(importUrl)
  }

  function toggleMealType(mt: string) {
    setMealTypes((current) => (current.includes(mt) ? current.filter((x) => x !== mt) : [...current, mt]))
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
      instructions: instructionsNotNeeded ? [] : instructions.map((step) => step.trim()).filter((step) => step !== ''),
      instructionsNotNeeded,
      servings,
      mealTypes,
      ingredients,
      attributionName: attributionName.trim() || null,
      attributionUrl: attributionUrl.trim() || null,
    }

    saveMutation.mutate(input)
  }

  if (loading) return <FlameLoader />
  if (loadError) return <p className="error-text">Could not load recipe.</p>

  if (!isEdit && mode === 'import') {
    return (
      <form onSubmit={handleImportSubmit} className={styles.form}>
        <div className={styles.modeToggle}>
          <button type="button" onClick={() => setMode('manual')}>
            Manual entry
          </button>
          <button type="button" aria-pressed="true">
            Import from URL
          </button>
        </div>
        <div className={styles.field}>
          <label htmlFor="importUrl">Recipe URL</label>
          <input
            id="importUrl"
            type="url"
            required
            placeholder="https://…"
            value={importUrl}
            onChange={(e) => setImportUrl(e.target.value)}
          />
        </div>
        {error && <p className="error-text">{error}</p>}
        <div className={styles.submitRow}>
          <button type="submit" disabled={importMutation.isPending}>
            {importMutation.isPending ? <>Importing<SteamDots /></> : 'Import'}
          </button>
        </div>
      </form>
    )
  }

  return (
    <form onSubmit={handleSubmit} className={styles.form}>
      {!isEdit && (
        <div className={styles.modeToggle}>
          <button type="button" aria-pressed="true">
            Manual entry
          </button>
          <button type="button" onClick={() => setMode('import')}>
            Import from URL
          </button>
        </div>
      )}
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
              <input type="checkbox" checked={mealTypes.includes(mt)} onChange={() => toggleMealType(mt)} />
              {mt}
            </label>
          ))}
        </div>
      </fieldset>

      <fieldset className={styles.fieldset}>
        <legend>Ingredients</legend>
        <div className={styles.ingredientList}>
          {ingredients.map((ing, i) => (
            <IngredientRow key={i} value={ing} onChange={(next) => updateIngredient(i, next)} onRemove={() => removeIngredient(i)} units={units} />
          ))}
        </div>
        <button type="button" className={styles.addIngredient} onClick={() => setIngredients((c) => [...c, emptyIngredient()])}>
          + Add ingredient
        </button>
      </fieldset>

      <fieldset className={styles.fieldset}>
        <legend>Instructions</legend>
        <label className={styles.mealTypeLabel}>
          <input
            type="checkbox"
            checked={instructionsNotNeeded}
            onChange={(e) => setInstructionsNotNeeded(e.target.checked)}
          />
          No instructions needed
        </label>
        {!instructionsNotNeeded && (
          <>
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
                  <button type="button" className={styles.remove} onClick={() => removeInstruction(i)} aria-label={`Remove step ${i + 1}`}>
                    &times;
                  </button>
                </li>
              ))}
            </ol>
            <button type="button" className={styles.addIngredient} onClick={() => setInstructions((c) => [...c, ''])}>
              + Add step
            </button>
          </>
        )}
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
          {saveMutation.isPending ? <>Saving<SteamDots /></> : isEdit ? 'Save changes' : 'Create recipe'}
        </button>
      </div>
    </form>
  )
}
