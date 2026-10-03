import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { PlannerModeTabs } from './PlannerModeTabs'

function renderTabs(props: Partial<React.ComponentProps<typeof PlannerModeTabs>> = {}) {
  const handlers = { onChange: vi.fn(), onRequestClearAndSwitch: vi.fn() }
  render(<PlannerModeTabs mode="grid" locked={false} {...handlers} {...props} />)
  return handlers
}

describe('PlannerModeTabs', () => {
  it('marks the week’s mode as the selected tab', () => {
    renderTabs({ mode: 'list' })

    expect(screen.getByRole('tab', { name: 'List' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('tab', { name: 'Grid' })).toHaveAttribute('aria-selected', 'false')
  })

  it('changes mode straight away when the week is not locked', async () => {
    const user = userEvent.setup()
    const { onChange } = renderTabs({ mode: 'grid' })

    await user.click(screen.getByRole('tab', { name: 'List' }))

    expect(onChange).toHaveBeenCalledWith('list')
  })

  it('does nothing when the selected tab is clicked', async () => {
    const user = userEvent.setup()
    const { onChange } = renderTabs({ mode: 'grid' })

    await user.click(screen.getByRole('tab', { name: 'Grid' }))

    expect(onChange).not.toHaveBeenCalled()
  })

  it('disables the other tab and explains why when the week is locked', async () => {
    const user = userEvent.setup()
    const { onChange } = renderTabs({ mode: 'grid', locked: true })

    const other = screen.getByRole('tab', { name: 'List' })
    expect(other).toHaveAttribute('aria-disabled', 'true')
    expect(screen.getByText('This week already has recipes or a grocery list. Clear them to switch.')).toBeInTheDocument()
    await user.click(other)
    expect(onChange).not.toHaveBeenCalled()
  })

  it('offers to clear and switch to the other mode when the week is locked', async () => {
    const user = userEvent.setup()
    const { onRequestClearAndSwitch } = renderTabs({ mode: 'list', locked: true })

    await user.click(screen.getByRole('button', { name: 'Clear and switch to grid' }))

    expect(onRequestClearAndSwitch).toHaveBeenCalledWith('grid')
  })

  it('shows no lock message and no clear button when the week is not locked', () => {
    renderTabs({ locked: false })

    expect(screen.queryByText(/already has recipes/)).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Clear and switch/ })).not.toBeInTheDocument()
  })
})
