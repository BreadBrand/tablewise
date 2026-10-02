import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../lib/api'
import { ApiError } from '../lib/api'
import { formatIngredientLine } from '../lib/formatIngredient'
import { useLiveSync } from '../lib/liveSync'
import { ConfirmDialog } from '../components/ConfirmDialog'
import styles from './GroceryListPage.module.css'

// FR18-22: generate/view a plan's grocery list, resolve FR20a-d ambiguities,
// check items off, and add/remove manual items. Functional-not-final --
// same spirit as the planner and recipe screens.
export function GroceryListPage() {
  const { planId } = useParams<{ planId: string }>()
  const navigate = useNavigate()
  const [error, setError] = useState<string | null>(null)
  const [confirmingDelete, setConfirmingDelete] = useState(false)
  const [manualName, setManualName] = useState('')
  const [manualQuantity, setManualQuantity] = useState(1)
  const [manualUnit, setManualUnit] = useState('')
  const [densityForms, setDensityForms] = useState<
    Record<string, { referenceUnit: string; referenceGrams: number; preferredUnit: string }>
  >({})

  const queryClient = useQueryClient()

  // A plain read -- generating a missing or stale list (below) is a
  // separate, explicit action, not folded into this queryFn. That keeps a
  // refetch or cache invalidation of this query an inert re-read, never an
  // implicit POST; see groceryRefresh.ts, which reads the same endpoint
  // directly for exactly that reason.
  // Set once the user deletes the list. Switches the list read off so that
  // clearing its cache entry (below) cannot trigger a refetch of the list we
  // just deleted while this page is still on screen.
  const [listDeleted, setListDeleted] = useState(false)
  const { data: list, error: loadError } = useQuery({
    queryKey: ['groceryList', planId],
    queryFn: () => api.getGroceryList(planId!),
    enabled: Boolean(planId) && !listDeleted,
    retry: false,
    // Live sync's catch-up (stream reopen / page visible) owns these two
    // triggers. Left on, they would refetch and could regenerate a list
    // that was deleted while this phone was away (see the effect below).
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })
  const highlighted = useLiveSync().highlights.get(planId ?? '')

  function applyGenerated(generated: api.GroceryList) {
    setError(null)
    queryClient.setQueryData(['groceryList', planId], generated)
    queryClient.invalidateQueries({ queryKey: ['ambiguities', generated.id] })
    queryClient.invalidateQueries({ queryKey: ['unitConflicts', generated.id] })
  }

  // Used by the Regenerate/Update-from-plan buttons AND (below) to fill in a
  // missing list on first visit -- both cases should report a failure.
  const generateMutation = useMutation({
    mutationFn: () => api.generateGroceryList(planId!),
    onSuccess: applyGenerated,
    // Reported only once a list is on screen (the button case): a failure
    // filling in a MISSING list is shown by the "not generated yet" screen
    // below instead, driven off generateMutation.isError, so it isn't
    // duplicated -- and wouldn't otherwise get cleared if a list later
    // appeared some other way (e.g. a live-sync update).
    onError: () => {
      if (list) setError('Could not generate the grocery list.')
    },
  })

  // A list made while the plan was still empty, then planned afterwards, is
  // filled in automatically: the server flags it `autoRegenerate` only when
  // doing so can't undo anything the user did. Separate from
  // generateMutation because a failure here is silent by design -- the
  // stale list stays on screen with its "plan changed" banner rather than
  // showing an error (only a person-initiated regenerate does that).
  const autoRegenerateMutation = useMutation({
    mutationFn: () => api.generateGroceryList(planId!),
    onSuccess: applyGenerated,
  })

  // Triggers the two cases above, once per planId: a missing list (404) is
  // generated immediately, no manual click required; an existing list
  // flagged autoRegenerate is refreshed the same way. Guarded so a later
  // re-render (a cache update, a focus event, anything) doesn't re-trigger
  // it, but still fires again if the route's planId itself changes.
  const generateAttempted = useRef<string | undefined>(undefined)
  useEffect(() => {
    if (!planId || generateAttempted.current === planId) return
    if (loadError instanceof ApiError && loadError.status === 404) {
      generateAttempted.current = planId
      generateMutation.mutate()
    } else if (list?.autoRegenerate) {
      generateAttempted.current = planId
      autoRegenerateMutation.mutate()
    }
    // generateMutation/autoRegenerateMutation are stable useMutation results;
    // omitting them keeps this focused on what should actually retrigger it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [planId, loadError, list?.autoRegenerate])

  // Fetching ambiguities/unit-conflicts is best-effort and independent of
  // whether the list itself loaded -- a failure here must never be
  // misattributed to "the list doesn't exist" (driven only by the list
  // query's own outcome), which previously bounced the user back to a
  // "not generated" screen any time either of these two secondary fetches
  // failed after an otherwise-successful load/resolve.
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
  // resolveUnitConflict requires a volume reference unit ("1 [cup] weighs
  // ... grams") but the unit to keep can be either type (BUG-1, docs/bugs.md
  // -- these dropdowns replace what used to be free text the backend would
  // 400 on for anything but an exact seeded singular spelling).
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

  const toggleCheckedMutation = useMutation({
    mutationFn: (item: api.GroceryListItem) => api.setGroceryItemChecked(item.id, !item.isChecked),
    onSuccess: invalidateListOnly,
    onError: () => setError('Could not update that item. Try again.'),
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
      // The list is gone -- navigate away rather than staying on this route,
      // since loadOrGenerateGroceryList would otherwise immediately
      // regenerate a fresh one on the next render (the 404-then-generate
      // path in this same file), defeating the point of deleting it.
      setListDeleted(true)
      navigate('/planner')
      // Drop everything cached for the deleted list. Left in place it stays
      // "fresh" (see lib/queryClient.ts), so going straight back to this page
      // would show the deleted list with no 404 to trigger a regenerate, and
      // every action on it would hit an id that no longer exists.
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
    const message = missing
      ? generateMutation.isError
        ? 'Could not generate the grocery list.'
        : 'Generating your grocery list…'
      : loadError
        ? 'Could not load the grocery list.'
        : 'Generating your grocery list…'
    return (
      <div className={styles.root}>
        <Link to="/planner" className={styles.back}>
          &larr; Back to planner
        </Link>
        <p>{message}</p>
      </div>
    )
  }

  // An API that has not been deployed with automatic merging yet sends no autoMerges.
  const autoMerges = list.autoMerges ?? []
  const conflictCount = ambiguities.length + unitConflicts.length

  return (
    <div className={styles.root}>
      <Link to="/planner" className={styles.back}>
        &larr; Back to planner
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
