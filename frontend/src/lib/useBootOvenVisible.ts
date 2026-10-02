import { useEffect, useState } from 'react'

export const OVEN_DELAY_MS = 250
export const OVEN_MIN_VISIBLE_MS = 500
const OVEN_RELEASE_MS = OVEN_DELAY_MS + OVEN_MIN_VISIBLE_MS

export function useBootOvenVisible(isLoading: boolean) {
  const [loadEndedAt, setLoadEndedAt] = useState<number | null>(() => (isLoading ? null : performance.now()))
  const [released, setReleased] = useState(false)

  if (!isLoading && loadEndedAt === null) setLoadEndedAt(performance.now())

  const held =
    loadEndedAt !== null && loadEndedAt >= OVEN_DELAY_MS && loadEndedAt < OVEN_RELEASE_MS && !released

  useEffect(() => {
    if (!held) return
    const timer = setTimeout(() => setReleased(true), OVEN_RELEASE_MS - performance.now())
    return () => clearTimeout(timer)
  }, [held])

  return isLoading || held
}
