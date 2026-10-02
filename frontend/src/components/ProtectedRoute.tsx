import { Navigate, Outlet } from 'react-router-dom'
import { useAuth } from '../lib/AuthContext'
import { MIN_LOADER_MS, useMinimumLoading } from '../lib/useMinimumLoading'
import { OvenLoader } from './OvenLoader'

export function ProtectedRoute() {
  const { isAuthenticated, isLoading } = useAuth()
  const showLoader = useMinimumLoading(isLoading, MIN_LOADER_MS)

  if (showLoader) return <OvenLoader belowHeader />
  if (!isAuthenticated) return <Navigate to="/login" replace />

  return <Outlet />
}
