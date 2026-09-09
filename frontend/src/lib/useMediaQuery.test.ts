import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useMediaQuery } from './useMediaQuery'

type Listener = (e: MediaQueryListEvent) => void

function mockMatchMedia(initialMatches: boolean) {
  let matches = initialMatches
  const listeners: Listener[] = []
  const mql = {
    get matches() {
      return matches
    },
    media: '(max-width: 768px)',
    addEventListener: (_: string, listener: Listener) => listeners.push(listener),
    removeEventListener: (_: string, listener: Listener) => {
      const i = listeners.indexOf(listener)
      if (i !== -1) listeners.splice(i, 1)
    },
  }
  const fire = (next: boolean) => {
    matches = next
    listeners.forEach((l) => l({ matches: next } as MediaQueryListEvent))
  }
  return { mql, fire }
}

describe('useMediaQuery', () => {
  const originalMatchMedia = window.matchMedia

  afterEach(() => {
    window.matchMedia = originalMatchMedia
  })

  it('reflects the initial match state', () => {
    const { mql } = mockMatchMedia(true)
    window.matchMedia = vi.fn().mockReturnValue(mql)

    const { result } = renderHook(() => useMediaQuery('(max-width: 768px)'))

    expect(result.current).toBe(true)
  })

  it('updates when the media query result changes', () => {
    const { mql, fire } = mockMatchMedia(false)
    window.matchMedia = vi.fn().mockReturnValue(mql)

    const { result } = renderHook(() => useMediaQuery('(max-width: 768px)'))
    expect(result.current).toBe(false)

    act(() => fire(true))

    expect(result.current).toBe(true)
  })

  it('defaults to false when matchMedia is unavailable (e.g. this test environment)', () => {
    // @ts-expect-error -- simulating an environment without matchMedia support
    window.matchMedia = undefined

    const { result } = renderHook(() => useMediaQuery('(max-width: 768px)'))

    expect(result.current).toBe(false)
  })
})
