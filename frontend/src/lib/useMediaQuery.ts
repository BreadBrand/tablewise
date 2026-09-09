import { useEffect, useState } from 'react'

// Drives PlannerPage's choice between the desktop grid and the mobile
// day-stack view (see MobilePlannerView). Defaults to false when
// matchMedia isn't available -- jsdom (this project's test environment)
// doesn't implement it, so existing desktop-oriented tests keep passing
// without needing to mock this hook.
export function useMediaQuery(query: string): boolean {
  const [matches, setMatches] = useState(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false
    return window.matchMedia(query).matches
  })

  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return
    const mql = window.matchMedia(query)
    const listener = (e: MediaQueryListEvent) => setMatches(e.matches)
    setMatches(mql.matches)
    mql.addEventListener('change', listener)
    return () => mql.removeEventListener('change', listener)
  }, [query])

  return matches
}
