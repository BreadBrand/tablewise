import { useMediaQuery } from '../lib/useMediaQuery'
import styles from './RecipesEmptyState.module.css'

export function RecipesEmptyState() {
  const isMobile = useMediaQuery('(max-width: 768px)')
  return (
    <div className={styles.root}>
      <p className={styles.empty}>
        {isMobile ? 'Tap the recipes icon to browse and select a recipe.' : 'Select a recipe to view details.'}
      </p>
    </div>
  )
}
