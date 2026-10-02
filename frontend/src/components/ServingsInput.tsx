import { useEffect, useState } from 'react'
import type { PlanSlot } from '../lib/api'

interface Props {
  slot: PlanSlot
  onUpdateServings: (slotId: string, multiplier: number) => void
  className?: string
}

export function ServingsInput({ slot, onUpdateServings, className }: Props) {
  const [value, setValue] = useState(String(slot.servingsMultiplier))

  useEffect(() => {
    setValue(String(slot.servingsMultiplier))
  }, [slot.servingsMultiplier])

  function commit() {
    const parsed = parseFloat(value)
    if (!Number.isNaN(parsed) && parsed > 0) {
      onUpdateServings(slot.id, parsed)
    } else {
      setValue(String(slot.servingsMultiplier))
    }
  }

  return (
    <input
      type="number"
      min={0.25}
      step="any"
      value={value}
      onChange={(e) => setValue(e.target.value)}
      onBlur={commit}
      className={className}
      aria-label={`Servings multiplier for ${slot.recipe.title}`}
    />
  )
}
