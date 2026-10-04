import styles from './Icon.module.css'

function Icon({ path }: { path: string }) {
  return (
    <svg className={styles.icon} viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path d={path} />
    </svg>
  )
}

export function MenuIcon() {
  return <Icon path="M4 7h16M4 12h16M4 17h16" />
}

export function ArrowLeftIcon() {
  return <Icon path="M19 12H5M11 6l-6 6 6 6" />
}

export function ArrowRightIcon() {
  return <Icon path="M5 12h14M13 6l6 6-6 6" />
}
