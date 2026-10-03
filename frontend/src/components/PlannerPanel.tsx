import type { ReactNode } from 'react'
import type { PlanMode } from '../lib/api'
import { PlanModeSwitch } from './PlanModeSwitch'
import styles from './PlannerPanel.module.css'

export type PlanLock = 'recipes' | 'groceryList' | null

interface Props {
  mode: PlanMode
  lock: PlanLock
  recipeCount: number
  onChange: (mode: PlanMode) => void
  onRequestClearAndSwitch: (mode: PlanMode) => void
  children: ReactNode
}

export function PlannerPanel({ mode, lock, recipeCount, onChange, onRequestClearAndSwitch, children }: Props) {
  const other: PlanMode = mode === 'grid' ? 'list' : 'grid'
  const otherLabel = other === 'grid' ? 'Grid' : 'List'
  const clearLabel = lock === 'recipes' ? 'Clear the plan and list' : 'Delete the grocery list'

  return (
    <section className={styles.panel} aria-label="Weekly plan">
      <div className={styles.header}>
        <PlanModeSwitch mode={mode} locked={lock !== null} onChange={onChange} />
        {lock && (
          <span className={styles.lock}>
            <strong>{lock === 'recipes' ? 'This week has recipes.' : 'This week has a grocery list built from recipes.'}</strong>
            <button type="button" className="secondary" onClick={() => onRequestClearAndSwitch(other)}>
              {`${clearLabel} to switch to ${otherLabel}`}
            </button>
          </span>
        )}
        <span className={styles.count}>{`${recipeCount} ${recipeCount === 1 ? 'recipe' : 'recipes'}`}</span>
      </div>
      <div className={styles.body}>{children}</div>
    </section>
  )
}
