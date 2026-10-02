import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { OvenLoader } from './OvenLoader'

describe('OvenLoader', () => {
  it('announces a loading status to assistive tech', () => {
    render(<OvenLoader />)

    expect(screen.getByRole('status')).toHaveTextContent('Loading…')
  })

  it('hides the decorative oven from assistive tech', () => {
    const { container } = render(<OvenLoader />)

    expect(container.querySelector('svg')?.closest('[aria-hidden="true"]')).not.toBeNull()
  })
})
