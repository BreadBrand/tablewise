import type { ReactNode } from 'react'
import { Modal } from './Modal'
import styles from './ConfirmDialog.module.css'

interface Props {
  isOpen: boolean
  title: string
  message: ReactNode
  confirmLabel: string
  onConfirm: () => void
  onCancel: () => void
}

export function ConfirmDialog({ isOpen, title, message, confirmLabel, onConfirm, onCancel }: Props) {
  return (
    <Modal isOpen={isOpen} onClose={onCancel} title={title} narrow>
      <div className={styles.message}>{message}</div>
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
