import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { HomeRoute } from './HomeRoute'
import { useAuth } from '../lib/AuthContext'

vi.mock('../lib/AuthContext', () => ({
  useAuth: vi.fn(),
}))

const mockedUseAuth = vi.mocked(useAuth)

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/" element={<HomeRoute />} />
        <Route path="/recipes" element={<p>recipes page</p>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('HomeRoute', () => {
  beforeEach(() => {
    vi.spyOn(performance, 'now').mockReturnValue(10_000)
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('shows the landing page when not authenticated', () => {
    mockedUseAuth.mockReturnValue({
      isAuthenticated: false,
      isLoading: false,
      user: null,
      signup: vi.fn(),
      login: vi.fn(),
      logout: vi.fn(),
      deleteAccount: vi.fn(),
    })

    renderAt('/')

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Plan your week.')
  })

  it('redirects a logged-in user straight to /recipes', () => {
    mockedUseAuth.mockReturnValue({
      isAuthenticated: true,
      isLoading: false,
      user: { id: '1', email: 'a@example.com' },
      signup: vi.fn(),
      login: vi.fn(),
      logout: vi.fn(),
      deleteAccount: vi.fn(),
    })

    renderAt('/')

    expect(screen.getByText('recipes page')).toBeInTheDocument()
  })

  it('shows a loading state while the session check is in flight', () => {
    mockedUseAuth.mockReturnValue({
      isAuthenticated: false,
      isLoading: true,
      user: null,
      signup: vi.fn(),
      login: vi.fn(),
      logout: vi.fn(),
      deleteAccount: vi.fn(),
    })

    renderAt('/')

    expect(screen.queryByRole('heading', { level: 1 })).not.toBeInTheDocument()
    expect(screen.queryByText('recipes page')).not.toBeInTheDocument()
  })
})
