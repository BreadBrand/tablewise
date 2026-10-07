import { Link, Outlet, useMatch, useNavigate } from 'react-router-dom'
import { useAuth } from '../lib/AuthContext'
import { LiveSync } from './LiveSync'
import styles from './Layout.module.css'

export function Layout() {
  const { isAuthenticated, logout } = useAuth()
  const navigate = useNavigate()
  const isPlanner = useMatch('/planner') !== null

  async function handleLogout() {
    await logout()
    navigate('/')
  }

  return (
    <div className={isPlanner ? styles.pinned : undefined}>
      <nav className={styles.nav}>
        <Link to="/recipes" className={styles.brand}>
          <img src="/logo-1.svg" alt="" width="28" height="18" className={styles.mark} />
          Tablewise
        </Link>
        {isAuthenticated && (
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
      <main className={styles.main}>
        <Outlet />
      </main>
      {isAuthenticated && <LiveSync />}
    </div>
  )
}
