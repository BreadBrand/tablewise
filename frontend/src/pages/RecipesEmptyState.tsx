import { useMediaQuery } from '../lib/useMediaQuery'
import styles from './RecipesEmptyState.module.css'

// Rendered at the /recipes index route (no :id selected yet). Copy differs
// by breakpoint since mobile's list is hidden behind a drawer toggle (see
// RecipesLayout) rather than always visible.
export function RecipesEmptyState() {
  const isMobile = useMediaQuery('(max-width: 768px)')
  return (
    // Same max-width/margin-auto column RecipeDetailPane's .root uses, so
    // the detail pane's content column doesn't change width/position the
    // moment a recipe gets selected -- without this, the pane visually
    // "snaps" from this placeholder's layout into the narrower centered
    // column a real recipe renders in.
    <div className={styles.root}>
      <p className={styles.empty}>
        {isMobile ? 'Tap the recipes icon to browse and select a recipe.' : 'Select a recipe to view details.'}
      </p>
    </div>
  )
}
