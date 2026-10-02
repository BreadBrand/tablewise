import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider, useAuth } from './AuthContext'
import * as api from './api'

vi.mock('./api', async () => {
  const actual = await vi.importActual<typeof api>('./api')
  return {
    ...actual,
    refresh: vi.fn(),
    signup: vi.fn(),
    login: vi.fn(),
    logout: vi.fn(),
    deleteAccount: vi.fn(),
    setAccessToken: vi.fn(),
  }
})

const mockedApi = vi.mocked(api)

function Probe() {
  const auth = useAuth()
  return (
    <div>
      <p data-testid="loading">{String(auth.isLoading)}</p>
      <p data-testid="authenticated">{String(auth.isAuthenticated)}</p>
      <p data-testid="email">{auth.user?.email ?? 'none'}</p>
      <button onClick={() => auth.signup('a@example.com', 'password123')}>signup</button>
      <button onClick={() => auth.login('a@example.com', 'password123')}>login</button>
      <button onClick={() => auth.logout()}>logout</button>
      <button onClick={() => auth.deleteAccount('the-password').catch(() => {})}>delete account</button>
    </div>
  )
}

describe('AuthContext', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('starts loading, then marks authenticated when the boot refresh succeeds', async () => {
    mockedApi.refresh.mockResolvedValue('a-token')

    render(
      <AuthProvider>
        <Probe />
      </AuthProvider>,
    )

    expect(screen.getByTestId('loading').textContent).toBe('true')

    await waitFor(() => expect(screen.getByTestId('loading').textContent).toBe('false'))
    expect(screen.getByTestId('authenticated').textContent).toBe('true')
    expect(screen.getByTestId('email').textContent).toBe('none')
  })

  it('marks unauthenticated when the boot refresh fails (no session / expired)', async () => {
    mockedApi.refresh.mockRejectedValue(new api.ApiError(401, 'invalid_refresh_token', 'no session'))

    render(
      <AuthProvider>
        <Probe />
      </AuthProvider>,
    )

    await waitFor(() => expect(screen.getByTestId('loading').textContent).toBe('false'))
    expect(screen.getByTestId('authenticated').textContent).toBe('false')
  })

  describe('when the boot refresh cannot reach the server', () => {
    function renderProbe() {
      return render(
        <AuthProvider>
          <Probe />
        </AuthProvider>,
      )
    }

    it('keeps a previously signed-in person signed in on a network failure', async () => {
      mockedApi.refresh.mockResolvedValueOnce('a-token')
      const first = renderProbe()
      await waitFor(() => expect(screen.getByTestId('authenticated').textContent).toBe('true'))
      first.unmount()

      mockedApi.refresh.mockRejectedValue(new TypeError('Failed to fetch'))
      renderProbe()

      await waitFor(() => expect(screen.getByTestId('loading').textContent).toBe('false'))
      expect(screen.getByTestId('authenticated').textContent).toBe('true')
    })

    it('keeps a previously signed-in person signed in when the server answers with an error status', async () => {
      mockedApi.refresh.mockResolvedValueOnce('a-token')
      const first = renderProbe()
      await waitFor(() => expect(screen.getByTestId('authenticated').textContent).toBe('true'))
      first.unmount()

      mockedApi.refresh.mockRejectedValue(new api.ApiError(503, 'unavailable', 'try later'))
      renderProbe()

      await waitFor(() => expect(screen.getByTestId('loading').textContent).toBe('false'))
      expect(screen.getByTestId('authenticated').textContent).toBe('true')
    })

    it('does not sign in someone who has never had a session', async () => {
      mockedApi.refresh.mockRejectedValue(new TypeError('Failed to fetch'))

      renderProbe()

      await waitFor(() => expect(screen.getByTestId('loading').textContent).toBe('false'))
      expect(screen.getByTestId('authenticated').textContent).toBe('false')
    })

    it('forgets the session once the server rejects it, so a later network failure does not sign them back in', async () => {
      mockedApi.refresh.mockResolvedValueOnce('a-token')
      const first = renderProbe()
      await waitFor(() => expect(screen.getByTestId('authenticated').textContent).toBe('true'))
      first.unmount()

      mockedApi.refresh.mockRejectedValueOnce(new api.ApiError(401, 'invalid_refresh_token', 'expired'))
      const second = renderProbe()
      await waitFor(() => expect(screen.getByTestId('loading').textContent).toBe('false'))
      expect(screen.getByTestId('authenticated').textContent).toBe('false')
      second.unmount()

      mockedApi.refresh.mockRejectedValue(new TypeError('Failed to fetch'))
      renderProbe()
      await waitFor(() => expect(screen.getByTestId('loading').textContent).toBe('false'))
      expect(screen.getByTestId('authenticated').textContent).toBe('false')
    })

    it('remembers a login, and forgets it again on logout', async () => {
      mockedApi.refresh.mockRejectedValue(new api.ApiError(401, 'invalid_refresh_token', 'no session'))
      mockedApi.login.mockResolvedValue({ accessToken: 'tok', user: { id: '1', email: 'a@example.com' } })
      mockedApi.logout.mockResolvedValue(undefined)
      const user = userEvent.setup()
      const first = renderProbe()
      await waitFor(() => expect(screen.getByTestId('loading').textContent).toBe('false'))
      await act(() => user.click(screen.getByText('login')))
      first.unmount()

      mockedApi.refresh.mockRejectedValue(new TypeError('Failed to fetch'))
      const second = renderProbe()
      await waitFor(() => expect(screen.getByTestId('loading').textContent).toBe('false'))
      expect(screen.getByTestId('authenticated').textContent).toBe('true')

      await act(() => user.click(screen.getByText('logout')))
      second.unmount()

      renderProbe()
      await waitFor(() => expect(screen.getByTestId('loading').textContent).toBe('false'))
      expect(screen.getByTestId('authenticated').textContent).toBe('false')
    })
  })

  it('login sets the user and marks authenticated', async () => {
    mockedApi.refresh.mockRejectedValue(new api.ApiError(401, 'invalid_refresh_token', 'no session'))
    mockedApi.login.mockResolvedValue({
      accessToken: 'tok',
      user: { id: '1', email: 'a@example.com' },
    })

    const user = userEvent.setup()
    render(
      <AuthProvider>
        <Probe />
      </AuthProvider>,
    )
    await waitFor(() => expect(screen.getByTestId('loading').textContent).toBe('false'))

    await act(() => user.click(screen.getByText('login')))

    expect(screen.getByTestId('authenticated').textContent).toBe('true')
    expect(screen.getByTestId('email').textContent).toBe('a@example.com')
  })

  it('logout clears authentication even when the server call fails', async () => {
    mockedApi.refresh.mockResolvedValue('a-token')
    mockedApi.logout.mockRejectedValue(new Error('network error'))

    const user = userEvent.setup()
    render(
      <AuthProvider>
        <Probe />
      </AuthProvider>,
    )
    await waitFor(() => expect(screen.getByTestId('authenticated').textContent).toBe('true'))

    await act(() => user.click(screen.getByText('logout')))

    expect(screen.getByTestId('authenticated').textContent).toBe('false')
  })

  it('deleteAccount clears authentication and the stored token without calling logout', async () => {
    mockedApi.refresh.mockResolvedValue('a-token')
    mockedApi.deleteAccount.mockResolvedValue(undefined)

    const user = userEvent.setup()
    render(
      <AuthProvider>
        <Probe />
      </AuthProvider>,
    )
    await waitFor(() => expect(screen.getByTestId('authenticated').textContent).toBe('true'))

    await act(() => user.click(screen.getByText('delete account')))

    expect(mockedApi.deleteAccount).toHaveBeenCalledWith('the-password')
    expect(mockedApi.logout).not.toHaveBeenCalled()
    expect(mockedApi.setAccessToken).toHaveBeenLastCalledWith(null)
    expect(screen.getByTestId('authenticated').textContent).toBe('false')
  })

  it('deleteAccount keeps the session when the server refuses', async () => {
    mockedApi.refresh.mockResolvedValue('a-token')
    mockedApi.deleteAccount.mockRejectedValue(new api.ApiError(403, 'invalid_password', 'password is incorrect'))

    const user = userEvent.setup()
    render(
      <AuthProvider>
        <Probe />
      </AuthProvider>,
    )
    await waitFor(() => expect(screen.getByTestId('authenticated').textContent).toBe('true'))

    await act(() => user.click(screen.getByText('delete account')))

    expect(screen.getByTestId('authenticated').textContent).toBe('true')
  })

  it('deleteAccount treats a 404 as success, since a lost first response means the account is already gone', async () => {
    mockedApi.refresh.mockResolvedValue('a-token')
    mockedApi.deleteAccount.mockRejectedValue(new api.ApiError(404, 'not_found', 'user not found'))

    const user = userEvent.setup()
    render(
      <AuthProvider>
        <Probe />
      </AuthProvider>,
    )
    await waitFor(() => expect(screen.getByTestId('authenticated').textContent).toBe('true'))

    await act(() => user.click(screen.getByText('delete account')))

    expect(mockedApi.setAccessToken).toHaveBeenLastCalledWith(null)
    expect(screen.getByTestId('authenticated').textContent).toBe('false')
  })
})
