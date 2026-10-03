import type { PlanMode } from '../lib/api'
import styles from './PlanModeSwitch.module.css'

interface Props {
  mode: PlanMode
  locked: boolean
  onChange: (mode: PlanMode) => void
}

function LockIcon() {
  return (
    <svg viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <rect x="2.2" y="5.4" width="7.6" height="5" rx="1.2" />
      <path d="M4 5.4V4a2 2 0 0 1 4 0v1.4" />
    </svg>
  )
}

export function PlanModeSwitch({ mode, locked, onChange }: Props) {
  const isList = mode === 'list'

  function handleClick() {
    if (locked) return
    onChange(isList ? 'grid' : 'list')
  }

  return (
    <span className={styles.wrap}>
      <span className={`${styles.label} ${isList ? '' : styles.active}`}>Grid</span>
      <button
        type="button"
        role="switch"
        aria-checked={isList}
        aria-label="Plan this week as a list"
        aria-disabled={locked ? true : undefined}
        className={styles.switch}
        onClick={handleClick}
      >
        <span className={styles.knob}>{locked && <LockIcon />}</span>
      </button>
      <span className={`${styles.label} ${isList ? styles.active : ''}`}>List</span>
    </span>
  )
}
