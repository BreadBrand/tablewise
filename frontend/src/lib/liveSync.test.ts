import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { GroceryListItem } from './api'
import { HIGHLIGHT_MS, liveSync } from './liveSync'

function item(id: string, name = 'milk'): GroceryListItem {
  return { id, ingredientName: name, quantity: 1, unit: 'cup', isChecked: false, isManual: false, quantityUpdatedSinceChecked: false }
}

describe('liveSync store', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    liveSync.reset()
  })
  afterEach(() => {
    liveSync.reset()
    vi.useRealTimers()
  })

  it('highlights added and changed items for the plan, then clears them', () => {
    liveSync.announce('p1', { added: [item('a')], removed: [], changed: [item('b')], unitChanged: [] })

    expect([...(liveSync.getSnapshot().highlights.get('p1') ?? [])].sort()).toEqual(['a', 'b'])

    vi.advanceTimersByTime(HIGHLIGHT_MS)
    expect(liveSync.getSnapshot().highlights.get('p1')?.size ?? 0).toBe(0)
  })

  it('does not highlight removed items (they are gone)', () => {
    liveSync.announce('p1', { added: [], removed: [item('a')], changed: [], unitChanged: [] })
    expect(liveSync.getSnapshot().highlights.get('p1')?.size ?? 0).toBe(0)
  })

  it('shows a toast for adds and removes, with a fresh id each time', () => {
    liveSync.announce('p1', { added: [item('a', 'milk')], removed: [], changed: [], unitChanged: [] })
    const first = liveSync.getSnapshot().toast
    expect(first?.text).toBe('Milk added')

    liveSync.announce('p1', { added: [item('b', 'eggs')], removed: [], changed: [], unitChanged: [] })
    const second = liveSync.getSnapshot().toast
    expect(second?.text).toBe('Eggs added')
    expect(second?.id).not.toBe(first?.id)
  })

  it('shows no toast for a check-off, only a highlight', () => {
    liveSync.announce('p1', { added: [], removed: [], changed: [item('a')], unitChanged: [] })
    expect(liveSync.getSnapshot().toast).toBeNull()
    expect(liveSync.getSnapshot().highlights.get('p1')?.has('a')).toBe(true)
  })

  it('dismissToast only clears the toast it was given the id of', () => {
    liveSync.showToast('one')
    const id = liveSync.getSnapshot().toast!.id
    liveSync.showToast('two')

    liveSync.dismissToast(id) // stale id: the newer toast must survive
    expect(liveSync.getSnapshot().toast?.text).toBe('two')

    liveSync.dismissToast(liveSync.getSnapshot().toast!.id)
    expect(liveSync.getSnapshot().toast).toBeNull()
  })

  it('notifies subscribers on change, and stops after unsubscribe', () => {
    const listener = vi.fn()
    const unsubscribe = liveSync.subscribe(listener)

    liveSync.showToast('hi')
    expect(listener).toHaveBeenCalledTimes(1)

    unsubscribe()
    liveSync.showToast('again')
    expect(listener).toHaveBeenCalledTimes(1)
  })

  it('returns a new snapshot object on every change (required by useSyncExternalStore)', () => {
    const before = liveSync.getSnapshot()
    liveSync.showToast('hi')
    expect(liveSync.getSnapshot()).not.toBe(before)
  })

  it('returns the same snapshot object between changes (required by useSyncExternalStore)', () => {
    liveSync.showToast('hi')
    const first = liveSync.getSnapshot()
    expect(liveSync.getSnapshot()).toBe(first)

    // A no-op dismiss (stale id) and a diff with nothing to show must not change the snapshot.
    liveSync.dismissToast(first.toast!.id + 100)
    liveSync.announce('p1', { added: [], removed: [], changed: [], unitChanged: [] })
    expect(liveSync.getSnapshot()).toBe(first)
  })

  it('gives a re-announced item a full highlight window from its own announce time', () => {
    liveSync.announce('p1', { added: [], removed: [], changed: [item('a')], unitChanged: [] })
    vi.advanceTimersByTime(1000)
    liveSync.announce('p1', { added: [], removed: [], changed: [item('a')], unitChanged: [] })

    vi.advanceTimersByTime(1000) // t=2000: the first announce's window is over, the second's is not
    expect(liveSync.getSnapshot().highlights.get('p1')?.has('a')).toBe(true)

    vi.advanceTimersByTime(1000) // t=3000
    expect(liveSync.getSnapshot().highlights.get('p1')?.size ?? 0).toBe(0)
  })

  it('reset clears pending highlight timers so they never fire afterwards', () => {
    liveSync.announce('p1', { added: [item('a')], removed: [], changed: [], unitChanged: [] })
    liveSync.reset()

    const afterReset = liveSync.getSnapshot()
    const listener = vi.fn()
    liveSync.subscribe(listener)
    expect(vi.getTimerCount()).toBe(0)

    vi.advanceTimersByTime(HIGHLIGHT_MS * 2)
    expect(listener).not.toHaveBeenCalled()
    expect(liveSync.getSnapshot()).toBe(afterReset)
  })
})
