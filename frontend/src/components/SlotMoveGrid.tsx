import type { PlanSlot, WeeklyPlan } from '../lib/api'
import { DAY_NAMES, formatDayLabel } from '../lib/week'
import styles from './SlotMoveGrid.module.css'

interface Props {
  plan: WeeklyPlan | null
  weekStart: string
  slot: PlanSlot
  days: number[]
  mealTypes: string[]
  onPick: (dayOfWeek: number, mealType: string) => void
}

// "Sunday, Sep 6" -> "Sun, Sep 6": the full name does not fit a row label on
// a phone, and this is the label a screen reader reads for each cell.
function shortDayLabel(weekStart: string, dayOfWeek: number): string {
  return formatDayLabel(weekStart, dayOfWeek).replace(DAY_NAMES[dayOfWeek], DAY_NAMES[dayOfWeek].slice(0, 3))
}

// The destination picker for moving a placed recipe on a phone: the whole week
// as a day-by-meal grid, so the target is one tap away however far down the
// day-stacked planner it is. Each cell shows how many recipes are already
// there; the recipe's own cell is disabled since moving it there is a no-op.
export function SlotMoveGrid({ plan, weekStart, slot, days, mealTypes, onPick }: Props) {
  function countIn(dayOfWeek: number, mealType: string): number {
    if (!plan) return 0
    return plan.slots.filter((s) => s.dayOfWeek === dayOfWeek && s.mealType === mealType).length
  }

  return (
    <table className={styles.grid}>
      <thead>
        <tr>
          <td />
          {mealTypes.map((mealType) => (
            <th key={mealType} scope="col" className={styles.mealHeader}>
              {mealType}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {days.map((dayOfWeek) => {
          const dayLabel = shortDayLabel(weekStart, dayOfWeek)
          return (
            <tr key={dayOfWeek}>
              <th scope="row" className={styles.dayHeader}>
                {dayLabel}
              </th>
              {mealTypes.map((mealType) => {
                const isCurrent = slot.dayOfWeek === dayOfWeek && slot.mealType === mealType
                const count = countIn(dayOfWeek, mealType)
                return (
                  <td key={mealType}>
                    <button
                      type="button"
                      className={isCurrent ? `${styles.cell} ${styles.current}` : styles.cell}
                      disabled={isCurrent}
                      aria-label={`${dayLabel} ${mealType}${isCurrent ? ' (current location)' : ''}`}
                      onClick={() => onPick(dayOfWeek, mealType)}
                    >
                      {isCurrent ? 'here' : count > 0 ? count : '·'}
                    </button>
                  </td>
                )
              })}
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}
