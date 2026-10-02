import styles from './SteamDots.module.css'

export function SteamDots() {
  return (
    <span className={styles.dots} aria-hidden="true">
      <i className={styles.dot} />
      <i className={styles.dot} />
      <i className={styles.dot} />
    </span>
  )
}
