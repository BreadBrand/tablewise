import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as api from './api'
import { backoffDelay, useHouseholdEvents, type HouseholdEventHandlers } from './useHouseholdEvents'

vi.mock('./api', async () => {
  const actual = await vi.importActual<typeof api>('./api')
  return {
    ...actual,
    getEventsTicket: vi.fn(),
    eventsUrl: vi.fn((ticket: string) => `/events?ticket=${ticket}`),
  }
})

const mockedTicket = vi.mocked(api.getEventsTicket)

class FakeEventSource {
  static instances: FakeEventSource[] = []
  url: string
  onopen: (() => void) | null = null
  onerror: (() => void) | null = null
  closed = false
  private listeners = new Map<string, Array<(e: MessageEvent) => void>>()

  constructor(url: string) {
    this.url = url
    FakeEventSource.instances.push(this)
  }
  addEventListener(type: string, fn: (e: MessageEvent) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn])
  }
  close() {
    this.closed = true
  }
  emit(type: string, data: unknown = {}) {
    this.emitRaw(type, JSON.stringify(data))
  }
  emitRaw(type: string, raw: string) {
    const event = { data: raw } as MessageEvent
    this.listeners.get(type)?.forEach((fn) => fn(event))
  }
}

function makeHandlers(): HouseholdEventHandlers {
  return { onGroceryListChanged: vi.fn(), onGroceryListDeleted: vi.fn(), onCatchUp: vi.fn() }
}

// Lets the ticket promise resolve and the EventSource get constructed.
async function flush() {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0)
  })
}

async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms)
  })
}

const current = () => FakeEventSource.instances[FakeEventSource.instances.length - 1]

describe('useHouseholdEvents', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    FakeEventSource.instances = []
    vi.stubGlobal('EventSource', FakeEventSource)
    vi.spyOn(Math, 'random').mockReturnValue(0) // no jitter: delay is half the ceiling
    mockedTicket.mockReset()
    mockedTicket.mockResolvedValue({ ticket: 't1' })
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('fetches a ticket and opens the stream with it', async () => {
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()

    expect(mockedTicket).toHaveBeenCalledTimes(1)
    expect(FakeEventSource.instances).toHaveLength(1)
    expect(current().url).toBe('/events?ticket=t1')
  })

  it('does nothing while disabled, and closes the stream when unmounted', async () => {
    const { rerender, unmount } = renderHook(({ on }) => useHouseholdEvents(on, makeHandlers()), {
      initialProps: { on: false },
    })
    await flush()
    expect(mockedTicket).not.toHaveBeenCalled()

    rerender({ on: true })
    await flush()
    const es = current()
    unmount()
    expect(es.closed).toBe(true)
  })

  it('does nothing where EventSource does not exist', async () => {
    vi.stubGlobal('EventSource', undefined)
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    expect(mockedTicket).not.toHaveBeenCalled()
  })

  it('runs catch-up each time the stream opens', async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    act(() => current().onopen?.())
    expect(handlers.onCatchUp).toHaveBeenCalledTimes(1)
  })

  it('dispatches changed and deleted events from other tabs', async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    act(() => current().emit('groceryList.changed', { planId: 'p1', origin: 'someone-else' }))
    act(() => current().emit('groceryList.deleted', { planId: 'p2', origin: '' }))

    expect(handlers.onGroceryListChanged).toHaveBeenCalledWith('p1')
    expect(handlers.onGroceryListDeleted).toHaveBeenCalledWith('p2')
  })

  it("ignores this tab's own echo", async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    act(() => current().emit('groceryList.changed', { planId: 'p1', origin: api.clientId }))

    expect(handlers.onGroceryListChanged).not.toHaveBeenCalled()
  })

  it('ignores malformed events', async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    act(() => current().emit('groceryList.changed', { nothing: true }))

    expect(handlers.onGroceryListChanged).not.toHaveBeenCalled()
  })

  it('ignores a null payload and a non-string planId without throwing', async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    act(() => current().emitRaw('groceryList.changed', 'null'))
    act(() => current().emit('groceryList.changed', { planId: 42, origin: 'someone-else' }))
    act(() => current().emit('groceryList.deleted', { planId: { id: 'p1' } }))
    act(() => current().emit('groceryList.deleted', 'a string'))

    expect(handlers.onGroceryListChanged).not.toHaveBeenCalled()
    expect(handlers.onGroceryListDeleted).not.toHaveBeenCalled()
  })

  it('reconnects with a fresh ticket after an error', async () => {
    mockedTicket.mockResolvedValueOnce({ ticket: 't1' }).mockResolvedValueOnce({ ticket: 't2' })
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    const first = current()

    act(() => first.onerror?.())
    expect(first.closed).toBe(true)

    await advance(500) // attempt 0, no jitter
    expect(FakeEventSource.instances).toHaveLength(2)
    expect(current().url).toBe('/events?ticket=t2')
  })

  it('reconnects when nothing, not even a ping, arrives for 60 seconds', async () => {
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    act(() => current().onopen?.())

    await advance(60_000)
    expect(FakeEventSource.instances[0].closed).toBe(true)

    await advance(500)
    expect(FakeEventSource.instances).toHaveLength(2)
  })

  it('a ping resets the watchdog', async () => {
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    act(() => current().onopen?.())

    await advance(50_000)
    act(() => current().emit('ping'))
    await advance(50_000) // 100 s in, but only 50 s since the ping

    expect(FakeEventSource.instances).toHaveLength(1)
    expect(FakeEventSource.instances[0].closed).toBe(false)
  })

  it('retries a failed ticket request with backoff', async () => {
    mockedTicket.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ ticket: 't2' })
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    expect(FakeEventSource.instances).toHaveLength(0)

    await advance(500)
    expect(current().url).toBe('/events?ticket=t2')
  })

  it('stops for the session when the backend has no live sync (404)', async () => {
    mockedTicket.mockRejectedValue(new api.ApiError(404, 'not_found', 'nope'))
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    await advance(5 * 60_000)

    expect(mockedTicket).toHaveBeenCalledTimes(1)
    expect(FakeEventSource.instances).toHaveLength(0)
  })

  it('runs catch-up when the page becomes visible', async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })

    expect(handlers.onCatchUp).toHaveBeenCalledTimes(1)
  })

  it('ignores invalid JSON without throwing', async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    act(() => current().emitRaw('groceryList.changed', '{not json'))
    act(() => current().emitRaw('groceryList.deleted', ''))

    expect(handlers.onGroceryListChanged).not.toHaveBeenCalled()
    expect(handlers.onGroceryListDeleted).not.toHaveBeenCalled()
  })

  it('does not reconnect after unmount during a backoff wait', async () => {
    const { unmount } = renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    act(() => current().onerror?.()) // schedules a retry in 500 ms

    unmount()
    await advance(60_000)

    expect(mockedTicket).toHaveBeenCalledTimes(1)
    expect(FakeEventSource.instances).toHaveLength(1)
  })

  it('does not open a stream when unmounted while the ticket fetch is in flight', async () => {
    let resolveTicket!: (value: { ticket: string }) => void
    mockedTicket.mockReset()
    mockedTicket.mockReturnValue(new Promise((resolve) => (resolveTicket = resolve)))
    const { unmount } = renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    expect(mockedTicket).toHaveBeenCalledTimes(1)

    unmount()
    resolveTicket({ ticket: 't1' })
    await flush()
    await advance(60_000)

    expect(FakeEventSource.instances).toHaveLength(0)
  })

  it('does not retry when unmounted while a ticket fetch is failing', async () => {
    let rejectTicket!: (err: Error) => void
    mockedTicket.mockReset()
    mockedTicket.mockReturnValue(new Promise((_, reject) => (rejectTicket = reject)))
    const { unmount } = renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()

    unmount()
    rejectTicket(new Error('offline'))
    await flush()
    await advance(60_000)

    expect(mockedTicket).toHaveBeenCalledTimes(1)
    expect(FakeEventSource.instances).toHaveLength(0)
  })

  it('stops the watchdog when unmounted', async () => {
    const { unmount } = renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    act(() => current().onopen?.())

    unmount()
    await advance(5 * 60_000)

    expect(mockedTicket).toHaveBeenCalledTimes(1)
    expect(FakeEventSource.instances).toHaveLength(1)
  })

  it('removes the visibility listener on unmount', async () => {
    const handlers = makeHandlers()
    const { unmount } = renderHook(() => useHouseholdEvents(true, handlers))
    await flush()
    unmount()

    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })

    expect(handlers.onCatchUp).not.toHaveBeenCalled()
  })

  it('removes the visibility listener and closes the stream when enabled goes false', async () => {
    const handlers = makeHandlers()
    const { rerender } = renderHook(({ on }) => useHouseholdEvents(on, handlers), {
      initialProps: { on: true },
    })
    await flush()
    const es = current()

    rerender({ on: false })

    expect(es.closed).toBe(true)
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(handlers.onCatchUp).not.toHaveBeenCalled()
  })

  it('cancels a pending retry when enabled goes false, and reconnects when re-enabled', async () => {
    const { rerender } = renderHook(({ on }) => useHouseholdEvents(on, makeHandlers()), {
      initialProps: { on: true },
    })
    await flush()
    act(() => current().onerror?.()) // retry pending

    rerender({ on: false })
    await advance(60_000)
    expect(mockedTicket).toHaveBeenCalledTimes(1)
    expect(FakeEventSource.instances).toHaveLength(1)

    rerender({ on: true })
    await flush()
    expect(mockedTicket).toHaveBeenCalledTimes(2)
    expect(FakeEventSource.instances).toHaveLength(2)
    expect(current().closed).toBe(false)
  })

  it('calls the latest handlers without reopening the stream', async () => {
    const first = makeHandlers()
    const second = makeHandlers()
    const { rerender } = renderHook(({ h }) => useHouseholdEvents(true, h), {
      initialProps: { h: first },
    })
    await flush()
    const es = current()

    rerender({ h: second })
    act(() => es.emit('groceryList.changed', { planId: 'p1', origin: 'other' }))
    act(() => es.onopen?.())

    expect(mockedTicket).toHaveBeenCalledTimes(1)
    expect(FakeEventSource.instances).toHaveLength(1)
    expect(es.closed).toBe(false)
    expect(second.onGroceryListChanged).toHaveBeenCalledWith('p1')
    expect(second.onCatchUp).toHaveBeenCalledTimes(1)
    expect(first.onGroceryListChanged).not.toHaveBeenCalled()
    expect(first.onCatchUp).not.toHaveBeenCalled()
  })

  it('doubles the backoff across consecutive failed ticket requests', async () => {
    mockedTicket.mockReset()
    mockedTicket
      .mockRejectedValueOnce(new Error('offline'))
      .mockRejectedValueOnce(new Error('offline'))
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValue({ ticket: 't4' })
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    expect(mockedTicket).toHaveBeenCalledTimes(1)

    await advance(499)
    expect(mockedTicket).toHaveBeenCalledTimes(1)
    await advance(1) // 500 ms after the first failure
    expect(mockedTicket).toHaveBeenCalledTimes(2)

    await advance(999)
    expect(mockedTicket).toHaveBeenCalledTimes(2)
    await advance(1) // 1000 ms after the second
    expect(mockedTicket).toHaveBeenCalledTimes(3)

    await advance(1_999)
    expect(mockedTicket).toHaveBeenCalledTimes(3)
    await advance(1) // 2000 ms after the third
    expect(mockedTicket).toHaveBeenCalledTimes(4)
    expect(current().url).toBe('/events?ticket=t4')
  })

  it('resets the backoff once a stream opens', async () => {
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()

    act(() => current().onerror?.()) // attempt 0: retry in 500 ms
    await advance(500)
    act(() => current().onerror?.()) // attempt 1 without ever opening: retry in 1000 ms
    await advance(1_000)
    expect(FakeEventSource.instances).toHaveLength(3)

    act(() => current().onopen?.()) // healthy again
    act(() => current().onerror?.()) // would be 2000 ms had the backoff not reset
    await advance(500)

    expect(FakeEventSource.instances).toHaveLength(4)
  })

  it.each([401, 403])('keeps retrying with backoff after a %i ticket failure', async (status) => {
    mockedTicket.mockReset()
    mockedTicket
      .mockRejectedValueOnce(new api.ApiError(status, 'unauthorized', 'nope'))
      .mockResolvedValueOnce({ ticket: 't2' })
    renderHook(() => useHouseholdEvents(true, makeHandlers()))
    await flush()
    expect(FakeEventSource.instances).toHaveLength(0)

    await advance(500)

    expect(mockedTicket).toHaveBeenCalledTimes(2)
    expect(current().url).toBe('/events?ticket=t2')
  })

  it('does not run catch-up when the page becomes hidden', async () => {
    const handlers = makeHandlers()
    renderHook(() => useHouseholdEvents(true, handlers))
    await flush()

    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'))
    })

    expect(handlers.onCatchUp).not.toHaveBeenCalled()
  })
})

describe('backoffDelay', () => {
  it('doubles from 1s toward a 30s cap, with jitter between half and full', () => {
    expect(backoffDelay(0, () => 0)).toBe(500)
    expect(backoffDelay(0, () => 1)).toBe(1_000)
    expect(backoffDelay(2, () => 1)).toBe(4_000)
    expect(backoffDelay(20, () => 1)).toBe(30_000)
    expect(backoffDelay(20, () => 0)).toBe(15_000)
  })
})
