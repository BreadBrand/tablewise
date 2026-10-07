import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Layout } from './Layout'

const mockLogout = vi.fn()
let mockIsAuthenticated = true

vi.mock('../lib/AuthContext', () => ({
  useAuth: () => ({ isAuthenticated: mockIsAuthenticated, logout: mockLogout }),
}))

vi.mock('./LiveSync', () => ({ LiveSync: () => null }))

const originalMatchMedia = window.matchMedia

function setPhone(isPhone: boolean) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: isPhone && query === '(max-width: 639px)',
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia
}

function renderLayout(initialPath = '/recipes') {
  return render(
    <MemoryRouter initialEntries={[initialPath]}>
      <Routes>
        <Route element={<Layout />}>
          <Route path="/recipes" element={<p>recipes page</p>} />
          <Route path="/recipes/new" element={<p>new recipe page</p>} />
          <Route path="/planner" element={<p>planner page</p>} />
          <Route path="/settings" element={<p>settings page</p>} />
        </Route>
        <Route path="/" element={<p>landing page</p>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('Layout navigation', () => {
  beforeEach(() => {
    mockIsAuthenticated = true
    mockLogout.mockReset().mockResolvedValue(undefined)
  })

  afterEach(() => {
    window.matchMedia = originalMatchMedia
  })

  it('shows every link and both buttons in the bar on a wide screen, with no menu button', () => {
    setPhone(false)
    renderLayout()

    expect(screen.getByRole('link', { name: 'Recipes' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Planner' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Settings' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'New recipe' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Log out' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Menu' })).not.toBeInTheDocument()
  })

  it('shows only the logo and a menu button on a phone, with the links tucked away', () => {
    setPhone(true)
    renderLayout()

    const menuButton = screen.getByRole('button', { name: 'Menu' })
    expect(menuButton).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('link', { name: 'Planner' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Log out' })).not.toBeInTheDocument()
  })

  it('opens a drawer with the links, New recipe and Log out from the menu button', async () => {
    setPhone(true)
    const user = userEvent.setup()
    renderLayout()

    await user.click(screen.getByRole('button', { name: 'Menu' }))

    const drawer = screen.getByRole('dialog', { name: 'Menu' })
    expect(screen.getByRole('button', { name: 'Menu', expanded: true })).toBeInTheDocument()
    expect(within(drawer).getByRole('link', { name: 'Recipes' })).toBeInTheDocument()
    expect(within(drawer).getByRole('link', { name: 'Planner' })).toBeInTheDocument()
    expect(within(drawer).getByRole('link', { name: 'Settings' })).toBeInTheDocument()
    expect(within(drawer).getByRole('link', { name: 'New recipe' })).toHaveAttribute('href', '/recipes/new')
    expect(within(drawer).getByRole('button', { name: 'Log out' })).toBeInTheDocument()
  })

  it('marks the page you are on in the drawer', async () => {
    setPhone(true)
    const user = userEvent.setup()
    renderLayout('/planner')

    await user.click(screen.getByRole('button', { name: 'Menu' }))

    expect(screen.getByRole('link', { name: 'Planner' })).toHaveAttribute('aria-current', 'page')
    expect(screen.getByRole('link', { name: 'Recipes' })).not.toHaveAttribute('aria-current')
  })

  it('goes to the page and closes the drawer when a link is chosen', async () => {
    setPhone(true)
    const user = userEvent.setup()
    renderLayout()

    await user.click(screen.getByRole('button', { name: 'Menu' }))
    await user.click(screen.getByRole('link', { name: 'Planner' }))

    expect(screen.getByText('planner page')).toBeInTheDocument()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('logs out, returns to the landing page and closes the drawer', async () => {
    setPhone(true)
    const user = userEvent.setup()
    renderLayout()

    await user.click(screen.getByRole('button', { name: 'Menu' }))
    await user.click(screen.getByRole('button', { name: 'Log out' }))

    expect(mockLogout).toHaveBeenCalledOnce()
    expect(await screen.findByText('landing page')).toBeInTheDocument()
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('has no menu button for a signed-out visitor on a phone', () => {
    setPhone(true)
    mockIsAuthenticated = false
    renderLayout()

    expect(screen.queryByRole('button', { name: 'Menu' })).not.toBeInTheDocument()
  })
})
