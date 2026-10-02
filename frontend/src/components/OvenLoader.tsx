import { useId } from 'react'
import styles from './OvenLoader.module.css'

// Full-page loading indicator (belowHeader: leave the app nav showing above
// it): a front-view cabinet oven with a breathing
// window light, rising steam and ticking knobs. The "Loading…" text is for
// screen readers; the sighted caption is decorative.
export function OvenLoader({ belowHeader = false }: { belowHeader?: boolean }) {
  const gradientId = useId()

  return (
    <div className={`${styles.root} ${belowHeader ? styles.belowHeader : ''}`} role="status">
      <span className="sr-only">Loading…</span>
      <div className={styles.visual} aria-hidden="true">
        <svg className={styles.oven} viewBox="0 0 160 190" focusable="false">
          <defs>
            <radialGradient id={gradientId} cx="50%" cy="65%" r="70%">
              <stop offset="0" stopColor="var(--color-olive)" stopOpacity="1" />
              <stop offset="1" stopColor="var(--color-olive)" stopOpacity="0.25" />
            </radialGradient>
          </defs>
          <path className={`${styles.wisp} ${styles.wisp1}`} d="M52 34 C46 26 58 20 52 12 S58 2 52 -6" />
          <path className={`${styles.wisp} ${styles.wisp2}`} d="M80 34 C74 26 86 20 80 12 S86 2 80 -6" />
          <path className={`${styles.wisp} ${styles.wisp3}`} d="M108 34 C102 26 114 20 108 12 S114 2 108 -6" />
          <rect x="18" y="176" width="14" height="10" rx="3" fill="var(--color-walnut-light)" />
          <rect x="128" y="176" width="14" height="10" rx="3" fill="var(--color-walnut-light)" />
          <rect x="10" y="40" width="140" height="138" rx="12" fill="var(--color-walnut)" />
          <rect x="16" y="46" width="128" height="30" rx="7" fill="var(--color-walnut-light)" />
          <g fill="var(--color-oat)">
            {[
              [34, styles.knob1],
              [56, styles.knob2],
              [104, styles.knob3],
              [126, styles.knob4],
            ].map(([cx, cls]) => (
              <g key={cx} className={`${styles.knob} ${cls}`}>
                <circle cx={cx as number} cy="61" r="8" />
                <rect x={(cx as number) - 1} y="54" width="2" height="7" rx="1" fill="var(--color-walnut)" />
              </g>
            ))}
          </g>
          <rect x="68" y="55" width="24" height="12" rx="3" fill="#2a1d15" />
          <rect className={styles.light} x="71" y="59" width="18" height="4" rx="2" fill="var(--color-olive)" />
          <rect x="16" y="84" width="128" height="88" rx="8" fill="var(--color-walnut-light)" />
          <rect x="26" y="92" width="108" height="6" rx="3" fill="var(--color-oat)" />
          <rect x="28" y="106" width="104" height="56" rx="6" fill="#2a1d15" />
          <rect className={styles.light} x="28" y="106" width="104" height="56" rx="6" fill={`url(#${gradientId})`} />
          <g stroke="#2a1d15" strokeWidth="2" strokeLinecap="round" opacity="0.55">
            <line x1="34" y1="132" x2="126" y2="132" />
            <line x1="34" y1="150" x2="126" y2="150" />
          </g>
          <path d="M60 150 C60 138 70 132 80 132 S100 138 100 150 Z" fill="var(--color-walnut)" opacity="0.75" />
          <path d="M36 112 L58 112 L44 156 L36 156 Z" fill="#fff" opacity="0.07" />
        </svg>
        <p className={styles.caption}>Warming up…</p>
      </div>
    </div>
  )
}
