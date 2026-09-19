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

  const handlers = useMemo<HouseholdEventHandlers>(() => {
    // Only the person looking at the deleted list needs to hear about it; on
    // any other screen it would be noise.
    function handleDeleted(planId: string) {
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
  }, [queryClient, navigate])

  useHouseholdEvents(true, handlers)

  return <Toast toast={toast} onDismiss={liveSync.dismissToast} />
}
