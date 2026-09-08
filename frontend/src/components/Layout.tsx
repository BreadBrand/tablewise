import { Link, Outlet, useNavigate } from 'react-router-dom'
import { useAuth } from '../lib/AuthContext'

export function Layout() {
  const { isAuthenticated, logout } = useAuth()
  const navigate = useNavigate()

  async function handleLogout() {
    await logout()
    navigate('/login')
  }

  return (
    <div>
      <nav style={{ display: 'flex', gap: '1rem', padding: '1rem', borderBottom: '1px solid #ccc' }}>
        <Link to="/recipes">Tablewise</Link>
        {isAuthenticated && (
          <>
            <Link to="/planner">Planner</Link>
            <Link to="/recipes/new" style={{ marginLeft: 'auto' }}>
              New recipe
            </Link>
            <button type="button" onClick={handleLogout}>
              Log out
            </button>
          </>
        )}
      </nav>
      <main style={{ padding: '1rem' }}>
        <Outlet />
      </main>
    </div>
  )
}
