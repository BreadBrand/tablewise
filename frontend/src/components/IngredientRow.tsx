import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import * as api from '../lib/api'
import type { Ingredient } from '../lib/api'
import styles from './IngredientRow.module.css'

interface Props {
  value: Ingredient
  onChange: (next: Ingredient) => void
  onRemove: () => void
  units: api.Unit[]
}

export function IngredientRow({ value, onChange, onRemove, units }: Props) {
  const [dismissed, setDismissed] = useState(false)
  const [confirmedHere, setConfirmedHere] = useState(false)
  const [debouncedName, setDebouncedName] = useState(value.ingredientName)

  useEffect(() => {
    const timeout = setTimeout(() => setDebouncedName(value.ingredientName), 300)
    return () => clearTimeout(timeout)
  }, [value.ingredientName])

  const { data: matches = [] } = useQuery({
    queryKey: ['ingredientSearch', debouncedName],
    queryFn: () => api.searchIngredients(debouncedName),
    enabled: !value.ingredientId && !dismissed,
  })
  const suggestions =
    value.ingredientId || dismissed ? [] : matches.filter((m) => m.name !== value.ingredientName)

  function handleNameChange(name: string) {
    setDismissed(false)
    setConfirmedHere(false)
    onChange({ ...value, ingredientName: name, ingredientId: undefined })
  }

  function confirmSuggestion(match: api.IngredientMatch) {
    onChange({ ...value, ingredientName: match.name, ingredientId: match.id })
    setConfirmedHere(true)
  }

  function declineSuggestions() {
    setDismissed(true)
  }

  return (
    <div className={styles.root}>
      <div className={styles.row}>
        <input
          type="text"
          placeholder="Ingredient name"
          required
          value={value.ingredientName}
          onChange={(e) => handleNameChange(e.target.value)}
          className={styles.name}
        />
        <input
          type="number"
          placeholder="Qty"
          required
          min={0}
          step="any"
          value={value.quantity || ''}
          onChange={(e) => onChange({ ...value, quantity: parseFloat(e.target.value) || 0 })}
          className={styles.qty}
        />
        <select
          aria-label="Unit"
          required
          value={value.unit}
          onChange={(e) => onChange({ ...value, unit: e.target.value })}
          className={styles.unit}
        >
          <option value="" disabled>
            Select unit
          </option>
          {units.map((u) => (
            <option key={u.id} value={u.name}>
              {u.name}
            </option>
          ))}
        </select>
        <button type="button" className={styles.remove} onClick={onRemove} aria-label="Remove ingredient">
          &times;
        </button>
      </div>

      {value.ingredientId && confirmedHere && (
        <p className={styles.confirmedNote}>Using existing ingredient &ldquo;{value.ingredientName}&rdquo;</p>
      )}

      {suggestions.length > 0 && (
        <div className={styles.suggestions}>
          <p>Did you mean:</p>
          <div className={styles.suggestionList}>
            {suggestions.map((match) => (
              <div key={match.id} className={styles.suggestionItem}>
                <span>{match.name}</span>
                <button type="button" onClick={() => confirmSuggestion(match)}>
                  Yes, use this
                </button>
              </div>
            ))}
            <button type="button" className={styles.declineButton} onClick={declineSuggestions}>
              No, this is a new ingredient
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
