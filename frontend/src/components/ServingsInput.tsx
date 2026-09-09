import { useEffect, useState } from 'react'
import type { PlanSlot } from '../lib/api'

interface Props {
  slot: PlanSlot
  onUpdateServings: (slotId: string, multiplier: number) => void
  className?: string
}

// A plain input wired straight to server-derived data with onChange firing
// an API call per keystroke has a race: while the request (and the parent's
// reload) is in flight, the displayed value doesn't yet reflect what was
// just typed, so fast typing produces garbled values. Buffer edits locally
// and only commit (and re-sync from the prop) on blur. Shared by
// PlanSlotCell (desktop grid) and MobilePlannerView (mobile day-stack).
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
