import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useBootOvenVisible } from './useBootOvenVisible'

let clock = 0

function advanceTo(ms: number) {
  act(() => {
    vi.advanceTimersByTime(ms - clock)
    clock = ms
  })
}

describe('useBootOvenVisible', () => {
  beforeEach(() => {
    clock = 0
    vi.useFakeTimers()
    vi.spyOn(performance, 'now').mockImplementation(() => clock)
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('shows the oven while loading', () => {
    const { result } = renderHook(() => useBootOvenVisible(true))

    expect(result.current).toBe(true)
  })

  it('never shows the oven when the load ends before the delay', () => {
    const { result, rerender } = renderHook(({ loading }) => useBootOvenVisible(loading), {
      initialProps: { loading: true },
    })

    advanceTo(150)
    rerender({ loading: false })

    expect(result.current).toBe(false)
  })

  it('holds the oven until 750ms when the load ends after it appeared', () => {
    const { result, rerender } = renderHook(({ loading }) => useBootOvenVisible(loading), {
      initialProps: { loading: true },
    })

    advanceTo(210)
    rerender({ loading: false })
    expect(result.current).toBe(true)

    advanceTo(749)
    expect(result.current).toBe(true)

    advanceTo(750)
    expect(result.current).toBe(false)
  })

  it('releases the oven the moment a long load ends', () => {
    const { result, rerender } = renderHook(({ loading }) => useBootOvenVisible(loading), {
      initialProps: { loading: true },
    })

    advanceTo(2000)
    rerender({ loading: false })

    expect(result.current).toBe(false)
  })

  it('does not hold the oven for a route mounted after the boot window', () => {
    clock = 5000
    const { result } = renderHook(() => useBootOvenVisible(false))

    expect(result.current).toBe(false)
  })
})
