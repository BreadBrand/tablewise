import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { LandingPage } from './LandingPage'

describe('LandingPage', () => {
  it('renders the headline and a signup call-to-action', () => {
    render(
      <MemoryRouter>
        <LandingPage />
      </MemoryRouter>,
    )

    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Plan your week.')
    const ctaLinks = screen.getAllByRole('link', { name: /get started free/i })
    expect(ctaLinks.length).toBeGreaterThan(0)
    for (const link of ctaLinks) {
      expect(link).toHaveAttribute('href', '/signup')
    }
  })

  it('links to login for an existing user', () => {
    render(
      <MemoryRouter>
        <LandingPage />
      </MemoryRouter>,
    )

    const loginLinks = screen.getAllByRole('link', { name: /log in/i })
    expect(loginLinks.length).toBeGreaterThan(0)
    for (const link of loginLinks) {
      expect(link).toHaveAttribute('href', '/login')
    }
  })

  it('does not link to any unbuilt pages (how it works, pricing, blog)', () => {
    render(
      <MemoryRouter>
        <LandingPage />
      </MemoryRouter>,
    )

    expect(screen.queryByText(/how it works/i)).not.toBeInTheDocument()
    expect(screen.queryByText(/pricing/i)).not.toBeInTheDocument()
    expect(screen.queryByText(/blog/i)).not.toBeInTheDocument()
  })

  it('puts the page content in a main landmark with no skipped heading level', () => {
    render(
      <MemoryRouter>
        <LandingPage />
      </MemoryRouter>,
    )

    const main = screen.getByRole('main')
    expect(main).toContainElement(screen.getByRole('heading', { level: 1 }))
    expect(screen.queryAllByRole('heading', { level: 3 })).toHaveLength(0)
    expect(screen.getByRole('heading', { level: 2, name: 'Smart planning' })).toBeInTheDocument()
  })

  it('offers the hero screenshot as WebP and loads it ahead of other images', () => {
    const { container } = render(
      <MemoryRouter>
        <LandingPage />
      </MemoryRouter>,
    )

    expect(container.querySelector('picture source')).toHaveAttribute('srcset', '/hero-grocery-list.webp')
    expect(screen.getByAltText(/grocery list in Tablewise/i)).toHaveAttribute('fetchpriority', 'high')
  })
})
