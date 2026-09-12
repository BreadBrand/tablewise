import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { Modal } from './Modal'

describe('Modal', () => {
  it('renders nothing when closed', () => {
    render(
      <Modal isOpen={false} onClose={vi.fn()} title="New recipe">
        <p>content</p>
      </Modal>,
    )

    expect(screen.queryByText('content')).not.toBeInTheDocument()
  })

  it('renders the title and children when open', () => {
    render(
      <Modal isOpen onClose={vi.fn()} title="New recipe">
        <p>content</p>
      </Modal>,
    )

    expect(screen.getByText('New recipe')).toBeInTheDocument()
    expect(screen.getByText('content')).toBeInTheDocument()
  })

  it('calls onClose when the close button is activated', async () => {
    const onClose = vi.fn()
    const user = userEvent.setup()
    render(
      <Modal isOpen onClose={onClose} title="New recipe">
        <p>content</p>
      </Modal>,
    )

    await user.click(screen.getByRole('button', { name: /close/i }))

    expect(onClose).toHaveBeenCalledOnce()
  })

  it('calls onClose when the backdrop is clicked', async () => {
    const onClose = vi.fn()
    const user = userEvent.setup()
    render(
      <Modal isOpen onClose={onClose} title="New recipe">
        <p>content</p>
      </Modal>,
    )

    await user.click(screen.getByTestId('modal-backdrop'))

    expect(onClose).toHaveBeenCalledOnce()
  })

  it('calls onClose on Escape', async () => {
    const onClose = vi.fn()
    const user = userEvent.setup()
    render(
      <Modal isOpen onClose={onClose} title="New recipe">
        <p>content</p>
      </Modal>,
    )

    await user.keyboard('{Escape}')

    expect(onClose).toHaveBeenCalledOnce()
  })

  // Regression test: a caller with `position: sticky` (e.g. RecipePicker's
  // root) creates its own stacking context, which traps a position:fixed
  // descendant rendered in place -- a later DOM sibling (the planner grid)
  // then paints over the entire modal regardless of the modal's own
  // z-index. Rendering via a portal to document.body sidesteps this
  // entirely; asserting the backdrop is a direct child of body (not nested
  // under the sticky container) is what actually guards against a
  // regression back to in-place rendering.
  it('renders as a direct child of document.body, not nested under the caller (portal, guards the sticky-ancestor stacking-context bug)', () => {
    const stickyContainer = document.createElement('div')
    stickyContainer.style.position = 'sticky'
    document.body.appendChild(stickyContainer)

    render(
      <Modal isOpen onClose={vi.fn()} title="New recipe">
        <p>content</p>
      </Modal>,
      { container: stickyContainer },
    )

    const backdrop = screen.getByTestId('modal-backdrop')
    expect(backdrop.parentElement).toBe(document.body)
    expect(stickyContainer.contains(backdrop)).toBe(false)

    document.body.removeChild(stickyContainer)
  })
})
