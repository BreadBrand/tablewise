import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { SettingsPage } from './SettingsPage'
import { TestQueryProvider } from '../test/TestQueryProvider'
import { useAuth } from '../lib/AuthContext'
import * as api from '../lib/api'
import { ApiError } from '../lib/api'

vi.mock('../lib/AuthContext', () => ({ useAuth: vi.fn() }))
const mockedUseAuth = vi.mocked(useAuth)

vi.mock('../lib/api', async () => {
  const actual = await vi.importActual<typeof api>('../lib/api')
  return {
    ...actual,
    getHouseholdMembers: vi.fn(),
    getHouseholdInvites: vi.fn(),
    sendHouseholdInvite: vi.fn(),
    acceptHouseholdInvite: vi.fn(),
    declineHouseholdInvite: vi.fn(),
    cancelHouseholdInvite: vi.fn(),
    leaveHousehold: vi.fn(),
    getJudgeStatus: vi.fn(),
  }
})

const mockedMembers = vi.mocked(api.getHouseholdMembers)
const mockedInvites = vi.mocked(api.getHouseholdInvites)
const mockedSendInvite = vi.mocked(api.sendHouseholdInvite)
const mockedAccept = vi.mocked(api.acceptHouseholdInvite)
const mockedDecline = vi.mocked(api.declineHouseholdInvite)
const mockedCancel = vi.mocked(api.cancelHouseholdInvite)
const mockedLeave = vi.mocked(api.leaveHousehold)
const mockedJudgeStatus = vi.mocked(api.getJudgeStatus)

function renderPage() {
  return render(
    <TestQueryProvider>
      <SettingsPage />
    </TestQueryProvider>,
  )
}

describe('SettingsPage', () => {
  beforeEach(() => {
    mockedUseAuth.mockReturnValue({
      user: { id: 'u1', email: 'me@example.com' },
      isAuthenticated: true,
      isLoading: false,
      signup: vi.fn(),
      login: vi.fn(),
      logout: vi.fn(),
      deleteAccount: vi.fn(),
    })
    mockedMembers.mockReset().mockResolvedValue([{ userId: 'u1', email: 'me@example.com' }])
    mockedInvites.mockReset().mockResolvedValue({ sent: [], received: [] })
    mockedSendInvite.mockReset()
    mockedAccept.mockReset()
    mockedDecline.mockReset()
    mockedCancel.mockReset()
    mockedLeave.mockReset()
    mockedJudgeStatus.mockReset().mockResolvedValue({ enabled: true, healthy: true, message: '' })
  })

  it('shows current household members', async () => {
    renderPage()
    expect(await screen.findByText('me@example.com')).toBeInTheDocument()
  })

  it('shows the automatic-merging status line', async () => {
    mockedJudgeStatus.mockResolvedValue({ enabled: true, healthy: true, message: '' })
    renderPage()

    expect(await screen.findByText(/Automatic merging: on/i)).toBeInTheDocument()
  })

  it('shows the key-rejected message when unhealthy', async () => {
    mockedJudgeStatus.mockResolvedValue({ enabled: true, healthy: false, message: 'off (key rejected)' })
    renderPage()

    expect(await screen.findByText(/Automatic merging: off \(key rejected\)/i)).toBeInTheDocument()
  })

  it('sends an invite by email', async () => {
    mockedSendInvite.mockResolvedValue({ id: 'i1', invitingEmail: 'me@example.com', invitedEmail: 'partner@example.com', status: 'pending' })
    const user = userEvent.setup()
    renderPage()

    await user.type(await screen.findByLabelText(/invite by email/i), 'partner@example.com')
    await user.click(screen.getByRole('button', { name: /send invite/i }))

    await waitFor(() => expect(mockedSendInvite).toHaveBeenCalledWith('partner@example.com'))
  })

  it('shows a received invite with accept/decline actions', async () => {
    mockedInvites.mockResolvedValue({
      sent: [],
      received: [{ id: 'i2', invitingEmail: 'partner@example.com', invitedEmail: 'me@example.com', status: 'pending' }],
    })
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('partner@example.com')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /accept/i }))

    await waitFor(() => expect(mockedAccept).toHaveBeenCalledWith('i2'))
  })

  it('cancels a sent invite', async () => {
    mockedInvites.mockResolvedValue({
      sent: [{ id: 'i3', invitingEmail: 'me@example.com', invitedEmail: 'partner@example.com', status: 'pending' }],
      received: [],
    })
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('partner@example.com')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /cancel/i }))

    await waitFor(() => expect(mockedCancel).toHaveBeenCalledWith('i3'))
  })

  it('leaves the household', async () => {
    mockedMembers.mockResolvedValue([
      { userId: 'u1', email: 'me@example.com' },
      { userId: 'u2', email: 'partner@example.com' },
    ])
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('partner@example.com')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /leave household/i }))
    await user.click(screen.getByRole('button', { name: /confirm/i }))

    await waitFor(() => expect(mockedLeave).toHaveBeenCalled())
  })

  it('shows an error and resets the confirm step when leaving fails', async () => {
    mockedMembers.mockResolvedValue([
      { userId: 'u1', email: 'me@example.com' },
      { userId: 'u2', email: 'partner@example.com' },
    ])
    mockedLeave.mockRejectedValue(new ApiError(409, 'household_conflict', 'You cannot leave right now.'))
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('partner@example.com')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /leave household/i }))
    await user.click(screen.getByRole('button', { name: /confirm/i }))

    expect(await screen.findByText('You cannot leave right now.')).toBeInTheDocument()
    // the confirm step should reset rather than stay stuck open silently
    expect(screen.queryByRole('button', { name: /confirm/i })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: /leave household/i })).toBeInTheDocument()
  })

  it('shows an error when canceling a sent invite fails', async () => {
    mockedInvites.mockResolvedValue({
      sent: [{ id: 'i3', invitingEmail: 'me@example.com', invitedEmail: 'partner@example.com', status: 'pending' }],
      received: [],
    })
    mockedCancel.mockRejectedValue(new ApiError(404, 'not_found', 'That invite no longer exists.'))
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('partner@example.com')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /cancel/i }))

    expect(await screen.findByText('That invite no longer exists.')).toBeInTheDocument()
  })
})
