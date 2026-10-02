import { useState, type FormEvent } from 'react'
import { Modal } from './Modal'
import { SteamDots } from './SteamDots'
import styles from './DeleteAccountDialog.module.css'

interface Props {
  // A partner keeps the shared plans, grocery lists and recipes; alone, all of
  // it is deleted. The dialog says which, so nobody is surprised.
  hasPartner: boolean
  isPending: boolean
  error: string | null
  onConfirm: (password: string) => void
  onCancel: () => void
}

// Rendered only while open (the parent mounts and unmounts it), so the password
// field starts empty every time.
export function DeleteAccountDialog({ hasPartner, isPending, error, onConfirm, onCancel }: Props) {
  const [password, setPassword] = useState('')

  function handleSubmit(e: FormEvent) {
    e.preventDefault()
    if (password && !isPending) onConfirm(password)
  }

  return (
    <Modal isOpen onClose={onCancel} title="Delete your account" narrow>
      <form onSubmit={handleSubmit} className={styles.form}>
        <p className={styles.message}>
          This permanently deletes your account and signs you out everywhere. It cannot be undone.{' '}
          {hasPartner
            ? 'Your partner keeps the shared plans, grocery lists and recipes.'
            : 'Everything you created, including your plans, grocery lists and recipes, is deleted, except anything a household you used to share with still uses, which stays with them.'}
        </p>
        <label htmlFor="deleteAccountPassword">Enter your password to confirm</label>
        <input
          id="deleteAccountPassword"
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {error && (
          <p className="error-text" role="alert">
            {error}
          </p>
        )}
        <div className={styles.actions}>
          <button type="button" className="secondary" onClick={onCancel} disabled={isPending}>
            Cancel
          </button>
          <button type="submit" className="danger" disabled={!password || isPending}>
            Delete my account
            {isPending && <SteamDots />}
          </button>
        </div>
      </form>
    </Modal>
  )
}
