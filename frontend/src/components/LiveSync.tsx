import { useEffect, useMemo, useRef } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useMatch, useNavigate } from 'react-router-dom'
import { Toast } from './Toast'
import { refreshGroceryList } from '../lib/groceryRefresh'
import { liveSync, useLiveSync } from '../lib/liveSync'
import { useHouseholdEvents, type HouseholdEventHandlers } from '../lib/useHouseholdEvents'

// Mounted once in the authenticated app shell: connects the household event
// stream, routes its events into the single refresh path, and renders the
// toast. Renders nothing else.
export function LiveSync() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const openPlanId = useMatch('/grocery-list/:planId')?.params.planId
  const { toast } = useLiveSync()

  // Whether a plan's page is open is judged when a deletion is handled, not
  // when the event arrived: a refresh can resolve long after the user has
  // moved on, and by then a captured value would be stale.
  const openPlanIdRef = useRef(openPlanId)
  useEffect(() => {
    openPlanIdRef.current = openPlanId
  })

  // Deleted lists whose cached copy is still being observed by a mounted page.
  const pendingDropsRef = useRef(new Set<string>())

  // A deleted list's cache entry is removed only once nothing observes it. An
  // observed query that is removed gets recreated by the page's next render and
  // refetched through its load-or-generate function, which would regenerate the
  // list that was just deleted.
  const dropDeletedLists = useMemo(
    () => () => {
      for (const planId of pendingDropsRef.current) {
        const key = ['groceryList', planId]
        if ((queryClient.getQueryCache().find({ queryKey: key, exact: true })?.getObserversCount() ?? 0) > 0) continue
        queryClient.removeQueries({ queryKey: key, exact: true })
        pendingDropsRef.current.delete(planId)
      }
    },
    [queryClient],
  )

  // Runs after each navigation has committed, i.e. once a page that was left
  // has unmounted and stopped observing.
  useEffect(() => {
    dropDeletedLists()
  }, [openPlanId, dropDeletedLists])

  const handlers = useMemo<HouseholdEventHandlers>(() => {
    function handleDeleted(planId: string) {
      // The cached copy is stale for everyone; drop it as soon as that is safe.
      pendingDropsRef.current.add(planId)
      dropDeletedLists()
      // Only the person looking at the deleted list needs to hear about it; on
      // any other screen it would be noise.
      if (planId !== openPlanIdRef.current) return
      // Leaving the list also makes any later deleted signal for it a no-op.
      openPlanIdRef.current = undefined
      liveSync.showToast('Grocery list deleted')
      navigate('/planner', { replace: true })
    }

    async function refresh(planId: string) {
      if ((await refreshGroceryList(queryClient, planId)) === 'deleted') handleDeleted(planId)
    }

    return {
      onGroceryListChanged: (planId) => {
        void refresh(planId)
      },
      onGroceryListDeleted: handleDeleted,
      onCatchUp: () => {
        for (const query of queryClient.getQueryCache().findAll({ queryKey: ['groceryList'] })) {
          void refresh(String(query.queryKey[1]))
        }
      },
    }
  }, [queryClient, navigate, dropDeletedLists])

  useHouseholdEvents(true, handlers)

  return <Toast toast={toast} onDismiss={liveSync.dismissToast} />
}
