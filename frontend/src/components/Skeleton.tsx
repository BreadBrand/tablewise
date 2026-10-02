import styles from './Skeleton.module.css'

const ROW_WIDTHS = [
  ['70%', '40%'],
  ['55%', '30%'],
  ['80%', '45%'],
  ['62%', '35%'],
  ['74%', '38%'],
]

// Placeholder for the recipe list while it loads. The visible shapes are
// decorative; the status text is what assistive tech announces.
export function RecipeListSkeleton() {
  return (
    <div className={styles.root} role="status">
      <span className="sr-only">Loading…</span>
      <ul className={styles.list} aria-hidden="true">
        {ROW_WIDTHS.map(([title, meta], i) => (
          <li key={i} className={styles.row}>
            <div className={`${styles.block} ${styles.rowTitle}`} style={{ width: title }} />
            <div className={`${styles.block} ${styles.rowMeta}`} style={{ width: meta }} />
          </li>
        ))}
      </ul>
    </div>
  )
}

const INGREDIENT_COUNT = 4
const STEP_WIDTHS = ['92%', '78%', '85%']

// Placeholder for a recipe's detail pane: title, meta line and the
// ingredients/instructions card.
export function RecipeDetailSkeleton() {
  return (
    <div className={`${styles.root} ${styles.detail}`} role="status">
      <span className="sr-only">Loading…</span>
      <div aria-hidden="true">
        <div className={`${styles.block} ${styles.heading}`} />
        <div className={`${styles.block} ${styles.meta}`} />
        <div className={styles.card}>
          <div className={`${styles.block} ${styles.section}`} />
          {Array.from({ length: INGREDIENT_COUNT }, (_, i) => (
            <div key={i} className={`${styles.block} ${styles.line}`} />
          ))}
          <div className={`${styles.block} ${styles.section}`} />
          {STEP_WIDTHS.map((w, i) => (
            <div key={i} className={`${styles.block} ${styles.line}`} style={{ width: w }} />
          ))}
        </div>
      </div>
    </div>
  )
}
