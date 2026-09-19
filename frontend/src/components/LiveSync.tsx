import { useMemo } from 'react'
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

  const handlers = useMemo<HouseholdEventHandlers>(() => {
    // Only the person looking at the deleted list needs to hear about it; on
    // any other screen it would be noise.
    function handleDeleted(planId: string) {
      if (planId !== openPlanId) return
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
  }, [queryClient, navigate, openPlanId])

  useHouseholdEvents(true, handlers)

  return <Toast toast={toast} onDismiss={liveSync.dismissToast} />
}
