import { Navigate, Outlet } from 'react-router-dom'
import { useAuth } from '../lib/AuthContext'
import { useBootOvenVisible } from '../lib/useBootOvenVisible'
import { OvenLoader } from './OvenLoader'

export function ProtectedRoute() {
  const { isAuthenticated, isLoading } = useAuth()
  const showOven = useBootOvenVisible(isLoading)

  if (showOven) return <OvenLoader belowHeader />
  if (!isAuthenticated) return <Navigate to="/login" replace />

  return <Outlet />
}
