import { useEffect, useState } from 'react'
import { Outlet, useMatch } from 'react-router-dom'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import * as api from '../lib/api'
import { RecipeBrowserList } from '../components/RecipeBrowserList'
import { BottomSheet } from '../components/BottomSheet'
import { MenuIcon } from '../components/Icon'
import { useMediaQuery } from '../lib/useMediaQuery'
import styles from './RecipesLayout.module.css'

export function RecipesLayout() {
  const [search, setSearch] = useState('')
  const [mealType, setMealType] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')

  useEffect(() => {
    const timeout = setTimeout(() => setDebouncedSearch(search), 250)
    return () => clearTimeout(timeout)
  }, [search])

  const {
    data: recipes = [],
    isLoading,
    error: queryError,
  } = useQuery({
    queryKey: ['recipes', { search: debouncedSearch, mealType }],
    queryFn: () => api.listRecipes({ search: debouncedSearch, mealType }),
    placeholderData: keepPreviousData,
  })
  const error = queryError ? 'Could not load recipes.' : null

  const activeId = useMatch('/recipes/:id')?.params.id ?? null
  const isMobile = useMediaQuery('(max-width: 768px)')
  const [isDrawerOpen, setIsDrawerOpen] = useState(false)

  const listProps = {
    recipes,
    isLoading,
    error,
    search,
    onSearchChange: setSearch,
    mealType,
    onMealTypeChange: setMealType,
    activeId,
  }

  if (isMobile) {
    return (
      <>
        <h1>Recipes</h1>
        <div className={styles.mobileRoot}>
          <button
            type="button"
            className={styles.browseButton}
            onClick={() => setIsDrawerOpen(true)}
            aria-label="Browse recipes"
          >
            <MenuIcon />
          </button>
          <div className={styles.mobileDetail}>
            <Outlet />
          </div>
          <BottomSheet isOpen={isDrawerOpen} onClose={() => setIsDrawerOpen(false)} title="Recipes">
            <RecipeBrowserList {...listProps} onSelect={() => setIsDrawerOpen(false)} />
          </BottomSheet>
        </div>
      </>
    )
  }

  return (
    <div className={styles.desktopRoot}>
      <h1>Recipes</h1>
      <div className={styles.desktopBody}>
        <aside className={styles.sidebar}>
          <RecipeBrowserList {...listProps} />
        </aside>
        <div className={styles.detail}>
          <Outlet />
        </div>
      </div>
    </div>
  )
}
