import type { PlanMode } from '../lib/api'
import styles from './PlannerModeTabs.module.css'

interface Props {
  mode: PlanMode
  locked: boolean
  onChange: (mode: PlanMode) => void
  onRequestClearAndSwitch: (mode: PlanMode) => void
}

const MODES: Array<{ mode: PlanMode; label: string }> = [
  { mode: 'grid', label: 'Grid' },
  { mode: 'list', label: 'List' },
]

export function PlannerModeTabs({ mode, locked, onChange, onRequestClearAndSwitch }: Props) {
  const other: PlanMode = mode === 'grid' ? 'list' : 'grid'

  function handleClick(target: PlanMode) {
    if (target === mode || locked) return
    onChange(target)
  }

  return (
    <div>
      <div role="tablist" aria-label="Planning style" className={styles.tabs}>
        {MODES.map(({ mode: tabMode, label }) => (
          <button
            key={tabMode}
            type="button"
            role="tab"
            id={`planner-tab-${tabMode}`}
            aria-selected={tabMode === mode}
            aria-controls="planner-panel"
            aria-disabled={locked && tabMode !== mode ? true : undefined}
            className={styles.tab}
            onClick={() => handleClick(tabMode)}
          >
            {label}
          </button>
        ))}
      </div>
      {locked && (
        <p className={styles.lockNote}>
          This week already has recipes or a grocery list. Clear them to switch.{' '}
          <button type="button" className="secondary" onClick={() => onRequestClearAndSwitch(other)}>
            Clear and switch to {other}
          </button>
        </p>
      )}
    </div>
  )
}
