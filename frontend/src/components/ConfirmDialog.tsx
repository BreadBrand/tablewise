import type { ReactNode } from 'react'
import { Modal } from './Modal'
import styles from './ConfirmDialog.module.css'

interface Props {
  isOpen: boolean
  title: string
  message: ReactNode
  // Name the action ("Delete list", "Clear plan"), not "OK", so the button says
  // what it will do.
  confirmLabel: string
  onConfirm: () => void
  onCancel: () => void
}

// The in-app replacement for window.confirm() on destructive actions: the
// native dialog looks like the browser's rather than the app's, and on a phone
// PWA it can't be styled or explain what will be lost. Escape, the backdrop and
// the close button all cancel (that is Modal's onClose). Focus starts on
// Cancel, so a stray Enter or tap-through cannot destroy anything.
export function ConfirmDialog({ isOpen, title, message, confirmLabel, onConfirm, onCancel }: Props) {
  return (
    <Modal isOpen={isOpen} onClose={onCancel} title={title} narrow>
      <p className={styles.message}>{message}</p>
      <div className={styles.actions}>
        <button type="button" className="secondary" onClick={onCancel} autoFocus>
          Cancel
        </button>
        <button type="button" className="danger" onClick={onConfirm}>
          {confirmLabel}
        </button>
      </div>
    </Modal>
  )
}
