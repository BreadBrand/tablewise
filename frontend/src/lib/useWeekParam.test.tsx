import { act, renderHook } from '@testing-library/react'
import { MemoryRouter, useLocation } from 'react-router-dom'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useWeekParam } from './useWeekParam'

function wrapperFor(entry: string) {
  return function Wrapper({ children }: { children: ReactNode }) {
    return <MemoryRouter initialEntries={[entry]}>{children}</MemoryRouter>
  }
}

function useWeekAndSearch() {
  const [weekStart, setWeekStart] = useWeekParam()
  const location = useLocation()
  return { weekStart, setWeekStart, search: location.search }
}

describe('useWeekParam', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-10-07T12:00:00Z'))
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('defaults to the current week when the URL has no week', () => {
    const { result } = renderHook(useWeekAndSearch, { wrapper: wrapperFor('/planner') })

    expect(result.current.weekStart).toBe('2026-10-04')
  })

  it('reads the week from the URL', () => {
    const { result } = renderHook(useWeekAndSearch, { wrapper: wrapperFor('/planner?week=2026-11-08') })

    expect(result.current.weekStart).toBe('2026-11-08')
  })

  it('moves a date in the middle of a week back to that week’s Sunday', () => {
    const { result } = renderHook(useWeekAndSearch, { wrapper: wrapperFor('/planner?week=2026-11-11') })

    expect(result.current.weekStart).toBe('2026-11-08')
  })

  it.each(['nonsense', '2026-13-45', '', '2026-1-5'])('falls back to the current week for %j', (value) => {
    const { result } = renderHook(useWeekAndSearch, { wrapper: wrapperFor(`/planner?week=${value}`) })

    expect(result.current.weekStart).toBe('2026-10-04')
  })

  it('puts a chosen week in the URL', () => {
    const { result } = renderHook(useWeekAndSearch, { wrapper: wrapperFor('/planner') })

    act(() => result.current.setWeekStart('2026-10-18'))

    expect(result.current.weekStart).toBe('2026-10-18')
    expect(result.current.search).toBe('?week=2026-10-18')
  })

  it('keeps other query parameters when the week changes', () => {
    const { result } = renderHook(useWeekAndSearch, { wrapper: wrapperFor('/planner?foo=bar') })

    act(() => result.current.setWeekStart('2026-10-18'))

    expect(new URLSearchParams(result.current.search).get('foo')).toBe('bar')
    expect(new URLSearchParams(result.current.search).get('week')).toBe('2026-10-18')
  })
})
