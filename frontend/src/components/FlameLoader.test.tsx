import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { FlameLoader } from './FlameLoader'
import { SteamDots } from './SteamDots'

describe('FlameLoader', () => {
  it('announces a loading status and hides the flames', () => {
    const { container } = render(<FlameLoader />)

    expect(screen.getByRole('status')).toHaveTextContent('Loading…')
    expect(container.querySelectorAll('svg')).toHaveLength(3)
    expect(container.querySelector('svg')?.closest('[aria-hidden="true"]')).not.toBeNull()
  })
})

describe('SteamDots', () => {
  it('is hidden from assistive tech so the button label stays the accessible name', () => {
    render(
      <button type="button">
        Saving
        <SteamDots />
      </button>,
    )

    expect(screen.getByRole('button', { name: 'Saving' })).toBeInTheDocument()
  })
})
