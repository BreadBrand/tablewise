import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { BottomSheet } from './BottomSheet'

describe('BottomSheet', () => {
  it('renders nothing when closed', () => {
    render(
      <BottomSheet isOpen={false} onClose={vi.fn()} title="Add to Sunday, Breakfast">
        <p>content</p>
      </BottomSheet>,
    )

    expect(screen.queryByText('content')).not.toBeInTheDocument()
  })

  it('renders the title and children when open', () => {
    render(
      <BottomSheet isOpen onClose={vi.fn()} title="Add to Sunday, Breakfast">
        <p>content</p>
      </BottomSheet>,
    )

    expect(screen.getByText('Add to Sunday, Breakfast')).toBeInTheDocument()
    expect(screen.getByText('content')).toBeInTheDocument()
  })

  it('calls onClose when the close button is activated', async () => {
    const onClose = vi.fn()
    const user = userEvent.setup()
    render(
      <BottomSheet isOpen onClose={onClose} title="Add to Sunday, Breakfast">
        <p>content</p>
      </BottomSheet>,
    )

    await user.click(screen.getByRole('button', { name: /close/i }))

    expect(onClose).toHaveBeenCalledOnce()
  })

  it('calls onClose when the backdrop is clicked', async () => {
    const onClose = vi.fn()
    const user = userEvent.setup()
    render(
      <BottomSheet isOpen onClose={onClose} title="Add to Sunday, Breakfast">
        <p>content</p>
      </BottomSheet>,
    )

    await user.click(screen.getByTestId('bottom-sheet-backdrop'))

    expect(onClose).toHaveBeenCalledOnce()
  })

  it('calls onClose on Escape', async () => {
    const onClose = vi.fn()
    const user = userEvent.setup()
    render(
      <BottomSheet isOpen onClose={onClose} title="Add to Sunday, Breakfast">
        <p>content</p>
      </BottomSheet>,
    )

    await user.keyboard('{Escape}')

    expect(onClose).toHaveBeenCalledOnce()
  })
})
