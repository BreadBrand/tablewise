import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { DeleteAccountDialog } from './DeleteAccountDialog'

function renderDialog(overrides: Partial<React.ComponentProps<typeof DeleteAccountDialog>> = {}) {
  const props = {
    hasPartner: false,
    isPending: false,
    error: null,
    onConfirm: vi.fn(),
    onCancel: vi.fn(),
    ...overrides,
  }
  render(<DeleteAccountDialog {...props} />)
  return props
}

describe('DeleteAccountDialog', () => {
  it('cannot be confirmed until a password is typed', async () => {
    const user = userEvent.setup()
    renderDialog()

    const confirm = screen.getByRole('button', { name: /delete my account/i })
    expect(confirm).toBeDisabled()
    await user.type(screen.getByLabelText(/password/i), 'x')
    expect(confirm).toBeEnabled()
  })

  it('submits the typed password', async () => {
    const user = userEvent.setup()
    const { onConfirm } = renderDialog()

    await user.type(screen.getByLabelText(/password/i), 'hunter2hunter2')
    await user.click(screen.getByRole('button', { name: /delete my account/i }))

    expect(onConfirm).toHaveBeenCalledWith('hunter2hunter2')
  })

  it('says the partner keeps the shared data only when there is a partner', () => {
    const { unmount } = render(
      <DeleteAccountDialog hasPartner isPending={false} error={null} onConfirm={vi.fn()} onCancel={vi.fn()} />,
    )
    expect(screen.getByText(/your partner keeps/i)).toBeInTheDocument()
    unmount()

    renderDialog({ hasPartner: false })
    expect(screen.queryByText(/your partner keeps/i)).not.toBeInTheDocument()
    expect(screen.getByText(/everything.*deleted/i)).toBeInTheDocument()
  })

  it('shows an error and stays open', () => {
    renderDialog({ error: 'password is incorrect' })
    expect(screen.getByRole('alert')).toHaveTextContent('password is incorrect')
  })

  it('disables the button while the request is in flight', async () => {
    const user = userEvent.setup()
    renderDialog({ isPending: true })
    await user.type(screen.getByLabelText(/password/i), 'x')
    expect(screen.getByRole('button', { name: /delete my account/i })).toBeDisabled()
  })

  it('cancel calls onCancel', async () => {
    const user = userEvent.setup()
    const { onCancel } = renderDialog()
    await user.click(screen.getByRole('button', { name: /^cancel$/i }))
    expect(onCancel).toHaveBeenCalled()
  })
})
