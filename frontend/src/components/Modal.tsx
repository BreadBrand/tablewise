import { useEffect, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import styles from './Modal.module.css'

interface Props {
  isOpen: boolean
  onClose: () => void
  title: string
  children: ReactNode
  // A compact width for short prompts (see ConfirmDialog); the default suits
  // forms.
  narrow?: boolean
}

// A generic centered dialog: backdrop, Escape/backdrop/close-button to
// close, body scroll locked while open -- the desktop counterpart to
// BottomSheet (which is deliberately bottom-anchored for mobile and reused
// as-is here rather than duplicated, since the interaction logic is
// identical). Has no planner-specific knowledge, so any future "do this in
// a dialog" flow can reuse it.
//
// Rendered via a portal into document.body rather than in place: a caller
// like RecipePicker has `position: sticky` on its own root (for the sidebar
// layout), and `position: sticky` always creates a new stacking context --
// a position:fixed descendant nested inside it gets trapped within that
// context, so a later DOM sibling (the planner grid table) paints over the
// entire modal no matter how high the modal's own z-index is set. Portaling
// to body sidesteps the whole class of "some ancestor's stacking context
// traps this" bug, not just this one instance of it.
export function Modal({ isOpen, onClose, title, children, narrow = false }: Props) {
  useEffect(() => {
    if (!isOpen) return

    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'

    function handleKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', handleKeyDown)

    return () => {
      document.body.style.overflow = previousOverflow
      window.removeEventListener('keydown', handleKeyDown)
    }
  }, [isOpen, onClose])

  if (!isOpen) return null

  return createPortal(
    <div
      className={styles.backdrop}
      data-testid="modal-backdrop"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <div className={narrow ? `${styles.dialog} ${styles.narrow}` : styles.dialog} role="dialog" aria-modal="true" aria-label={title}>
        <div className={styles.header}>
          <h2>{title}</h2>
          <button type="button" className={styles.closeButton} onClick={onClose} aria-label="Close">
            &times;
          </button>
        </div>
        <div className={styles.body}>{children}</div>
      </div>
    </div>,
    document.body,
  )
}
