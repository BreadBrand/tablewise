import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { SignupPage } from './SignupPage'
import { useAuth } from '../lib/AuthContext'
import { ApiError } from '../lib/api'

vi.mock('../lib/AuthContext', () => ({ useAuth: vi.fn() }))
const mockedUseAuth = vi.mocked(useAuth)

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/signup']}>
      <Routes>
        <Route path="/signup" element={<SignupPage />} />
        <Route path="/recipes" element={<p>recipes page</p>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('SignupPage', () => {
  it('submits the form and navigates to /recipes on success', async () => {
    const signup = vi.fn().mockResolvedValue(undefined)
    mockedUseAuth.mockReturnValue({
      user: null,
      isAuthenticated: false,
      isLoading: false,
      signup,
      login: vi.fn(),
      logout: vi.fn(),
      deleteAccount: vi.fn(),
    })
    const user = userEvent.setup()
    renderPage()

    await user.type(screen.getByLabelText('Email'), 'a@example.com')
    await user.type(screen.getByLabelText('Password'), 'correct-horse-battery-staple')
    await user.click(screen.getByRole('button', { name: /sign up/i }))

    expect(signup).toHaveBeenCalledWith('a@example.com', 'correct-horse-battery-staple')
    await waitFor(() => expect(screen.getByText('recipes page')).toBeInTheDocument())
  })

  it('shows the server error message and does not navigate on failure', async () => {
    const signup = vi.fn().mockRejectedValue(new ApiError(409, 'email_taken', 'email is already registered'))
    mockedUseAuth.mockReturnValue({
      user: null,
      isAuthenticated: false,
      isLoading: false,
      signup,
      login: vi.fn(),
      logout: vi.fn(),
      deleteAccount: vi.fn(),
    })
    const user = userEvent.setup()
    renderPage()

    await user.type(screen.getByLabelText('Email'), 'a@example.com')
    await user.type(screen.getByLabelText('Password'), 'correct-horse-battery-staple')
    await user.click(screen.getByRole('button', { name: /sign up/i }))

    expect(await screen.findByText('email is already registered')).toBeInTheDocument()
    expect(screen.queryByText('recipes page')).not.toBeInTheDocument()
  })
})
