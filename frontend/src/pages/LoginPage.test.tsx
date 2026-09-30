import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { LoginPage } from './LoginPage'
import { useAuth } from '../lib/AuthContext'
import { ApiError } from '../lib/api'

vi.mock('../lib/AuthContext', () => ({ useAuth: vi.fn() }))
const mockedUseAuth = vi.mocked(useAuth)

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/login']}>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/recipes" element={<p>recipes page</p>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('LoginPage', () => {
  it('submits the form and navigates to /recipes on success', async () => {
    const login = vi.fn().mockResolvedValue(undefined)
    mockedUseAuth.mockReturnValue({
      user: null,
      isAuthenticated: false,
      isLoading: false,
      signup: vi.fn(),
      login,
      logout: vi.fn(),
      deleteAccount: vi.fn(),
    })
    const user = userEvent.setup()
    renderPage()

    await user.type(screen.getByLabelText('Email'), 'a@example.com')
    await user.type(screen.getByLabelText('Password'), 'correct-horse-battery-staple')
    await user.click(screen.getByRole('button', { name: /log in/i }))

    expect(login).toHaveBeenCalledWith('a@example.com', 'correct-horse-battery-staple')
    await waitFor(() => expect(screen.getByText('recipes page')).toBeInTheDocument())
  })

  it('shows the server error message on invalid credentials', async () => {
    const login = vi.fn().mockRejectedValue(new ApiError(401, 'invalid_credentials', 'invalid email or password'))
    mockedUseAuth.mockReturnValue({
      user: null,
      isAuthenticated: false,
      isLoading: false,
      signup: vi.fn(),
      login,
      logout: vi.fn(),
      deleteAccount: vi.fn(),
    })
    const user = userEvent.setup()
    renderPage()

    await user.type(screen.getByLabelText('Email'), 'a@example.com')
    await user.type(screen.getByLabelText('Password'), 'wrong-password')
    await user.click(screen.getByRole('button', { name: /log in/i }))

    expect(await screen.findByText('invalid email or password')).toBeInTheDocument()
  })
})
