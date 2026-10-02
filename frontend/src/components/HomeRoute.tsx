import { Navigate } from 'react-router-dom'
import { useAuth } from '../lib/AuthContext'
import { OvenLoader } from './OvenLoader'
import { LandingPage } from '../pages/LandingPage'

// "/" is the public marketing landing page for a logged-out visitor, but a
// returning logged-in user shouldn't see a sales pitch every time they open
// the app -- send them straight to their recipes instead, same as if they'd
// hit any other authenticated route.
export function HomeRoute() {
  const { isAuthenticated, isLoading } = useAuth()

  if (isLoading) return <OvenLoader />
  if (isAuthenticated) return <Navigate to="/recipes" replace />

  return <LandingPage />
}
