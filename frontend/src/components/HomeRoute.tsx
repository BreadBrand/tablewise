import { Navigate } from 'react-router-dom'
import { useAuth } from '../lib/AuthContext'
import { useBootOvenVisible } from '../lib/useBootOvenVisible'
import { OvenLoader } from './OvenLoader'
import { LandingPage } from '../pages/LandingPage'

export function HomeRoute() {
  const { isAuthenticated, isLoading } = useAuth()
  const showOven = useBootOvenVisible(isLoading)

  if (showOven) return <OvenLoader />
  if (isAuthenticated) return <Navigate to="/recipes" replace />

  return <LandingPage />
}
