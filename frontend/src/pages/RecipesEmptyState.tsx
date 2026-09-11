import { useMediaQuery } from '../lib/useMediaQuery'
import styles from './RecipesEmptyState.module.css'

// Rendered at the /recipes index route (no :id selected yet). Copy differs
// by breakpoint since mobile's list is hidden behind a drawer toggle (see
// RecipesLayout) rather than always visible.
export function RecipesEmptyState() {
  const isMobile = useMediaQuery('(max-width: 768px)')
  return (
    <p className={styles.empty}>
      {isMobile ? 'Tap the recipes icon to browse and select a recipe.' : 'Select a recipe to view details.'}
    </p>
  )
}
