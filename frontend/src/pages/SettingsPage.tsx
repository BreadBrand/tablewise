import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import * as api from '../lib/api'
import { ApiError } from '../lib/api'
import { useAuth } from '../lib/AuthContext'
import { DeleteAccountDialog } from '../components/DeleteAccountDialog'
import { SteamDots } from '../components/SteamDots'
import styles from './SettingsPage.module.css'

export function SettingsPage() {
  const { user, deleteAccount } = useAuth()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [inviteEmail, setInviteEmail] = useState('')
  const [inviteError, setInviteError] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [confirmingLeave, setConfirmingLeave] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [deleteError, setDeleteError] = useState<string | null>(null)

  const { data: members = [] } = useQuery({ queryKey: ['household', 'members'], queryFn: api.getHouseholdMembers })
  const { data: invites = { sent: [], received: [] } } = useQuery({
    queryKey: ['household', 'invites'],
    queryFn: api.getHouseholdInvites,
  })
  const { data: judgeStatus } = useQuery({ queryKey: ['judge', 'status'], queryFn: api.getJudgeStatus })

  const [styleError, setStyleError] = useState<string | null>(null)
  const { data: preferences } = useQuery({ queryKey: ['preferences'], queryFn: api.getPreferences })

  const setStyleMutation = useMutation({
    mutationFn: (planMode: api.PlanMode) => api.setPreferences(planMode),
    onSuccess: (saved) => {
      setStyleError(null)
      queryClient.setQueryData(['preferences'], saved)
    },
    onError: () => setStyleError('Could not save your planning style.'),
  })

  function invalidateHousehold() {
    queryClient.invalidateQueries({ queryKey: ['household'] })
  }

  const sendInviteMutation = useMutation({
    mutationFn: (email: string) => api.sendHouseholdInvite(email),
    onSuccess: () => {
      setInviteEmail('')
      invalidateHousehold()
    },
    onError: (err) => setInviteError(err instanceof ApiError ? err.message : 'Something went wrong.'),
  })

  function handleActionError(err: unknown) {
    setActionError(err instanceof ApiError ? err.message : 'Something went wrong.')
  }

  const acceptMutation = useMutation({
    mutationFn: (id: string) => api.acceptHouseholdInvite(id),
    onSuccess: invalidateHousehold,
    onError: handleActionError,
  })
  const declineMutation = useMutation({
    mutationFn: (id: string) => api.declineHouseholdInvite(id),
    onSuccess: invalidateHousehold,
    onError: handleActionError,
  })
  const cancelMutation = useMutation({
    mutationFn: (id: string) => api.cancelHouseholdInvite(id),
    onSuccess: invalidateHousehold,
    onError: handleActionError,
  })
  const leaveMutation = useMutation({
    mutationFn: () => api.leaveHousehold(),
    onSuccess: invalidateHousehold,
    onError: (err) => {
      handleActionError(err)
      setConfirmingLeave(false)
    },
  })

  const deleteAccountMutation = useMutation({
    mutationFn: (password: string) => deleteAccount(password),
    onSuccess: () => {
      queryClient.clear()
      navigate('/', { replace: true })
    },
    onError: (err) => setDeleteError(err instanceof ApiError ? err.message : 'Something went wrong.'),
  })

  function handleSendInvite(e: FormEvent) {
    e.preventDefault()
    setInviteError(null)
    sendInviteMutation.mutate(inviteEmail)
  }

  function handleAccept(id: string) {
    setActionError(null)
    acceptMutation.mutate(id)
  }

  function handleDecline(id: string) {
    setActionError(null)
    declineMutation.mutate(id)
  }

  function handleCancel(id: string) {
    setActionError(null)
    cancelMutation.mutate(id)
  }

  function handleLeave() {
    setActionError(null)
    leaveMutation.mutate()
  }

  const isShared = members.length > 1

  return (
    <div className={styles.root}>
      <h1>Settings</h1>

      <section className={styles.card}>
        <h2>Account</h2>
        <p>{user?.email ?? 'Signed in'}</p>
        {judgeStatus && (
          <p className={styles.judgeStatus}>
            Automatic merging: {judgeStatus.enabled ? (judgeStatus.healthy ? 'on' : judgeStatus.message) : 'off'}
          </p>
        )}
      </section>

      <section className={styles.card}>
        <h2>Planning style</h2>
        <p className={styles.hint}>How a new week starts. This applies to weeks you haven’t opened yet; a week you’ve already opened keeps its style until you switch it in the planner, which you can do while it has no recipes.</p>
        <div role="radiogroup" aria-label="Planning style" className={styles.styleChoices}>
          <label>
            <input
              type="radio"
              name="planMode"
              value="grid"
              checked={preferences?.planMode === 'grid'}
              onChange={() => setStyleMutation.mutate('grid')}
            />{' '}
            Grid: plan each meal on each day
          </label>
          <label>
            <input
              type="radio"
              name="planMode"
              value="list"
              checked={preferences?.planMode === 'list'}
              onChange={() => setStyleMutation.mutate('list')}
            />{' '}
            List: pick the meals for the week, no days
          </label>
        </div>
        {styleError && <p className="error-text">{styleError}</p>}
      </section>

      <section className={styles.card}>
        <h2>Household</h2>
        <ul className={styles.memberList}>
          {members.map((m) => (
            <li key={m.userId}>{m.email}</li>
          ))}
        </ul>

        {!isShared && (
          <form onSubmit={handleSendInvite} className={styles.inviteForm}>
            <label htmlFor="inviteEmail">Invite by email</label>
            <input
              id="inviteEmail"
              type="email"
              required
              value={inviteEmail}
              onChange={(e) => setInviteEmail(e.target.value)}
            />
            <button type="submit" disabled={sendInviteMutation.isPending}>
              {sendInviteMutation.isPending ? <>Sending<SteamDots /></> : 'Send invite'}
            </button>
          </form>
        )}
        {inviteError && <p className="error-text">{inviteError}</p>}

        {invites.received.length > 0 && (
          <div className={styles.inviteList}>
            <h3>Received invites</h3>
            {invites.received.map((inv) => (
              <div key={inv.id} className={styles.inviteRow}>
                <span>{inv.invitingEmail}</span>
                <button type="button" onClick={() => handleAccept(inv.id)}>
                  Accept
                </button>
                <button type="button" onClick={() => handleDecline(inv.id)}>
                  Decline
                </button>
              </div>
            ))}
          </div>
        )}

        {invites.sent.length > 0 && (
          <div className={styles.inviteList}>
            <h3>Sent invites</h3>
            {invites.sent.map((inv) => (
              <div key={inv.id} className={styles.inviteRow}>
                <span>{inv.invitedEmail}</span>
                <button type="button" onClick={() => handleCancel(inv.id)}>
                  Cancel
                </button>
              </div>
            ))}
          </div>
        )}

        {actionError && <p className="error-text">{actionError}</p>}

        {isShared && (
          <div className={styles.leaveSection}>
            {!confirmingLeave ? (
              <button type="button" className={styles.leave} onClick={() => setConfirmingLeave(true)}>
                Leave household
              </button>
            ) : (
              <div className={styles.leaveConfirm}>
                <p>Leaving will start you fresh with an empty plan and grocery list. Your partner keeps the shared data.</p>
                <button type="button" onClick={handleLeave}>
                  Confirm
                </button>
                <button type="button" onClick={() => setConfirmingLeave(false)}>
                  Never mind
                </button>
              </div>
            )}
          </div>
        )}
      </section>

      <section className={styles.card}>
        <h2>Delete account</h2>
        <p>Permanently delete your account and sign out of every device.</p>
        <button type="button" className={styles.leave} onClick={() => { setDeleteError(null); setDeleting(true) }}>
          Delete account
        </button>
      </section>

      {deleting && (
        <DeleteAccountDialog
          hasPartner={isShared}
          isPending={deleteAccountMutation.isPending}
          error={deleteError}
          onConfirm={(password) => {
            setDeleteError(null)
            deleteAccountMutation.mutate(password)
          }}
          onCancel={() => { if (!deleteAccountMutation.isPending) setDeleting(false) }}
        />
      )}
    </div>
  )
}
