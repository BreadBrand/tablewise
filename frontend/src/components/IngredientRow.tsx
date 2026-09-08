import { useEffect, useRef, useState } from 'react'
import * as api from '../lib/api'
import type { Ingredient } from '../lib/api'

interface Props {
  value: Ingredient
  onChange: (next: Ingredient) => void
  onRemove: () => void
}

// FR7a: debounced search-as-you-type against existing ingredients, with an
// explicit confirm ("use this") / decline (keep typing) choice -- not a
// silent autocomplete. Confirming locks in ingredientId (server reuses that
// row); editing the name afterward un-confirms it, since the typed text no
// longer matches what was confirmed.
export function IngredientRow({ value, onChange, onRemove }: Props) {
  const [suggestions, setSuggestions] = useState<api.IngredientMatch[]>([])
  const [dismissed, setDismissed] = useState(false)
  const debounceRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)

  useEffect(() => {
    if (value.ingredientId) {
      setSuggestions([])
      return
    }
    if (dismissed) return

    clearTimeout(debounceRef.current)
    debounceRef.current = setTimeout(() => {
      api
        .searchIngredients(value.ingredientName)
        .then((matches) => setSuggestions(matches.filter((m) => m.name !== value.ingredientName)))
        .catch(() => setSuggestions([]))
    }, 300)

    return () => clearTimeout(debounceRef.current)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [value.ingredientName, value.ingredientId, dismissed])

  function handleNameChange(name: string) {
    setDismissed(false)
    onChange({ ...value, ingredientName: name, ingredientId: undefined })
  }

  function confirmSuggestion(match: api.IngredientMatch) {
    onChange({ ...value, ingredientName: match.name, ingredientId: match.id })
    setSuggestions([])
  }

  function declineSuggestions() {
    setSuggestions([])
    setDismissed(true)
  }

  return (
    <div style={{ border: '1px solid #ddd', padding: '0.5rem', marginBottom: '0.5rem' }}>
      <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
        <input
          type="text"
          placeholder="Ingredient name"
          required
          value={value.ingredientName}
          onChange={(e) => handleNameChange(e.target.value)}
          style={{ flex: 2 }}
        />
        <input
          type="number"
          placeholder="Qty"
          required
          min={0}
          step="any"
          value={value.quantity || ''}
          onChange={(e) => onChange({ ...value, quantity: parseFloat(e.target.value) || 0 })}
          style={{ flex: 1, width: '5rem' }}
        />
        <input
          type="text"
          placeholder="Unit (e.g. cup, tbsp, g)"
          required
          value={value.unit}
          onChange={(e) => onChange({ ...value, unit: e.target.value })}
          style={{ flex: 1 }}
        />
        <button type="button" onClick={onRemove} aria-label="Remove ingredient">
          &times;
        </button>
      </div>

      {value.ingredientId && (
        <p style={{ margin: '0.25rem 0 0', fontSize: '0.85em' }}>
          Using existing ingredient &ldquo;{value.ingredientName}&rdquo;
        </p>
      )}

      {suggestions.length > 0 && (
        <div style={{ marginTop: '0.25rem' }}>
          <p style={{ margin: 0, fontSize: '0.85em' }}>Did you mean:</p>
          <ul style={{ listStyle: 'none', padding: 0, margin: 0 }}>
            {suggestions.map((match) => (
              <li key={match.id} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
                <span>{match.name}</span>
                <button type="button" onClick={() => confirmSuggestion(match)}>
                  Yes, use this
                </button>
              </li>
            ))}
            <li>
              <button type="button" onClick={declineSuggestions}>
                No, this is a new ingredient
              </button>
            </li>
          </ul>
        </div>
      )}
    </div>
  )
}
