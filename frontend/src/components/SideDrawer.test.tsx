import { useState } from 'react'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { SideDrawer } from './SideDrawer'

describe('SideDrawer', () => {
  it('renders nothing when closed', () => {
    render(
      <SideDrawer isOpen={false} onClose={vi.fn()} title="Menu">
        <p>content</p>
      </SideDrawer>,
    )

    expect(screen.queryByText('content')).not.toBeInTheDocument()
  })

  it('renders a labelled dialog with its children when open', () => {
    render(
      <SideDrawer isOpen onClose={vi.fn()} title="Menu">
        <p>content</p>
      </SideDrawer>,
    )

    expect(screen.getByRole('dialog', { name: 'Menu' })).toBeInTheDocument()
    expect(screen.getByText('content')).toBeInTheDocument()
  })

  it('keeps its title for screen readers without showing it', () => {
    render(
      <SideDrawer isOpen onClose={vi.fn()} title="Menu">
        <p>content</p>
      </SideDrawer>,
    )

    expect(screen.getByRole('heading', { name: 'Menu' })).toHaveClass('sr-only')
  })

  it('calls onClose from the close button, the backdrop and the Escape key', async () => {
    const onClose = vi.fn()
    const user = userEvent.setup()
    render(
      <SideDrawer isOpen onClose={onClose} title="Menu">
        <p>content</p>
      </SideDrawer>,
    )

    await user.click(screen.getByRole('button', { name: /close/i }))
    await user.click(screen.getByTestId('side-drawer-backdrop'))
    await user.keyboard('{Escape}')

    expect(onClose).toHaveBeenCalledTimes(3)
  })

  it('does not close when the panel itself is clicked', async () => {
    const onClose = vi.fn()
    const user = userEvent.setup()
    render(
      <SideDrawer isOpen onClose={onClose} title="Menu">
        <p>content</p>
      </SideDrawer>,
    )

    await user.click(screen.getByText('content'))

    expect(onClose).not.toHaveBeenCalled()
  })

  it('moves focus into the drawer when it opens and back to the opener when it closes', async () => {
    function Harness() {
      const [isOpen, setIsOpen] = useState(false)
      return (
        <>
          <button type="button" onClick={() => setIsOpen(true)}>
            Open
          </button>
          <SideDrawer isOpen={isOpen} onClose={() => setIsOpen(false)} title="Menu">
            <p>content</p>
          </SideDrawer>
        </>
      )
    }
    const user = userEvent.setup()
    render(<Harness />)

    await user.click(screen.getByRole('button', { name: 'Open' }))
    expect(screen.getByRole('button', { name: /close/i })).toHaveFocus()

    await user.keyboard('{Escape}')
    expect(screen.getByRole('button', { name: 'Open' })).toHaveFocus()
  })

  it('locks page scrolling while open and restores it afterwards', () => {
    const { rerender } = render(
      <SideDrawer isOpen onClose={vi.fn()} title="Menu">
        <p>content</p>
      </SideDrawer>,
    )
    expect(document.body.style.overflow).toBe('hidden')

    rerender(
      <SideDrawer isOpen={false} onClose={vi.fn()} title="Menu">
        <p>content</p>
      </SideDrawer>,
    )
    expect(document.body.style.overflow).toBe('')
  })
})
