import styles from './FlameLoader.module.css'

function Flame() {
  return (
    <svg className={styles.flame} viewBox="0 0 10 16" focusable="false">
      <path
        className={styles.outer}
        d="M5 0 C6 4 10 7 10 11 A5 5 0 0 1 0 11 C0 8 2.5 6.5 3 3.5 C3.8 4.5 4.5 3 5 0 Z"
      />
      <path className={styles.core} d="M5 7 C6 9 7.5 10 7.5 12 A2.5 2.5 0 0 1 2.5 12 C2.5 10.5 4.2 9.5 5 7 Z" />
    </svg>
  )
}

// On-page (not in a button) loading indicator: three burner flames.
// "Loading…" is for assistive tech; the flames are decorative.
export function FlameLoader() {
  return (
    <div className={styles.root} role="status">
      <span className="sr-only">Loading…</span>
      <span className={styles.flames} aria-hidden="true">
        <Flame />
        <Flame />
        <Flame />
      </span>
    </div>
  )
}
