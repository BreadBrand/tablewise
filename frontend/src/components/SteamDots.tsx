import styles from './SteamDots.module.css'

// Inline "working" indicator for a button label. Purely decorative: the
// button's own text ("Saving", etc.) carries the meaning.
export function SteamDots() {
  return (
    <span className={styles.dots} aria-hidden="true">
      <i className={styles.dot} />
      <i className={styles.dot} />
      <i className={styles.dot} />
    </span>
  )
}
