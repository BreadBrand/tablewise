import { useEffect, useMemo, useRef } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useMatch, useNavigate } from 'react-router-dom'
import { Toast } from './Toast'
import { refreshGroceryList } from '../lib/groceryRefresh'
import { liveSync, useLiveSync } from '../lib/liveSync'
import { useHouseholdEvents, type HouseholdEventHandlers } from '../lib/useHouseholdEvents'

export function LiveSync() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const openPlanId = useMatch('/grocery-list/:planId')?.params.planId
  const { toast } = useLiveSync()

  const openPlanIdRef = useRef(openPlanId)
  useEffect(() => {
    openPlanIdRef.current = openPlanId
  })

  const pendingDropsRef = useRef(new Set<string>())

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

  useEffect(() => {
    dropDeletedLists()
  }, [openPlanId, dropDeletedLists])

  const handlers = useMemo<HouseholdEventHandlers>(() => {
    function handleDeleted(planId: string) {
      pendingDropsRef.current.add(planId)
      dropDeletedLists()
      if (planId !== openPlanIdRef.current) return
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
