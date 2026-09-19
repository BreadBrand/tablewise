import { useEffect, useRef } from 'react'
import styles from './Toast.module.css'

const TOAST_MS = 4000

interface ToastProps {
  toast: { id: number; text: string } | null
  onDismiss: (id: number) => void
}

export function Toast({ toast, onDismiss }: ToastProps) {
  const onDismissRef = useRef(onDismiss)
  const toastId = toast?.id
  useEffect(() => {
    onDismissRef.current = onDismiss
  }, [onDismiss])

  useEffect(() => {
    if (toastId === undefined) return
    const timer = setTimeout(() => onDismissRef.current(toastId), TOAST_MS)
    return () => clearTimeout(timer)
  }, [toastId])

  // The live region is always mounted: screen readers only announce text that
  // changes inside a region that already existed.
  return (
    <div className={styles.region} role="status" aria-live="polite">
      {toast && <p className={styles.toast}>{toast.text}</p>}
    </div>
  )
}
