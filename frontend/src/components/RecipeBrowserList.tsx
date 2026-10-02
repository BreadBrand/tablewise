import { Link } from 'react-router-dom'
import * as api from '../lib/api'
import { RecipeListSkeleton } from './Skeleton'
import styles from './RecipeBrowserList.module.css'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

export interface RecipeBrowserListProps {
  recipes: api.Recipe[]
  isLoading: boolean
  error: string | null
  search: string
  onSearchChange: (value: string) => void
  mealType: string
  onMealTypeChange: (value: string) => void
  activeId: string | null
  onSelect?: () => void
}

// Presentational search + filter + card-list. Shared by RecipesLayout's
// desktop sidebar and mobile drawer (see Task 4) -- it owns no fetching or
// filter state itself so both shells can wrap it identically.
export function RecipeBrowserList({
  recipes,
  isLoading,
  error,
  search,
  onSearchChange,
  mealType,
  onMealTypeChange,
  activeId,
  onSelect,
}: RecipeBrowserListProps) {
  return (
    <div className={styles.root}>
      <div className={styles.filters}>
        <input
          type="search"
          placeholder="Search by title…"
          value={search}
          onChange={(e) => onSearchChange(e.target.value)}
        />
        <select value={mealType} onChange={(e) => onMealTypeChange(e.target.value)}>
          <option value="">All meal types</option>
          {MEAL_TYPES.map((mt) => (
            <option key={mt} value={mt}>
              {mt}
            </option>
          ))}
        </select>
      </div>

      {error && <p className="error-text">{error}</p>}
      {isLoading && <RecipeListSkeleton />}
      {!isLoading && recipes.length === 0 && <p>No recipes found.</p>}

      <ul className={styles.list}>
        {recipes.map((recipe) => (
          <li key={recipe.id}>
            <Link
              to={`/recipes/${recipe.id}`}
              onClick={onSelect}
              aria-current={recipe.id === activeId ? 'page' : undefined}
              className={`${styles.row} ${recipe.id === activeId ? styles.rowActive : ''}`}
            >
              <span className={styles.rowTitle}>
                {recipe.title}
                {recipe.sourceType === 'starter' && <span className={styles.badge}>starter</span>}
              </span>
              <span className={styles.rowMeta}>
                Serves {recipe.servings} · {recipe.mealTypes.join(', ')}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </div>
  )
}
