import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useMinimumLoading } from './useMinimumLoading'

describe('useMinimumLoading', () => {
  let now = 0

  beforeEach(() => {
    vi.useFakeTimers()
    now = 0
    vi.spyOn(performance, 'now').mockImplementation(() => now)
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  function advance(ms: number) {
    now += ms
    act(() => {
      vi.advanceTimersByTime(ms)
    })
  }

  it('keeps showing after loading ends until the minimum has passed since page start', () => {
    now = 200
    const { result, rerender } = renderHook(({ loading }) => useMinimumLoading(loading, 1000), {
      initialProps: { loading: true },
    })
    expect(result.current).toBe(true)

    rerender({ loading: false }) // data arrived at 200ms
    expect(result.current).toBe(true)

    advance(799)
    expect(result.current).toBe(true)
    advance(1)
    expect(result.current).toBe(false)
  })

  it('adds no delay when the page was already open longer than the minimum', () => {
    now = 3000
    const { result, rerender } = renderHook(({ loading }) => useMinimumLoading(loading, 1000), {
      initialProps: { loading: true },
    })
    expect(result.current).toBe(true)

    rerender({ loading: false })
    expect(result.current).toBe(false)
  })

  it('never holds a mount that was not loading', () => {
    now = 100
    const { result } = renderHook(() => useMinimumLoading(false, 1000))

    expect(result.current).toBe(false)
  })
})
