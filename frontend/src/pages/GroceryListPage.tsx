import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../lib/api'
import { ApiError } from '../lib/api'
import { formatIngredientLine } from '../lib/formatIngredient'
import { useLiveSync } from '../lib/liveSync'
import { weeklyPlanKey } from '../lib/useWeeklyPlan'
import { plannerHref } from '../lib/week'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { FlameLoader } from '../components/FlameLoader'
import { ArrowLeftIcon } from '../components/Icon'
import styles from './GroceryListPage.module.css'

function updateItem(
  list: api.GroceryList | undefined,
  itemId: string,
  changes: Partial<api.GroceryListItem>,
): api.GroceryList | undefined {
  if (!list) return list
  return {
    ...list,
    items: list.items.map((item) => (item.id === itemId ? { ...item, ...changes } : item)),
  }
}

export function GroceryListPage() {
  const { planId } = useParams<{ planId: string }>()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const backToPlanner = plannerHref(searchParams.get('week'))
  const [error, setError] = useState<string | null>(null)
  const [confirmingDelete, setConfirmingDelete] = useState(false)
  const [manualName, setManualName] = useState('')
  const [manualQuantity, setManualQuantity] = useState(1)
  const [manualUnit, setManualUnit] = useState('')
  const [densityForms, setDensityForms] = useState<
    Record<string, { referenceUnit: string; referenceGrams: number; preferredUnit: string }>
  >({})

  const queryClient = useQueryClient()
  const weekParam = searchParams.get('week')
  const [skippingProbe, setSkippingProbe] = useState(() => {
    if (!planId || !weekParam) return false
    const cached = queryClient.getQueryData<api.WeeklyPlan>(weeklyPlanKey(weekParam))
    return cached?.id === planId && !cached.hasGroceryList
  })

  const [listDeleted, setListDeleted] = useState(false)
  const { data: list, error: loadError } = useQuery({
    queryKey: ['groceryList', planId],
    queryFn: () => api.getGroceryList(planId!),
    enabled: Boolean(planId) && !listDeleted && !skippingProbe,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })
  const highlighted = useLiveSync().highlights.get(planId ?? '')

  function markPlanHasList(hasGroceryList: boolean) {
    queryClient.setQueriesData<api.WeeklyPlan>({ queryKey: ['weeklyPlan'] }, (plan) =>
      plan && plan.id === planId ? { ...plan, hasGroceryList } : plan,
    )
  }

  function applyGenerated(generated: api.GroceryList) {
    setError(null)
    queryClient.setQueryData(['groceryList', planId], generated)
    markPlanHasList(true)
    queryClient.invalidateQueries({ queryKey: ['ambiguities', generated.id] })
    queryClient.invalidateQueries({ queryKey: ['unitConflicts', generated.id] })
  }

  const generateMutation = useMutation({
    mutationFn: () => api.generateGroceryList(planId!),
    onSuccess: applyGenerated,
    onError: () => {
      if (list) setError('Could not generate the grocery list.')
    },
    onSettled: () => setSkippingProbe(false),
  })

  const autoRegenerateMutation = useMutation({
    mutationFn: () => api.generateGroceryList(planId!),
    onSuccess: applyGenerated,
  })

  const generateAttempted = useRef<string | undefined>(undefined)
  useEffect(() => {
    if (!planId || generateAttempted.current === planId) return
    if (skippingProbe || (loadError instanceof ApiError && loadError.status === 404)) {
      generateAttempted.current = planId
      generateMutation.mutate()
    } else if (list?.autoRegenerate) {
      generateAttempted.current = planId
      autoRegenerateMutation.mutate()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [planId, loadError, list?.autoRegenerate])

  const { data: ambiguities = [] } = useQuery({
    queryKey: ['ambiguities', list?.id],
    queryFn: () => api.listAmbiguities(list!.id),
    enabled: Boolean(list?.id),
  })
  const { data: unitConflicts = [] } = useQuery({
    queryKey: ['unitConflicts', list?.id],
    queryFn: () => api.listUnitConflicts(list!.id),
    enabled: Boolean(list?.id),
  })
  const { data: units = [] } = useQuery({ queryKey: ['units'], queryFn: api.listUnits })
  const referenceUnitOptions = units.filter((u) => u.unitType === 'volume')
  const preferredUnitOptions = units.filter((u) => u.unitType === 'volume' || u.unitType === 'weight')

  function invalidateListOnly() {
    setError(null)
    queryClient.invalidateQueries({ queryKey: ['groceryList', planId] })
  }

  function invalidateList() {
    invalidateListOnly()
    if (list) {
      queryClient.invalidateQueries({ queryKey: ['ambiguities', list.id] })
      queryClient.invalidateQueries({ queryKey: ['unitConflicts', list.id] })
    }
  }

  const listKey = ['groceryList', planId] as const

  const toggleCheckedMutation = useMutation({
    mutationFn: (item: api.GroceryListItem) => api.setGroceryItemChecked(item.id, !item.isChecked),
    onMutate: async (item) => {
      await queryClient.cancelQueries({ queryKey: listKey })
      queryClient.setQueryData<api.GroceryList>(listKey, (current) =>
        updateItem(current, item.id, { isChecked: !item.isChecked }),
      )
    },
    onSuccess: (saved) => {
      setError(null)
      queryClient.setQueryData<api.GroceryList>(listKey, (current) => updateItem(current, saved.id, saved))
    },
    onError: (_err, item) => {
      queryClient.setQueryData<api.GroceryList>(listKey, (current) =>
        updateItem(current, item.id, { isChecked: item.isChecked }),
      )
      setError('Could not update that item. Try again.')
      queryClient.invalidateQueries({ queryKey: listKey })
    },
  })

  const removeItemMutation = useMutation({
    mutationFn: (itemId: string) => api.removeGroceryItem(itemId),
    onSuccess: invalidateList,
    onError: () => setError('Could not remove that item. Try again.'),
  })

  const undoAutoMergeMutation = useMutation({
    mutationFn: (foldedIngredientId: string) => {
      if (!list) return Promise.reject(new Error('no list loaded'))
      return api.undoAutoMerge(list.id, foldedIngredientId)
    },
    onSuccess: (updated) => {
      setError(null)
      queryClient.setQueryData(['groceryList', planId], updated)
      queryClient.invalidateQueries({ queryKey: ['ambiguities', updated.id] })
      queryClient.invalidateQueries({ queryKey: ['unitConflicts', updated.id] })
    },
    onError: () => setError('Could not undo that. Try again.'),
  })

  const addManualMutation = useMutation({
    mutationFn: (vars: { name: string; quantity: number; unit: string }) => {
      if (!list) return Promise.reject(new Error('no list loaded'))
      return api.addManualGroceryItem(list.id, vars.name, vars.quantity, vars.unit)
    },
    onSuccess: () => {
      setManualName('')
      setManualQuantity(1)
      setManualUnit('')
      invalidateListOnly()
    },
    onError: () => setError('Could not add that item. Try again.'),
  })

  const resolveAmbiguityMutation = useMutation({
    mutationFn: (vars: { pair: api.AmbiguousPair; decision: 'merge' | 'separate'; keepIngredientId?: string }) => {
      if (!list) return Promise.reject(new Error('no list loaded'))
      return api.resolveAmbiguity(list.id, vars.pair.id, vars.decision, vars.keepIngredientId)
    },
    onSuccess: invalidateList,
    onError: () => setError('Could not save that decision. Try again.'),
  })

  const resolveUnitConflictMutation = useMutation({
    mutationFn: (vars: { ingredientId: string; referenceUnit: string; referenceGrams: number; preferredUnit: string }) => {
      if (!list) return Promise.reject(new Error('no list loaded'))
      return api.resolveUnitConflict(list.id, vars.ingredientId, vars.referenceUnit, vars.referenceGrams, vars.preferredUnit)
    },
    onSuccess: (_data, vars) => {
      setDensityForms((prev) => {
        const next = { ...prev }
        delete next[vars.ingredientId]
        return next
      })
      invalidateList()
    },
    onError: () => setError('Could not save that conversion. Try again.'),
  })

  const approveMutation = useMutation({
    mutationFn: () => {
      if (!list) return Promise.reject(new Error('no list loaded'))
      return api.approveGroceryList(list.id)
    },
    onSuccess: (approved) => {
      setError(null)
      queryClient.setQueryData(['groceryList', planId], approved)
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 409) {
        setError('Resolve all flagged ambiguous ingredients before approving.')
      } else {
        setError('Could not approve the list.')
      }
    },
  })

  const deleteListMutation = useMutation({
    mutationFn: () => {
      if (!list) return Promise.reject(new Error('no list loaded'))
      return api.deleteGroceryList(list.id)
    },
    onSuccess: () => {
      setError(null)
      setListDeleted(true)
      markPlanHasList(false)
      navigate(backToPlanner)
      queryClient.removeQueries({ queryKey: ['groceryList', planId] })
      if (list) {
        queryClient.removeQueries({ queryKey: ['ambiguities', list.id] })
        queryClient.removeQueries({ queryKey: ['unitConflicts', list.id] })
      }
    },
    onError: () => setError('Could not delete the grocery list. Try again.'),
  })

  function handleGenerate() {
    generateMutation.mutate()
  }

  function handleDeleteList() {
    setConfirmingDelete(true)
  }

  function handleConfirmDelete() {
    setConfirmingDelete(false)
    deleteListMutation.mutate()
  }

  function handleToggleChecked(item: api.GroceryListItem) {
    toggleCheckedMutation.mutate(item)
  }

  function handleRemoveItem(itemId: string) {
    removeItemMutation.mutate(itemId)
  }

  function handleAddManual(e: FormEvent) {
    e.preventDefault()
    if (!manualName.trim()) return
    addManualMutation.mutate({ name: manualName.trim(), quantity: manualQuantity, unit: manualUnit })
  }

  function handleResolve(pair: api.AmbiguousPair, decision: 'merge' | 'separate', keepIngredientId?: string) {
    resolveAmbiguityMutation.mutate({ pair, decision, keepIngredientId })
  }

  function densityFormFor(ingredientId: string) {
    return densityForms[ingredientId] ?? { referenceUnit: 'cup', referenceGrams: 0, preferredUnit: '' }
  }

  function updateDensityForm(ingredientId: string, patch: Partial<{ referenceUnit: string; referenceGrams: number; preferredUnit: string }>) {
    setDensityForms((prev) => ({ ...prev, [ingredientId]: { ...densityFormFor(ingredientId), ...patch } }))
  }

  function handleResolveUnitConflict(conflict: api.UnitConflict) {
    const form = densityFormFor(conflict.ingredientId)
    if (!form.referenceUnit.trim() || !form.preferredUnit.trim() || form.referenceGrams <= 0) return
    resolveUnitConflictMutation.mutate({
      ingredientId: conflict.ingredientId,
      referenceUnit: form.referenceUnit.trim(),
      referenceGrams: form.referenceGrams,
      preferredUnit: form.preferredUnit.trim(),
    })
  }

  function handleApprove() {
    approveMutation.mutate()
  }

  if (!list) {
    const missing = loadError instanceof ApiError && loadError.status === 404
    const failedMessage = missing
      ? generateMutation.isError
        ? 'Could not generate the grocery list.'
        : null
      : loadError
        ? 'Could not load the grocery list.'
        : null
    return (
      <div className={styles.root}>
        <Link to={backToPlanner} className={styles.back}>
          <ArrowLeftIcon /> Back to planner
        </Link>
        {failedMessage ? (
          <p>{failedMessage}</p>
        ) : (
          <>
            <FlameLoader />
            <p>Generating your grocery list…</p>
          </>
        )}
      </div>
    )
  }

  const autoMerges = list.autoMerges ?? []
  const conflictCount = ambiguities.length + unitConflicts.length

  return (
    <div className={styles.root}>
      <Link to={backToPlanner} className={styles.back}>
        <ArrowLeftIcon /> Back to planner
      </Link>
      <h1>Grocery List</h1>
      <div className={styles.statusBar}>
        <span className={`${styles.statusBadge} ${list.status === 'approved' ? styles.statusApproved : styles.statusUnresolved}`}>
          {list.status === 'unresolved' && conflictCount > 0 ? `${conflictCount} ` : ''}
          {list.status}
        </span>
        <div className={styles.spacer}>
          {list.status === 'unresolved' && (
            <button type="button" onClick={handleApprove} disabled={conflictCount > 0}>
              Approve
            </button>
          )}
          <button type="button" className="secondary" onClick={handleGenerate}>
            Regenerate
          </button>
          <button type="button" className={styles.delete} onClick={handleDeleteList}>
            Delete list
          </button>
        </div>
      </div>

      {error && <p className="error-text">{error}</p>}

      {list.stale && (
        <p className={styles.staleNotice} role="status">
          The plan has changed since this list was made.
          <button type="button" className="secondary" onClick={handleGenerate}>
            Update from plan
          </button>
        </p>
      )}

      {autoMerges.length > 0 && (
        <div className={styles.autoMerges}>
          <h2>Combined automatically</h2>
          <ul>
            {autoMerges.map((merge) => (
              <li key={merge.foldedIngredientId}>
                <span>
                  &ldquo;{merge.foldedName}&rdquo; was combined into &ldquo;{merge.keptName}&rdquo;.
                </span>
                <button type="button" className="secondary" onClick={() => undoAutoMergeMutation.mutate(merge.foldedIngredientId)}>
                  Undo
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}

      {ambiguities.length > 0 && (
        <div className={styles.callout}>
          <h2>Are these the same ingredient?</h2>
          {ambiguities.map((pair) => (
            <div key={pair.id} className={styles.ambiguityRow}>
              <span>
                &ldquo;{pair.ingredientA.name}&rdquo; and &ldquo;{pair.ingredientB.name}&rdquo;
              </span>
              {pair.hint && <p className={styles.ambiguityHint}>{pair.hint}</p>}
              <div className={styles.ambiguityActions}>
                <button type="button" onClick={() => handleResolve(pair, 'merge', pair.ingredientA.id)}>
                  Merge as &ldquo;{pair.ingredientA.name}&rdquo;
                </button>
                <button type="button" onClick={() => handleResolve(pair, 'merge', pair.ingredientB.id)}>
                  Merge as &ldquo;{pair.ingredientB.name}&rdquo;
                </button>
                <button type="button" className="secondary" onClick={() => handleResolve(pair, 'separate')}>
                  No, keep separate
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {unitConflicts.length > 0 && (
        <div className={styles.callout}>
          <h2>How much does this weigh?</h2>
          <p className={styles.calloutIntro}>
            These ingredients appear in both volume and weight amounts, but there&rsquo;s no conversion on file yet.
          </p>
          {unitConflicts.map((conflict) => {
            const form = densityFormFor(conflict.ingredientId)
            return (
              <div key={conflict.ingredientId} className={styles.conflictRow}>
                <strong>{conflict.ingredientName}</strong>
                <div className={styles.densityForm}>
                  <span>1</span>
                  <select
                    aria-label={`Reference unit for ${conflict.ingredientName}`}
                    value={form.referenceUnit}
                    onChange={(e) => updateDensityForm(conflict.ingredientId, { referenceUnit: e.target.value })}
                    className={styles.unitInput}
                  >
                    {referenceUnitOptions.map((u) => (
                      <option key={u.id} value={u.name}>
                        {u.name}
                      </option>
                    ))}
                  </select>
                  <span>weighs</span>
                  <input
                    aria-label={`Weight in grams for ${conflict.ingredientName}`}
                    type="number"
                    min={0.01}
                    step="any"
                    value={form.referenceGrams || ''}
                    onChange={(e) => updateDensityForm(conflict.ingredientId, { referenceGrams: parseFloat(e.target.value) || 0 })}
                    className={styles.gramsInput}
                  />
                  <span>grams. Keep it in:</span>
                  <select
                    aria-label={`Unit to keep for ${conflict.ingredientName}`}
                    value={form.preferredUnit}
                    onChange={(e) => updateDensityForm(conflict.ingredientId, { preferredUnit: e.target.value })}
                    className={styles.unitInput}
                  >
                    <option value="">Select a unit&hellip;</option>
                    {preferredUnitOptions.map((u) => (
                      <option key={u.id} value={u.name}>
                        {u.name}
                      </option>
                    ))}
                  </select>
                  <button type="button" onClick={() => handleResolveUnitConflict(conflict)}>
                    Save
                  </button>
                </div>
              </div>
            )
          })}
        </div>
      )}

      <div className={styles.itemList}>
        {list.items.map((item) => (
          <div
            key={item.id}
            className={styles.item}
            data-highlighted={highlighted?.has(item.id) ? 'true' : undefined}
          >
            <input
              type="checkbox"
              checked={item.isChecked}
              onChange={() => handleToggleChecked(item)}
              aria-label={`Check off ${item.ingredientName}`}
            />
            <span className={`${styles.itemLabel} ${item.isChecked ? styles.itemChecked : ''}`}>
              {formatIngredientLine(item.quantity, item.unit, item.ingredientName)}
              {item.isManual && <em> (added manually)</em>}
              {item.quantityUpdatedSinceChecked && (
                <span className={styles.updatedBadge} title="The amount needed changed after you checked this off">
                  updated
                </span>
              )}
            </span>
            <button
              type="button"
              className={styles.itemRemove}
              onClick={() => handleRemoveItem(item.id)}
              aria-label={`Remove ${item.ingredientName}`}
            >
              &times;
            </button>
          </div>
        ))}
      </div>

      <form onSubmit={handleAddManual} className={styles.addForm}>
        <input
          placeholder="Add an item…"
          value={manualName}
          onChange={(e) => setManualName(e.target.value)}
          className={styles.nameInput}
        />
        <input
          type="number"
          aria-label="Quantity"
          min={0.01}
          step="any"
          value={manualQuantity}
          onChange={(e) => setManualQuantity(parseFloat(e.target.value) || 0)}
          className={styles.qtyInput}
        />
        <select
          aria-label="Unit (optional)"
          value={manualUnit}
          onChange={(e) => setManualUnit(e.target.value)}
          className={styles.unitOptionalInput}
        >
          <option value="">No unit</option>
          {units.map((u) => (
            <option key={u.id} value={u.name}>
              {u.name}
            </option>
          ))}
        </select>
        <button type="submit">Add</button>
      </form>

      <ConfirmDialog
        isOpen={confirmingDelete}
        title="Delete this grocery list?"
        message="This removes the list and every item on it, including items you added yourself. This cannot be undone."
        confirmLabel="Delete list"
        onConfirm={handleConfirmDelete}
        onCancel={() => setConfirmingDelete(false)}
      />
    </div>
  )
}
