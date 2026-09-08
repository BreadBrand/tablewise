import { useEffect, useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router-dom'
import * as api from '../lib/api'
import { ApiError } from '../lib/api'
import { formatIngredientLine } from '../lib/formatIngredient'

// FR18-22: generate/view a plan's grocery list, resolve FR20a-d ambiguities,
// check items off, and add/remove manual items. Functional-not-final --
// same spirit as the planner and recipe screens.
export function GroceryListPage() {
  const { planId } = useParams<{ planId: string }>()
  const [list, setList] = useState<api.GroceryList | null>(null)
  const [ambiguities, setAmbiguities] = useState<api.AmbiguousPair[]>([])
  const [unitConflicts, setUnitConflicts] = useState<api.UnitConflict[]>([])
  const [notGenerated, setNotGenerated] = useState(false)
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

  function load() {
    if (!planId) return
    setError(null)
    api
      .getGroceryList(planId)
      .then((l) => {
        setList(l)
        setNotGenerated(false)
        return Promise.all([api.listAmbiguities(l.id).then(setAmbiguities), api.listUnitConflicts(l.id).then(setUnitConflicts)])
      })
      .catch((err) => {
        if (err instanceof ApiError && err.status === 404) {
          setNotGenerated(true)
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
      setNotGenerated(false)
      setAmbiguities(await api.listAmbiguities(generated.id))
      setUnitConflicts(await api.listUnitConflicts(generated.id))
    } catch {
      setError('Could not generate the grocery list.')
    }
  }

  async function handleToggleChecked(item: api.GroceryListItem) {
    await api.setGroceryItemChecked(item.id, !item.isChecked)
    load()
  }

  async function handleRemoveItem(itemId: string) {
    await api.removeGroceryItem(itemId)
    load()
  }

  async function handleAddManual(e: FormEvent) {
    e.preventDefault()
    if (!list || !manualName.trim()) return
    await api.addManualGroceryItem(list.id, manualName.trim(), manualQuantity, manualUnit)
    setManualName('')
    setManualQuantity(1)
    setManualUnit('')
    load()
  }

  async function handleResolve(pair: api.AmbiguousPair, decision: 'merge' | 'separate', keepIngredientId?: string) {
    if (!list) return
    await api.resolveAmbiguity(list.id, pair.id, decision, keepIngredientId)
    load()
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
    await api.resolveUnitConflict(list.id, conflict.ingredientId, form.referenceUnit.trim(), form.referenceGrams, form.preferredUnit.trim())
    setDensityForms((prev) => {
      const next = { ...prev }
      delete next[conflict.ingredientId]
      return next
    })
    load()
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

  if (notGenerated) {
    return (
      <div>
        <p>
          <Link to="/planner">&larr; Back to planner</Link>
        </p>
        <p>No grocery list yet for this week.</p>
        <button type="button" onClick={handleGenerate}>
          Generate grocery list
        </button>
        {error && <p style={{ color: 'crimson' }}>{error}</p>}
      </div>
    )
  }

  if (!list) return <p>Loading…</p>

  return (
    <div style={{ maxWidth: 600 }}>
      <p>
        <Link to="/planner">&larr; Back to planner</Link>
      </p>
      <h1>Grocery List</h1>
      <p>
        Status: <strong>{list.status}</strong>
        {list.status === 'unresolved' && (
          <button type="button" onClick={handleApprove} style={{ marginLeft: '1rem' }}>
            Approve
          </button>
        )}
        <button type="button" onClick={handleGenerate} style={{ marginLeft: '0.5rem' }}>
          Regenerate
        </button>
      </p>

      {error && <p style={{ color: 'crimson' }}>{error}</p>}

      {ambiguities.length > 0 && (
        <div style={{ border: '1px solid #d9a441', padding: '0.75rem', marginBottom: '1rem' }}>
          <h2 style={{ marginTop: 0 }}>Are these the same ingredient?</h2>
          {ambiguities.map((pair) => (
            <div key={pair.id} style={{ marginBottom: '0.5rem' }}>
              <span>
                &ldquo;{pair.ingredientA.name}&rdquo; and &ldquo;{pair.ingredientB.name}&rdquo;
              </span>{' '}
              <button type="button" onClick={() => handleResolve(pair, 'merge', pair.ingredientA.id)}>
                Merge as &ldquo;{pair.ingredientA.name}&rdquo;
              </button>{' '}
              <button type="button" onClick={() => handleResolve(pair, 'merge', pair.ingredientB.id)}>
                Merge as &ldquo;{pair.ingredientB.name}&rdquo;
              </button>{' '}
              <button type="button" onClick={() => handleResolve(pair, 'separate')}>
                No, keep separate
              </button>
            </div>
          ))}
        </div>
      )}

      {unitConflicts.length > 0 && (
        <div style={{ border: '1px solid #d9a441', padding: '0.75rem', marginBottom: '1rem' }}>
          <h2 style={{ marginTop: 0 }}>How much does this weigh?</h2>
          <p style={{ marginTop: 0 }}>
            These ingredients appear in both volume and weight amounts, but there&rsquo;s no conversion on file yet.
          </p>
          {unitConflicts.map((conflict) => {
            const form = densityFormFor(conflict.ingredientId)
            return (
              <div key={conflict.ingredientId} style={{ marginBottom: '0.75rem' }}>
                <strong>{conflict.ingredientName}</strong>
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.4rem', flexWrap: 'wrap', marginTop: '0.25rem' }}>
                  <span>1</span>
                  <input
                    aria-label={`Reference unit for ${conflict.ingredientName}`}
                    value={form.referenceUnit}
                    onChange={(e) => updateDensityForm(conflict.ingredientId, { referenceUnit: e.target.value })}
                    style={{ width: '6rem' }}
                  />
                  <span>weighs</span>
                  <input
                    aria-label={`Weight in grams for ${conflict.ingredientName}`}
                    type="number"
                    min={0.01}
                    step="any"
                    value={form.referenceGrams || ''}
                    onChange={(e) => updateDensityForm(conflict.ingredientId, { referenceGrams: parseFloat(e.target.value) || 0 })}
                    style={{ width: '5rem' }}
                  />
                  <span>grams. Keep it in:</span>
                  <input
                    aria-label={`Unit to keep for ${conflict.ingredientName}`}
                    value={form.preferredUnit}
                    onChange={(e) => updateDensityForm(conflict.ingredientId, { preferredUnit: e.target.value })}
                    style={{ width: '6rem' }}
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

      <ul style={{ listStyle: 'none', padding: 0 }}>
        {list.items.map((item) => (
          <li key={item.id} style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', padding: '0.25rem 0' }}>
            <input
              type="checkbox"
              checked={item.isChecked}
              onChange={() => handleToggleChecked(item)}
              aria-label={`Check off ${item.ingredientName}`}
            />
            <span style={{ textDecoration: item.isChecked ? 'line-through' : 'none', flex: 1 }}>
              {formatIngredientLine(item.quantity, item.unit, item.ingredientName)}
              {item.isManual && <em> (added manually)</em>}
            </span>
            <button type="button" onClick={() => handleRemoveItem(item.id)} aria-label={`Remove ${item.ingredientName}`}>
              &times;
            </button>
          </li>
        ))}
      </ul>

      <form onSubmit={handleAddManual} style={{ display: 'flex', gap: '0.5rem', marginTop: '1rem' }}>
        <input
          placeholder="Add an item…"
          value={manualName}
          onChange={(e) => setManualName(e.target.value)}
        />
        <input
          type="number"
          min={0.01}
          step="any"
          value={manualQuantity}
          onChange={(e) => setManualQuantity(parseFloat(e.target.value) || 0)}
          style={{ width: '4rem' }}
        />
        <input
          placeholder="unit (optional)"
          value={manualUnit}
          onChange={(e) => setManualUnit(e.target.value)}
          style={{ width: '8rem' }}
        />
        <button type="submit">Add</button>
      </form>
    </div>
  )
}
