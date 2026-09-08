import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import * as api from '../lib/api'
import { addWeeks, DAY_NAMES, todayWeekStart } from '../lib/week'
import { RecipePicker } from '../components/RecipePicker'
import { PlanSlotCell } from '../components/PlanSlotCell'

const MEAL_TYPES = ['breakfast', 'lunch', 'dinner', 'snack']

function slotsFor(plan: api.WeeklyPlan | null, dayOfWeek: number, mealType: string): api.PlanSlot[] {
  if (!plan) return []
  return plan.slots
    .filter((s) => s.dayOfWeek === dayOfWeek && s.mealType === mealType)
    .sort((a, b) => a.slotOrder - b.slotOrder)
}

// FR12/FR17: a 7-day x meal-type grid for one week at a time, with prev/next
// navigation so past and future weeks are reachable, not just the current
// one.
export function PlannerPage() {
  const [weekStart, setWeekStart] = useState(todayWeekStart)
  const [plan, setPlan] = useState<api.WeeklyPlan | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    setError(null)
    api
      .getWeekPlan(weekStart)
      .then(setPlan)
      .catch(() => setError('Could not load this week.'))
  }, [weekStart])

  function reload() {
    api.getWeekPlan(weekStart).then(setPlan)
  }

  async function handleAssign(dayOfWeek: number, mealType: string, recipeId: string) {
    if (!plan) return
    const slotOrder = slotsFor(plan, dayOfWeek, mealType).length
    try {
      await api.addSlot(plan.id, { dayOfWeek, mealType, slotOrder, recipeId, servingsMultiplier: 1 })
      reload()
    } catch {
      setError('Could not assign that recipe.')
    }
  }

  async function handleUpdateServings(slotId: string, multiplier: number) {
    if (!plan) return
    await api.updateSlotServings(plan.id, slotId, multiplier)
    reload()
  }

  async function handleRemove(slotId: string) {
    if (!plan) return
    await api.removeSlot(plan.id, slotId)
    reload()
  }

  return (
    <div>
      <h1>Weekly Planner</h1>
      <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'center', marginBottom: '1rem' }}>
        <button type="button" onClick={() => setWeekStart((w) => addWeeks(w, -1))}>
          &larr; Previous week
        </button>
        <strong>Week of {weekStart}</strong>
        <button type="button" onClick={() => setWeekStart((w) => addWeeks(w, 1))}>
          Next week &rarr;
        </button>
        {plan && (
          <Link to={`/grocery-list/${plan.id}`} style={{ marginLeft: 'auto' }}>
            Grocery list &rarr;
          </Link>
        )}
      </div>

      {error && <p style={{ color: 'crimson' }}>{error}</p>}

      <div style={{ display: 'grid', gridTemplateColumns: '280px 1fr', gap: '1rem' }}>
        <RecipePicker />

        <div style={{ overflowX: 'auto' }}>
          <table style={{ borderCollapse: 'collapse', width: '100%' }}>
            <thead>
              <tr>
                <th></th>
                {DAY_NAMES.map((name) => (
                  <th key={name} style={{ padding: '0.25rem', textAlign: 'left' }}>
                    {name}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {MEAL_TYPES.map((mealType) => (
                <tr key={mealType}>
                  <th style={{ textAlign: 'left', padding: '0.25rem', verticalAlign: 'top' }}>{mealType}</th>
                  {DAY_NAMES.map((_, dayOfWeek) => (
                    <td key={dayOfWeek} style={{ padding: '0.2rem', verticalAlign: 'top', minWidth: '9rem' }}>
                      <PlanSlotCell
                        slots={slotsFor(plan, dayOfWeek, mealType)}
                        onAssign={(recipeId) => handleAssign(dayOfWeek, mealType, recipeId)}
                        onUpdateServings={handleUpdateServings}
                        onRemove={handleRemove}
                      />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
