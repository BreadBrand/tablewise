import { useNavigate, useParams } from 'react-router-dom'
import { RecipeForm } from '../components/RecipeForm'
import type { Recipe } from '../lib/api'
import styles from './RecipeFormPage.module.css'

export function RecipeFormPage() {
  const { id } = useParams<{ id: string }>()
  const isEdit = Boolean(id)
  const navigate = useNavigate()

  function handleSaved(recipe: Recipe) {
    navigate(`/recipes/${recipe.id}`)
  }

  return (
    <div className={styles.root}>
      <h1>{isEdit ? 'Edit recipe' : 'New recipe'}</h1>
      <RecipeForm recipeId={id} onSaved={handleSaved} />
    </div>
  )
}
