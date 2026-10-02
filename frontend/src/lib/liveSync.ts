import { useSyncExternalStore } from 'react'
import { describeDiff, type GroceryListDiff } from './diffGroceryList'

export const HIGHLIGHT_MS = 2000

export interface LiveSyncSnapshot {
  highlights: ReadonlyMap<string, ReadonlySet<string>>
  toast: { id: number; text: string } | null
}

function withIds(map: ReadonlyMap<string, ReadonlySet<string>>, planId: string, ids: string[]) {
  const next = new Map(map)
  next.set(planId, new Set([...(map.get(planId) ?? []), ...ids]))
  return next
}

function withoutIds(map: ReadonlyMap<string, ReadonlySet<string>>, planId: string, ids: string[]) {
  const remaining = new Set(map.get(planId) ?? [])
  ids.forEach((id) => remaining.delete(id))
  const next = new Map(map)
  if (remaining.size === 0) next.delete(planId)
  else next.set(planId, remaining)
  return next
}

class LiveSyncStore {
  private snapshot: LiveSyncSnapshot = { highlights: new Map(), toast: null }
  private listeners = new Set<() => void>()
  private timers = new Map<string, ReturnType<typeof setTimeout>>()
  private toastId = 0

  subscribe = (listener: () => void) => {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  getSnapshot = () => this.snapshot

  announce = (planId: string, diff: GroceryListDiff) => {
    const ids = [...diff.added, ...diff.changed].map((item) => item.id)
    if (ids.length > 0) {
      this.set({ ...this.snapshot, highlights: withIds(this.snapshot.highlights, planId, ids) })
      ids.forEach((id) => {
        const key = `${planId}\n${id}`
        clearTimeout(this.timers.get(key))
        this.timers.set(
          key,
          setTimeout(() => {
            this.timers.delete(key)
            this.set({ ...this.snapshot, highlights: withoutIds(this.snapshot.highlights, planId, [id]) })
          }, HIGHLIGHT_MS),
        )
      })
    }

    const text = describeDiff(diff)
    if (text) this.showToast(text)
  }

  showToast = (text: string) => {
    this.toastId += 1
    this.set({ ...this.snapshot, toast: { id: this.toastId, text } })
  }

  dismissToast = (id: number) => {
    if (this.snapshot.toast?.id === id) this.set({ ...this.snapshot, toast: null })
  }

  reset = () => {
    this.timers.forEach((timer) => clearTimeout(timer))
    this.timers.clear()
    this.snapshot = { highlights: new Map(), toast: null }
    this.listeners.forEach((listener) => listener())
  }

  private set(next: LiveSyncSnapshot) {
    this.snapshot = next
    this.listeners.forEach((listener) => listener())
  }
}

export const liveSync = new LiveSyncStore()

export function useLiveSync(): LiveSyncSnapshot {
  return useSyncExternalStore(liveSync.subscribe, liveSync.getSnapshot)
}
