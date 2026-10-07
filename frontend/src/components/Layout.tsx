import { useCallback, useState } from 'react'
import { Link, NavLink, Outlet, useMatch, useNavigate } from 'react-router-dom'
import { useAuth } from '../lib/AuthContext'
import { useMediaQuery } from '../lib/useMediaQuery'
import { MenuIcon } from './Icon'
import { LiveSync } from './LiveSync'
import { SideDrawer } from './SideDrawer'
import styles from './Layout.module.css'

export function Layout() {
  const { isAuthenticated, logout } = useAuth()
  const navigate = useNavigate()
  const isPlanner = useMatch('/planner') !== null
  const isPhone = useMediaQuery('(max-width: 639px)')
  const [isMenuOpen, setIsMenuOpen] = useState(false)
  const closeMenu = useCallback(() => setIsMenuOpen(false), [])

  async function handleLogout() {
    closeMenu()
    await logout()
    navigate('/')
  }

  const showMenu = isAuthenticated && isPhone
  const showBar = isAuthenticated && !isPhone

  return (
    <div className={isPlanner ? styles.pinned : undefined}>
      <nav className={styles.nav}>
        <Link to="/recipes" className={styles.brand}>
          <img src="/logo-1.svg" alt="" width="28" height="18" className={styles.mark} />
          Tablewise
        </Link>
        {showMenu && (
          <button
            type="button"
            className={styles.menuButton}
            aria-label="Menu"
            aria-haspopup="dialog"
            aria-expanded={isMenuOpen}
            onClick={() => setIsMenuOpen(true)}
          >
            <MenuIcon />
          </button>
        )}
        {showBar && (
          <>
            <div className={styles.links}>
              <Link to="/recipes" className={styles.link}>
                Recipes
              </Link>
              <Link to="/planner" className={styles.link}>
                Planner
              </Link>
              <Link to="/settings" className={styles.link}>
                Settings
              </Link>
            </div>
            <div className={styles.spacer}>
              <Link to="/recipes/new" className={`btn ${styles.newRecipe}`}>
                New recipe
              </Link>
              <button type="button" className={styles.logout} onClick={handleLogout}>
                Log out
              </button>
            </div>
          </>
        )}
      </nav>
      {showMenu && (
        <SideDrawer isOpen={isMenuOpen} onClose={closeMenu} title="Menu">
          <nav aria-label="Main menu" className={styles.drawerNav}>
            <NavLink to="/recipes" className={styles.drawerLink} onClick={closeMenu}>
              Recipes
            </NavLink>
            <NavLink to="/planner" className={styles.drawerLink} onClick={closeMenu}>
              Planner
            </NavLink>
            <NavLink to="/settings" className={styles.drawerLink} onClick={closeMenu}>
              Settings
            </NavLink>
            <Link to="/recipes/new" className={`btn ${styles.drawerNewRecipe}`} onClick={closeMenu}>
              New recipe
            </Link>
            <button type="button" className={`secondary ${styles.drawerLogout}`} onClick={handleLogout}>
              Log out
            </button>
          </nav>
        </SideDrawer>
      )}
      <main className={styles.main}>
        <Outlet />
      </main>
      {isAuthenticated && <LiveSync />}
    </div>
  )
}
