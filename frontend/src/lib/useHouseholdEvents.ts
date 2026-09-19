import { useEffect, useRef } from 'react'
import * as api from './api'

export interface HouseholdEventHandlers {
  onGroceryListChanged: (planId: string) => void
  onGroceryListDeleted: (planId: string) => void
  /** The stream (re)opened or the page became visible: anything may have been missed. */
  onCatchUp: () => void
}

const WATCHDOG_MS = 60_000
const BACKOFF_BASE_MS = 1_000
const BACKOFF_MAX_MS = 30_000

/** Exponential backoff from 1 s to a 30 s cap, with jitter between half and full. */
export function backoffDelay(attempt: number, random: () => number = Math.random): number {
  const ceiling = Math.min(BACKOFF_MAX_MS, BACKOFF_BASE_MS * 2 ** attempt)
  return ceiling / 2 + random() * (ceiling / 2)
}

// Owns the household event stream: ticket fetch, EventSource, reconnect,
// watchdog, and dispatch. It knows nothing about the grocery list itself.
//
// The browser's built-in EventSource reconnect can't be used: it retries the
// same URL, whose single-use ticket is already spent, gets a 401, and gives up.
// So every error closes the stream and reopens with a fresh ticket.
export function useHouseholdEvents(enabled: boolean, handlers: HouseholdEventHandlers) {
  const handlersRef = useRef(handlers)
  useEffect(() => {
    handlersRef.current = handlers
  })

  useEffect(() => {
    // jsdom and very old browsers have no EventSource; live sync is an
    // enhancement, so just don't run.
    if (!enabled || typeof EventSource === 'undefined') return

    let stopped = false
    let source: EventSource | null = null
    let attempt = 0
    let retryTimer: ReturnType<typeof setTimeout> | undefined
    let watchdogTimer: ReturnType<typeof setTimeout> | undefined

    function armWatchdog() {
      clearTimeout(watchdogTimer)
      watchdogTimer = setTimeout(reconnect, WATCHDOG_MS)
    }

    function reconnect() {
      if (stopped) return
      source?.close()
      source = null
      clearTimeout(watchdogTimer)
      clearTimeout(retryTimer)
      retryTimer = setTimeout(connect, backoffDelay(attempt))
      attempt += 1
    }

    function dispatch(e: MessageEvent, kind: 'changed' | 'deleted') {
      armWatchdog()
      let payload: { planId?: unknown; origin?: unknown } | null
      try {
        payload = JSON.parse(e.data)
      } catch {
        return
      }
      if (typeof payload?.planId !== 'string' || !payload.planId) return
      // Our own edit echoed back: our mutation already refetches.
      if (payload.origin && payload.origin === api.clientId) return
      if (kind === 'changed') handlersRef.current.onGroceryListChanged(payload.planId)
      else handlersRef.current.onGroceryListDeleted(payload.planId)
    }

    async function connect() {
      if (stopped) return

      let ticket: string
      try {
        ticket = (await api.getEventsTicket()).ticket
      } catch (err) {
        if (err instanceof api.ApiError && err.status === 404) {
          stopped = true // a backend without live sync; don't keep asking
          return
        }
        reconnect()
        return
      }
      if (stopped) return

      const es = new EventSource(api.eventsUrl(ticket))
      source = es
      es.onopen = () => {
        attempt = 0
        armWatchdog()
        handlersRef.current.onCatchUp()
      }
      es.onerror = () => {
        if (source === es) reconnect()
      }
      es.addEventListener('ping', armWatchdog)
      es.addEventListener('groceryList.changed', (e) => dispatch(e as MessageEvent, 'changed'))
      es.addEventListener('groceryList.deleted', (e) => dispatch(e as MessageEvent, 'deleted'))
    }

    // An independent second catch-up trigger: if the OS never fires a focus
    // event on resume, the stream reopening still catches the screen up.
    function onVisibility() {
      if (document.visibilityState === 'visible') handlersRef.current.onCatchUp()
    }
    document.addEventListener('visibilitychange', onVisibility)

    void connect()

    return () => {
      stopped = true
      source?.close()
      clearTimeout(retryTimer)
      clearTimeout(watchdogTimer)
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [enabled])
}
