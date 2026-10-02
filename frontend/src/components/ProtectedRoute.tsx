import { Navigate, Outlet } from 'react-router-dom'
import { useAuth } from '../lib/AuthContext'
import { OvenLoader } from './OvenLoader'

export function ProtectedRoute() {
  const { isAuthenticated, isLoading } = useAuth()

  if (isLoading) return <OvenLoader belowHeader />
  if (!isAuthenticated) return <Navigate to="/login" replace />

  return <Outlet />
}
