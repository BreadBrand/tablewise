import { useEffect, useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router-dom'
import * as api from '../lib/api'
import { ApiError } from '../lib/api'
import { formatIngredientLine } from '../lib/formatIngredient'
import styles from './GroceryListPage.module.css'

// FR18-22: generate/view a plan's grocery list, resolve FR20a-d ambiguities,
// check items off, and add/remove manual items. Functional-not-final --
// same spirit as the planner and recipe screens.
export function GroceryListPage() {
  const { planId } = useParams<{ planId: string }>()
  const [list, setList] = useState<api.GroceryList | null>(null)
  const [ambiguities, setAmbiguities] = useState<api.AmbiguousPair[]>([])
  const [unitConflicts, setUnitConflicts] = useState<api.UnitConflict[]>([])
  const [error, setError] = useState<string | null>(null)
  const [manualName, setManualName] = useState('')
  const [manualQuantity, setManualQuantity] = useState(1)
  const [manualUnit, setManualUnit] = useState('')
  const [densityForms, setDensityForms] = useState<
    Record<string, { referenceUnit: string; referenceGrams: number; preferredUnit: string }>
  >({})

  useEffect(() => {
    if (!planId) return
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [planId])

  // Fetching ambiguities/unit-conflicts is best-effort and independent of
  // whether the list itself loaded -- a failure here must never be
  // misattributed to "the list doesn't exist" (that's load()'s job, driven
  // only by getGroceryList's own outcome), which previously bounced the
  // user back to a "not generated" screen any time either of these two
  // secondary fetches failed after an otherwise-successful load/resolve.
  function loadExtras(listId: string) {
    api.listAmbiguities(listId).then(setAmbiguities).catch(() => {})
    api.listUnitConflicts(listId).then(setUnitConflicts).catch(() => {})
  }

  function load() {
    if (!planId) return
    setError(null)
    api
      .getGroceryList(planId)
      .then((l) => {
        setList(l)
        loadExtras(l.id)
      })
      .catch((err) => {
        if (err instanceof ApiError && err.status === 404) {
          // No list yet for this plan -- generate it immediately rather
          // than making the user click a separate "Generate" button first.
          handleGenerate()
        } else {
          setError('Could not load the grocery list.')
        }
      })
  }

  async function handleGenerate() {
    if (!planId) return
    setError(null)
    try {
      const generated = await api.generateGroceryList(planId)
      setList(generated)
      loadExtras(generated.id)
    } catch {
      setError('Could not generate the grocery list.')
    }
  }

  async function handleToggleChecked(item: api.GroceryListItem) {
    try {
      await api.setGroceryItemChecked(item.id, !item.isChecked)
      load()
    } catch {
      setError('Could not update that item. Try again.')
    }
  }

  async function handleRemoveItem(itemId: string) {
    try {
      await api.removeGroceryItem(itemId)
      load()
    } catch {
      setError('Could not remove that item. Try again.')
    }
  }

  async function handleAddManual(e: FormEvent) {
    e.preventDefault()
    if (!list || !manualName.trim()) return
    try {
      await api.addManualGroceryItem(list.id, manualName.trim(), manualQuantity, manualUnit)
      setManualName('')
      setManualQuantity(1)
      setManualUnit('')
      load()
    } catch {
      setError('Could not add that item. Try again.')
    }
  }

  async function handleResolve(pair: api.AmbiguousPair, decision: 'merge' | 'separate', keepIngredientId?: string) {
    if (!list) return
    try {
      await api.resolveAmbiguity(list.id, pair.id, decision, keepIngredientId)
      load()
    } catch {
      setError('Could not save that decision. Try again.')
    }
  }

  function densityFormFor(ingredientId: string) {
    return densityForms[ingredientId] ?? { referenceUnit: 'cup', referenceGrams: 0, preferredUnit: '' }
  }

  function updateDensityForm(ingredientId: string, patch: Partial<{ referenceUnit: string; referenceGrams: number; preferredUnit: string }>) {
    setDensityForms((prev) => ({ ...prev, [ingredientId]: { ...densityFormFor(ingredientId), ...patch } }))
  }

  async function handleResolveUnitConflict(conflict: api.UnitConflict) {
    if (!list) return
    const form = densityFormFor(conflict.ingredientId)
    if (!form.referenceUnit.trim() || !form.preferredUnit.trim() || form.referenceGrams <= 0) return
    try {
      await api.resolveUnitConflict(list.id, conflict.ingredientId, form.referenceUnit.trim(), form.referenceGrams, form.preferredUnit.trim())
      setDensityForms((prev) => {
        const next = { ...prev }
        delete next[conflict.ingredientId]
        return next
      })
      load()
    } catch {
      setError('Could not save that conversion. Try again.')
    }
  }

  async function handleApprove() {
    if (!list) return
    setError(null)
    try {
      const approved = await api.approveGroceryList(list.id)
      setList(approved)
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        setError('Resolve all flagged ambiguous ingredients before approving.')
      } else {
        setError('Could not approve the list.')
      }
    }
  }

  if (!list) {
    return (
      <div className={styles.root}>
        <Link to="/planner" className={styles.back}>
          &larr; Back to planner
        </Link>
        <p>{error ?? 'Generating your grocery list…'}</p>
      </div>
    )
  }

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
        </div>
      </div>

      {error && <p className="error-text">{error}</p>}

      {ambiguities.length > 0 && (
        <div className={styles.callout}>
          <h2>Are these the same ingredient?</h2>
          {ambiguities.map((pair) => (
            <div key={pair.id} className={styles.ambiguityRow}>
              <span>
                &ldquo;{pair.ingredientA.name}&rdquo; and &ldquo;{pair.ingredientB.name}&rdquo;
              </span>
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
                  <input
                    aria-label={`Reference unit for ${conflict.ingredientName}`}
                    value={form.referenceUnit}
                    onChange={(e) => updateDensityForm(conflict.ingredientId, { referenceUnit: e.target.value })}
                    className={styles.unitInput}
                  />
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
                  <input
                    aria-label={`Unit to keep for ${conflict.ingredientName}`}
                    value={form.preferredUnit}
                    onChange={(e) => updateDensityForm(conflict.ingredientId, { preferredUnit: e.target.value })}
                    className={styles.unitInput}
                  />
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
          <div key={item.id} className={styles.item}>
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
        <input
          placeholder="unit (optional)"
          value={manualUnit}
          onChange={(e) => setManualUnit(e.target.value)}
          className={styles.unitOptionalInput}
        />
        <button type="submit">Add</button>
      </form>
    </div>
  )
}
