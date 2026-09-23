import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { LeftoversPicker } from './LeftoversPicker'

describe('LeftoversPicker', () => {
  it('renders each option and calls onPick with its id when tapped', async () => {
    const onPick = vi.fn()
    const user = userEvent.setup()
    render(
      <LeftoversPicker
        options={[
          { id: 'r1', title: 'Chili' },
          { id: 'r2', title: 'Lasagna' },
        ]}
        onPick={onPick}
      />,
    )

    expect(screen.getByText('Chili')).toBeInTheDocument()
    expect(screen.getByText('Lasagna')).toBeInTheDocument()

    await user.click(screen.getByText('Chili'))
    expect(onPick).toHaveBeenCalledWith('r1')
  })

  it('shows an empty message when there are no options', () => {
    render(<LeftoversPicker options={[]} onPick={vi.fn()} />)

    expect(screen.getByText('Nothing planned yet this week.')).toBeInTheDocument()
  })
})
