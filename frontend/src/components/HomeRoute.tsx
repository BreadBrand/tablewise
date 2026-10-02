import { Navigate } from 'react-router-dom'
import { useAuth } from '../lib/AuthContext'
import { OvenLoader } from './OvenLoader'
import { LandingPage } from '../pages/LandingPage'

export function HomeRoute() {
  const { isAuthenticated, isLoading } = useAuth()

  if (isLoading) return <OvenLoader />
  if (isAuthenticated) return <Navigate to="/recipes" replace />

  return <LandingPage />
}
