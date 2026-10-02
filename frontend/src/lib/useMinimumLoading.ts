import { useEffect, useState } from 'react'

// Shortest time (ms since page start) the cold-start oven stays up, so it
// registers instead of flashing.
export const MIN_LOADER_MS = 1000

// Holds a loader on screen until `minMs` has passed since the page started
// loading, once it has actually been showing -- so a fast session check
// doesn't flash the oven for a split second and vanish. performance.now() is
// measured from navigation start, so a slow cold load adds no artificial
// delay (the time was already spent), and later in-app navigations (well past
// `minMs`) are unaffected. A mount that never saw `isLoading` is never held.
export function useMinimumLoading(isLoading: boolean, minMs: number): boolean {
  const [sawLoading, setSawLoading] = useState(isLoading)
  const [elapsed, setElapsed] = useState(() => performance.now() >= minMs)

  if (isLoading && !sawLoading) setSawLoading(true)

  useEffect(() => {
    if (elapsed) return
    const timer = setTimeout(() => setElapsed(true), Math.max(0, minMs - performance.now()))
    return () => clearTimeout(timer)
  }, [elapsed, minMs])

  return isLoading || (sawLoading && !elapsed)
}
